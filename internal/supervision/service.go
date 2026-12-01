package supervision

import (
	"fmt"
	"time"

	"trainingsupervision/internal/model"
	"trainingsupervision/internal/store"
)

// Service implements the supervision use cases on top of a JSON store.
type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

func (s *Service) State() model.State {
	return s.store.Snapshot()
}

// ResetSeed replaces all state with the local mock data and recomputes.
func (s *Service) ResetSeed() error {
	return s.store.Mutate(func(st *model.State) error {
		seeded := SeedState()
		*st = seeded
		s.recomputeAll(st, "载入本地 mock 数据")
		s.audit(st, "seed", "", "重置为本地 mock 数据")
		return nil
	})
}

func (s *Service) audit(st *model.State, action, studentID, detail string) {
	st.Audit = append(st.Audit, model.AuditEvent{
		At: model.Now(), Action: action, StudentID: studentID, Detail: detail,
	})
}

func findCourse(st *model.State, id string) (*model.Course, bool) {
	for i := range st.Courses {
		if st.Courses[i].ID == id {
			return &st.Courses[i], true
		}
	}
	return nil, false
}

func findStudent(st *model.State, id string) (*model.Student, bool) {
	for i := range st.Students {
		if st.Students[i].ID == id {
			return &st.Students[i], true
		}
	}
	return nil, false
}

// ImportStudents upserts imported students and recomputes every classification.
func (s *Service) ImportStudents(incoming []model.Student) (int, error) {
	err := s.store.Mutate(func(st *model.State) error {
		for _, imp := range incoming {
			if imp.ID == "" || imp.CourseID == "" {
				return fmt.Errorf("学员缺少 id 或 courseId")
			}
			if _, ok := findCourse(st, imp.CourseID); !ok {
				return fmt.Errorf("学员 %s 引用了不存在的课程 %s", imp.ID, imp.CourseID)
			}
			if imp.StageProgress == nil {
				imp.StageProgress = map[string]float64{}
			}
			if existing, ok := findStudent(st, imp.ID); ok {
				imp.ID = existing.ID
				imp.Owner = existing.Owner
				*existing = imp
			} else {
				if imp.Owner == "" && len(st.Users) > 0 {
					imp.Owner = st.Users[0]
				}
				st.Students = append(st.Students, imp)
			}
		}
		s.recomputeAll(st, "管理员导入课程完成情况与最近作业")
		s.audit(st, "import", "", fmt.Sprintf("导入/更新 %d 名学员并重新计算进度", len(incoming)))
		return nil
	})
	return len(incoming), err
}

func (s *Service) recomputeAll(st *model.State, reason string) {
	now := s.now()
	for i := range st.Students {
		c, ok := findCourse(st, st.Students[i].CourseID)
		if !ok {
			continue
		}
		Recompute(&st.Students[i], *c, reason, now)
	}
}

// Pause marks a student's course as paused; classification is refreshed.
func (s *Service) Pause(studentID string) error {
	return s.store.Mutate(func(st *model.State) error {
		stu, ok := findStudent(st, studentID)
		if !ok {
			return store.ErrNotFound
		}
		c, _ := findCourse(st, stu.CourseID)
		stu.Paused = true
		stu.PausedAt = model.Now()
		Recompute(stu, *c, "课程暂停", s.now())
		s.audit(st, "pause", studentID, "课程暂停，重新分类")
		return nil
	})
}

// Resume lifts a pause; classification is refreshed against current time.
func (s *Service) Resume(studentID string) error {
	return s.store.Mutate(func(st *model.State) error {
		stu, ok := findStudent(st, studentID)
		if !ok {
			return store.ErrNotFound
		}
		c, _ := findCourse(st, stu.CourseID)
		stu.Paused = false
		stu.ResumedAt = model.Now()
		Recompute(stu, *c, "课程恢复", s.now())
		s.audit(st, "resume", studentID, "课程恢复，重新分类")
		return nil
	})
}

// SubmitAssignment records a (possibly late) submission and reclassifies.
func (s *Service) SubmitAssignment(studentID, assignmentID string, late bool) error {
	return s.store.Mutate(func(st *model.State) error {
		stu, ok := findStudent(st, studentID)
		if !ok {
			return store.ErrNotFound
		}
		c, _ := findCourse(st, stu.CourseID)
		found := false
		for i := range stu.Assignments {
			if stu.Assignments[i].ID != assignmentID {
				continue
			}
			found = true
			stu.Assignments[i].Status = model.AssnSubmitted
			if late {
				stu.Assignments[i].Status = model.AssnLate
			}
			stu.Assignments[i].Late = late
			stu.Assignments[i].SubmittedAt = model.Now()
		}
		if !found {
			return fmt.Errorf("作业 %s 不存在", assignmentID)
		}
		stu.LastActivityAt = model.Now()
		reason := "提交作业"
		if late {
			reason = "阶段作业补交"
		}
		Recompute(stu, *c, reason, s.now())
		s.audit(st, "submit", studentID, reason+"："+assignmentID)
		return nil
	})
}

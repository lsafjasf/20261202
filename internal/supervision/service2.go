package supervision

import (
	"fmt"

	"trainingsupervision/internal/model"
	"trainingsupervision/internal/store"
)

// ReplaceCourseVersion swaps a course's stages for a new version and
// recomputes every student enrolled on that course.
func (s *Service) ReplaceCourseVersion(courseID string, version int, stages []model.Stage) error {
	return s.store.Mutate(func(st *model.State) error {
		c, ok := findCourse(st, courseID)
		if !ok {
			return store.ErrNotFound
		}
		c.Version = version
		c.Stages = stages
		c.UpdatedAt = model.Now()
		for i := range st.Students {
			if st.Students[i].CourseID != courseID {
				continue
			}
			pruneProgress(&st.Students[i], stages)
			Recompute(&st.Students[i], *c, fmt.Sprintf("课程版本变化至 v%d", version), s.now())
		}
		s.audit(st, "course_version", "", fmt.Sprintf("课程 %s 版本变化至 v%d 并重新计算进度", courseID, version))
		return nil
	})
}

func pruneProgress(stu *model.Student, stages []model.Stage) {
	valid := map[string]bool{}
	for _, stg := range stages {
		valid[stg.ID] = true
	}
	for id := range stu.StageProgress {
		if !valid[id] {
			delete(stu.StageProgress, id)
		}
	}
	keep := stu.Assignments[:0]
	for _, a := range stu.Assignments {
		if valid[a.StageID] {
			keep = append(keep, a)
		}
	}
	stu.Assignments = keep
}

// ChangeOwner transfers a student to a new owner. Open follow-up tasks move
// to the new owner while their full history (including prior owners) is kept.
func (s *Service) ChangeOwner(studentID, newOwner, reason string) error {
	return s.store.Mutate(func(st *model.State) error {
		stu, ok := findStudent(st, studentID)
		if !ok {
			return store.ErrNotFound
		}
		if newOwner == "" || newOwner == stu.Owner {
			return fmt.Errorf("新负责人不能为空且不能与当前负责人相同")
		}
		oldOwner := stu.Owner
		stu.Owner = newOwner
		st.OwnerChanges = append(st.OwnerChanges, model.OwnerChange{
			StudentID: studentID, From: oldOwner, To: newOwner, At: model.Now(), Reason: reason,
		})
		for i := range st.Tasks {
			task := &st.Tasks[i]
			if task.StudentID != studentID || task.Status != model.TaskOpen {
				continue
			}
			task.Owner = newOwner
			task.History = append(task.History, model.TaskEvent{
				At: model.Now(), Action: "transfer", From: oldOwner, To: newOwner,
				Detail: "负责人变更，未完成跟进任务自动转移（历史保留）",
			})
		}
		s.audit(st, "owner_change", studentID,
			fmt.Sprintf("负责人由 %s 变更为 %s；未完成任务已转移，历史记录保留", oldOwner, newOwner))
		return nil
	})
}

// CreateTask assigns a follow-up task to an owner.
func (s *Service) CreateTask(studentID, owner, title, note string) (model.FollowUpTask, error) {
	task := model.FollowUpTask{}
	err := s.store.Mutate(func(st *model.State) error {
		stu, ok := findStudent(st, studentID)
		if !ok {
			return store.ErrNotFound
		}
		if owner == "" {
			owner = stu.Owner
		}
		task = model.FollowUpTask{
			ID:        fmt.Sprintf("T-%d", len(st.Tasks)+1),
			StudentID: studentID,
			Owner:     owner,
			Title:     title,
			Note:      note,
			Status:    model.TaskOpen,
			CreatedAt: model.Now(),
			History: []model.TaskEvent{{
				At: model.Now(), Action: "create", To: owner, Detail: "创建并分派跟进任务",
			}},
		}
		st.Tasks = append(st.Tasks, task)
		s.audit(st, "task_create", studentID, "分派跟进任务："+title)
		return nil
	})
	return task, err
}

// CompleteTask marks an open task done, preserving its history.
func (s *Service) CompleteTask(taskID string) error {
	return s.store.Mutate(func(st *model.State) error {
		for i := range st.Tasks {
			if st.Tasks[i].ID != taskID {
				continue
			}
			if st.Tasks[i].Status != model.TaskOpen {
				return fmt.Errorf("任务已结束，不能重复完成")
			}
			st.Tasks[i].Status = model.TaskDone
			st.Tasks[i].DoneAt = model.Now()
			st.Tasks[i].History = append(st.Tasks[i].History, model.TaskEvent{
				At: model.Now(), Action: "complete", Detail: "跟进任务完成",
			})
			s.audit(st, "task_complete", st.Tasks[i].StudentID, "完成跟进任务："+taskID)
			return nil
		}
		return store.ErrNotFound
	})
}

// Search filters students by keyword and/or status. Empty filters return all.
func (s *Service) Search(keyword, status string) []model.Student {
	st := s.store.Snapshot()
	out := []model.Student{}
	kw := fold(keyword)
	for _, stu := range st.Students {
		if status != "" && stu.Status != status {
			continue
		}
		if kw != "" && !containsFold(stu.ID, kw) && !containsFold(stu.Name, kw) && !containsFold(stu.Owner, kw) {
			continue
		}
		out = append(out, stu)
	}
	return out
}

// TasksFor returns follow-up tasks, optionally filtered by student.
func (s *Service) TasksFor(studentID string) []model.FollowUpTask {
	st := s.store.Snapshot()
	out := []model.FollowUpTask{}
	for _, t := range st.Tasks {
		if studentID == "" || t.StudentID == studentID {
			out = append(out, t)
		}
	}
	return out
}

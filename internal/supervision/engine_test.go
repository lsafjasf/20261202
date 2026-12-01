package supervision

import (
	"testing"
	"time"

	"trainingsupervision/internal/model"
)

func sampleCourse() model.Course {
	return model.Course{
		ID:      "C1",
		Version: 1,
		Stages: []model.Stage{
			{ID: "S1", Name: "基础", Order: 1, Weight: 1, DueDays: 10},
			{ID: "S2", Name: "进阶", Order: 2, Weight: 1, DueDays: 20},
		},
	}
}

func TestClassifyInterruptedWhenInactive(t *testing.T) {
	course := sampleCourse()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stu := model.Student{
		EnrolledAt:     "2026-10-01T00:00:00Z",
		LastActivityAt: now.Add(-15 * 24 * time.Hour).Format(time.RFC3339),
		StageProgress:  map[string]float64{"S1": 0.5},
	}
	if got := Classify(stu, course, now); got != model.StatusInterrupted {
		t.Fatalf("期望中断，实际 %s", got)
	}
}

func TestClassifyInterruptedWhenPaused(t *testing.T) {
	course := sampleCourse()
	now := time.Now()
	stu := model.Student{
		Paused:         true,
		EnrolledAt:     now.Add(-5 * 24 * time.Hour).Format(time.RFC3339),
		LastActivityAt: now.Format(time.RFC3339),
		StageProgress:  map[string]float64{"S1": 0.4},
	}
	if got := Classify(stu, course, now); got != model.StatusInterrupted {
		t.Fatalf("暂停课程应判定中断，实际 %s", got)
	}
}

func TestLateSubmissionReclassifies(t *testing.T) {
	course := sampleCourse()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stu := model.Student{
		EnrolledAt:     "2026-10-01T00:00:00Z",
		LastActivityAt: now.Add(-15 * 24 * time.Hour).Format(time.RFC3339),
		StageProgress:  map[string]float64{"S1": 1, "S2": 1},
		Assignments: []model.Assignment{
			{ID: "A1", StageID: "S1", Status: model.AssnPending},
		},
	}
	if Classify(stu, course, now) != model.StatusInterrupted {
		t.Fatal("预置条件应为中断")
	}
	stu.Assignments[0].Status = model.AssnLate
	stu.Assignments[0].Late = true
	stu.LastActivityAt = now.Format(time.RFC3339)
	Recompute(&stu, course, "阶段作业补交", now)
	if stu.Status != model.StatusNormal {
		t.Fatalf("补交并恢复活动后应重新分类为正常，实际 %s", stu.Status)
	}
	if len(stu.RecomputeLog) != 1 {
		t.Fatalf("应记录一次重新计算，实际 %d 次", len(stu.RecomputeLog))
	}
}

func TestComputeProgressUsesWeightsAndAssignments(t *testing.T) {
	course := sampleCourse()
	stu := model.Student{
		StageProgress: map[string]float64{"S1": 1, "S2": 0},
		Assignments: []model.Assignment{
			{ID: "A1", StageID: "S1", Status: model.AssnSubmitted},
			{ID: "A2", StageID: "S2", Status: model.AssnPending},
		},
	}
	progress := ComputeProgress(stu, course)
	// S1 = 0.7*1 + 0.3*1 = 1.0 ; S2 = 0 ; mean over equal weights = 0.5
	if progress < 0.49 || progress > 0.51 {
		t.Fatalf("进度期望约 0.5，实际 %f", progress)
	}
}

func TestContactAdviceByStatus(t *testing.T) {
	course := sampleCourse()
	stu := model.Student{StageProgress: map[string]float64{}}
	for status, want := range map[string]string{
		model.StatusInterrupted: "联系",
		model.StatusLagging:     "滞后",
		model.StatusNormal:      "常规",
	} {
		if got := ContactAdvice(stu, course, status); got == "" || !contains(got, want) {
			t.Errorf("状态 %s 的联系建议异常: %q", status, got)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

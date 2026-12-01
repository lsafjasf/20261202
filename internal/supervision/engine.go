package supervision

import (
	"fmt"
	"time"

	"trainingsupervision/internal/model"
)

// InactivityThreshold is the number of days without activity before a
// non-finished student is considered interrupted.
const InactivityThreshold = 14 * 24 * time.Hour

// lagTolerance allows a small gap between expected and actual progress.
const lagTolerance = 0.10

// ComputeProgress calculates overall progress from stage progress and
// assignment completion, weighted by each stage.
func ComputeProgress(st model.Student, c model.Course) float64 {
	var totalWeight, weighted float64
	for _, stage := range c.Stages {
		weight := stage.Weight
		if weight <= 0 {
			weight = 1
		}
		stageScore := st.StageProgress[stage.ID]
		if assnScore, ok := assignmentScore(st, stage.ID); ok {
			stageScore = 0.7*stageScore + 0.3*assnScore
		}
		if stageScore > 1 {
			stageScore = 1
		}
		weighted += weight * stageScore
		totalWeight += weight
	}
	if totalWeight == 0 {
		return 0
	}
	return weighted / totalWeight
}

func assignmentScore(st model.Student, stageID string) (float64, bool) {
	total, done := 0, 0
	for _, a := range st.Assignments {
		if a.StageID != stageID {
			continue
		}
		total++
		if a.Status == model.AssnSubmitted || a.Status == model.AssnLate {
			done++
		}
	}
	if total == 0 {
		return 0, false
	}
	return float64(done) / float64(total), true
}

// Classify returns the supervision status for a student at time now.
func Classify(st model.Student, c model.Course, now time.Time) string {
	progress := ComputeProgress(st, c)
	if progress >= 0.999 {
		return model.StatusNormal
	}
	if st.Paused {
		return model.StatusInterrupted
	}
	lastActivity, err := time.Parse(time.RFC3339, st.LastActivityAt)
	if err == nil && now.Sub(lastActivity) >= InactivityThreshold {
		return model.StatusInterrupted
	}
	if isBehindSchedule(st, c, now, progress) || hasOverdueAssignment(st, c, now) {
		return model.StatusLagging
	}
	return model.StatusNormal
}

func isBehindSchedule(st model.Student, c model.Course, now time.Time, progress float64) bool {
	enrolled, err := time.Parse(time.RFC3339, st.EnrolledAt)
	if err != nil || len(c.Stages) == 0 {
		return false
	}
	totalDue := 0
	for _, stage := range c.Stages {
		if stage.DueDays > totalDue {
			totalDue = stage.DueDays
		}
	}
	if totalDue <= 0 {
		return false
	}
	elapsedDays := now.Sub(enrolled).Hours() / 24
	expected := elapsedDays / float64(totalDue)
	if expected > 1 {
		expected = 1
	}
	return progress+lagTolerance < expected
}

func hasOverdueAssignment(st model.Student, c model.Course, now time.Time) bool {
	enrolled, err := time.Parse(time.RFC3339, st.EnrolledAt)
	if err != nil {
		return false
	}
	dueByStage := map[string]int{}
	for _, stage := range c.Stages {
		dueByStage[stage.ID] = stage.DueDays
	}
	elapsedDays := now.Sub(enrolled).Hours() / 24
	for _, a := range st.Assignments {
		if a.Status == model.AssnSubmitted || a.Status == model.AssnLate {
			continue
		}
		if due, ok := dueByStage[a.StageID]; ok && due > 0 && float64(due) < elapsedDays {
			return true
		}
	}
	return false
}

// ContactAdvice produces a deterministic follow-up recommendation.
func ContactAdvice(st model.Student, c model.Course, status string) string {
	progress := ComputeProgress(st, c)
	switch status {
	case model.StatusInterrupted:
		if st.Paused {
			return "课程已暂停，请联系学员确认复课时间；恢复学习后系统将自动重新分类。"
		}
		return fmt.Sprintf("已超过 %d 天无学习活动，疑似中断，请在 1 个工作日内电话联系确认是否继续学习。", int(InactivityThreshold.Hours()/24))
	case model.StatusLagging:
		return "进度滞后，建议在 2 个工作日内通过电话或微信提醒，确认学习卡点并共同制定追赶计划。"
	default:
		if progress >= 0.999 {
			return "课程已完成，无需进度跟进，可安排结业回访与满意度调研。"
		}
		return "进度正常，保持常规沟通即可，留意作业提交提醒。"
	}
}

// Recompute refreshes progress, status and advice, appending a reason to the log.
func Recompute(st *model.Student, c model.Course, reason string, now time.Time) {
	st.Progress = ComputeProgress(*st, c)
	st.Status = Classify(*st, c, now)
	st.ContactAdvice = ContactAdvice(*st, c, st.Status)
	st.RecomputeLog = append(st.RecomputeLog,
		fmt.Sprintf("%s %s（进度 %.0f%%，状态 %s）", now.Format(time.RFC3339), reason, st.Progress*100, st.Status))
}

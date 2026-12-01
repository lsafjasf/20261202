package supervision

import "trainingsupervision/internal/model"

// SeedState returns local mock data for demonstration and initial testing.
func SeedState() model.State {
	course := model.Course{
		ID:        "C-GO101",
		Name:      "Go 后端工程师训练营",
		Version:   1,
		UpdatedAt: model.Now(),
		Stages: []model.Stage{
			{ID: "S1", Name: "语法基础", Order: 1, Weight: 1, DueDays: 7},
			{ID: "S2", Name: "并发编程", Order: 2, Weight: 1.5, DueDays: 14},
			{ID: "S3", Name: "标准库实战", Order: 3, Weight: 1.5, DueDays: 21},
			{ID: "S4", Name: "项目交付", Order: 4, Weight: 2, DueDays: 30},
		},
	}

	users := []string{"王芳", "李强", "赵敏"}

	students := []model.Student{
		{
			ID: "ST-001", Name: "陈晨", CourseID: course.ID, Owner: "王芳",
			EnrolledAt:     "2026-10-20T09:00:00Z",
			LastActivityAt: "2026-11-30T09:00:00Z",
			StageProgress:  map[string]float64{"S1": 1, "S2": 0.9, "S3": 0.6, "S4": 0.1},
			Assignments: []model.Assignment{
				{ID: "A1", StageID: "S1", Title: "语法测验", Status: model.AssnSubmitted, SubmittedAt: "2026-10-25T09:00:00Z"},
				{ID: "A2", StageID: "S2", Title: "goroutine 练习", Status: model.AssnSubmitted, SubmittedAt: "2026-11-10T09:00:00Z"},
				{ID: "A3", StageID: "S3", Title: "HTTP 服务作业", Status: model.AssnPending},
			},
		},
		{
			ID: "ST-002", Name: "刘洋", CourseID: course.ID, Owner: "李强",
			EnrolledAt:     "2026-10-01T09:00:00Z",
			LastActivityAt: "2026-11-02T09:00:00Z",
			StageProgress:  map[string]float64{"S1": 0.8, "S2": 0.3},
			Assignments: []model.Assignment{
				{ID: "A1", StageID: "S1", Title: "语法测验", Status: model.AssnSubmitted, SubmittedAt: "2026-10-12T09:00:00Z"},
				{ID: "A2", StageID: "S2", Title: "goroutine 练习", Status: model.AssnPending},
			},
		},
		{
			ID: "ST-003", Name: "孙倩", CourseID: course.ID, Owner: "赵敏",
			EnrolledAt:     "2026-11-01T09:00:00Z",
			LastActivityAt: "2026-11-28T09:00:00Z",
			Paused:         true,
			PausedAt:       "2026-11-20T09:00:00Z",
			StageProgress:  map[string]float64{"S1": 1, "S2": 0.5},
			Assignments: []model.Assignment{
				{ID: "A1", StageID: "S1", Title: "语法测验", Status: model.AssnSubmitted, SubmittedAt: "2026-11-08T09:00:00Z"},
				{ID: "A2", StageID: "S2", Title: "goroutine 练习", Status: model.AssnPending},
			},
		},
	}

	return model.State{
		Courses:      []model.Course{course},
		Students:     students,
		Tasks:        []model.FollowUpTask{},
		OwnerChanges: []model.OwnerChange{},
		Audit:        []model.AuditEvent{},
		Users:        users,
		UpdatedAt:    model.Now(),
	}
}

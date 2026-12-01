package main

import "time"

func seedStore() Store {
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	return Store{
		Courses: []Course{{
			ID:          "course-data-insight",
			Title:       "数据分析师进阶",
			Code:        "DA-301",
			Description: "面向已有数据基础的分析师，训练口径治理、可视化表达与实验设计能力。",
			OwnerID:     "p-lin",
			Versions:    []Version{fallVersion(), springVersion()},
		}, {
			ID:          "course-product-growth",
			Title:       "产品增长实验营",
			Code:        "PG-204",
			Description: "通过真实增长案例掌握实验设计、指标拆解和迭代复盘。",
			OwnerID:     "p-lin",
			Versions:    []Version{productV1(), productV2()},
		}},
		People: persons(),
		Reviews: []Review{{
			ID:          "REV-20261202-001",
			CourseID:    "course-data-insight",
			FromVersion: "v-2025-fall",
			ToVersion:   "v-2026-spring",
			Status:      "reviewing",
			Exclusions:  []Exclusion{},
			TaskIDs:     []string{},
			History: []Action{{
				ID:        "ACT-SEED",
				Type:      "created",
				Message:   "发起版本影响评审",
				CreatedAt: now,
			}},
			CreatedAt: now,
			UpdatedAt: now,
		}},
		Tasks: []Task{},
	}
}

func persons() []Person {
	return []Person{
		{ID: "p-lin", Name: "林岚", Role: "培训负责人", Avatar: "林", Department: "人才发展中心"},
		{ID: "p-zhou", Name: "周宁", Role: "课程架构师", Avatar: "周", Department: "数据学院"},
		{ID: "p-su", Name: "苏禾", Role: "高级讲师", Avatar: "苏", Department: "数据学院"},
		{ID: "p-hao", Name: "郝然", Role: "学习运营", Avatar: "郝", Department: "人才发展中心"},
		{ID: "p-yan", Name: "严可", Role: "考核设计", Avatar: "严", Department: "数据学院"},
		{ID: "p-gu", Name: "顾言", Role: "数据专家", Avatar: "顾", Department: "增长实验室"},
	}
}

func fallVersion() Version {
	return Version{
		ID:         "v-2025-fall",
		Label:      "2025 秋季版",
		Note:       "以固定报表和基础 SQL 为主线。",
		ReleasedAt: "2025-09-01",
		Status:     "archived",
		Chapters:   fallChapters(),
		Cohorts:    fallCohorts(),
		Progress:   fallProgress(),
	}
}

func springVersion() Version {
	return Version{
		ID:         "v-2026-spring",
		Label:      "2026 春季版",
		Note:       "强化口径治理，新增实验设计，调整结业项目路径。",
		ReleasedAt: "2026-02-16",
		Status:     "published",
		Chapters:   springChapters(),
		Cohorts:    springCohorts(),
		Progress:   []LearnerProgress{},
	}
}

func material(id, title, kind, status string) Material {
	return Material{ID: id, Title: title, Type: kind, Status: status, URL: "/resources/" + id}
}

func lesson(id, title, date, clock string, minutes int, owner string) Lesson {
	return Lesson{ID: id, Title: title, Date: date, Time: clock, Duration: minutes, OwnerID: owner, Status: "已排课"}
}

func practice(id, title, kind, due, owner string) Practice {
	return Practice{ID: id, Title: title, Type: kind, Due: due, OwnerID: owner, Status: "待提交"}
}

func helloVersion() Version {
	return Version{
		ID:         "pg-v1",
		Label:      "2025 基础版",
		Note:       "增长实验入门版本。",
		ReleasedAt: "2025-06-10",
		Status:     "archived",
		Chapters: []Chapter{{
			Key: "growth-metrics", Title: "增长指标地图", ContentHash: "pg-1",
			Summary: "从北极星指标到过程指标。", OwnerID: "p-gu", Duration: 90,
			Objectives: []string{"识别北极星指标", "搭建指标树"},
			Materials:  []Material{material("m-growth-map", "指标树模板", "模板", "active")},
			Lessons:    []Lesson{lesson("l-growth-map", "指标地图工作坊", "2025-07-03", "19:00", 90, "p-gu")},
			Practices:  []Practice{practice("x-growth-map", "搭建产品指标树", "作业", "2025-07-10", "p-yan")},
		}},
		Cohorts: []Cohort{{ID: "c-growth-old", Name: "增长夜校 A 班", OwnerID: "p-hao", Learners: 12, Schedule: "周四 19:00", Status: "已结课", ChapterKeys: []string{"growth-metrics"}}},
	}
}

func productV1() Version { return helloVersion() }

func productV2() Version {
	v := helloVersion()
	v.ID = "pg-v2"
	v.Label = "2026 实战版"
	v.Note = "新增实验复盘，练习改为真实案例。"
	v.ReleasedAt = "2026-01-20"
	v.Status = "published"
	v.Chapters = append(v.Chapters, Chapter{
		Key: "growth-retro", Title: "增长实验复盘", ContentHash: "pg-2",
		Summary: "用证据链还原实验结果。", OwnerID: "p-gu", Duration: 60,
		Objectives:    []string{"解释实验结论", "沉淀复用假设"},
		Prerequisites: []string{"growth-metrics"},
		Materials:     []Material{material("m-retro", "复盘画布", "模板", "active")},
		Lessons:       []Lesson{lesson("l-retro", "实验复盘诊所", "2026-02-04", "19:00", 60, "p-gu")},
		Practices:     []Practice{practice("x-retro", "复盘一次失败实验", "案例", "2026-02-11", "p-yan")},
	})
	v.Cohorts = []Cohort{{ID: "c-growth-new", Name: "增长实战 B 班", OwnerID: "p-hao", Learners: 18, Schedule: "周四 19:00", Status: "筹备中", ChapterKeys: []string{"growth-metrics", "growth-retro"}}}
	return v
}

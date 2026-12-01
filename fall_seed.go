package main

func fallChapters() []Chapter {
	return append(fallCoreChapters(), fallAdvancedChapters()...)
}

func fallCoreChapters() []Chapter {
	return []Chapter{{
		Key: "data-foundation", Title: "数据基础与指标体系", ContentHash: "df-2025-1",
		Summary: "从业务问题出发，建立统一、可追踪的指标口径。", OwnerID: "p-zhou", Duration: 90,
		Objectives: []string{"区分原子指标与派生指标", "绘制指标口径树", "识别常见口径陷阱"},
		Materials: []Material{
			material("m-df-guide", "指标体系讲义", "讲义", "active"),
			material("m-df-dashboard", "经营看板样例", "案例", "active"),
		},
		Lessons: []Lesson{
			lesson("l-df-01", "指标口径工作坊", "2025-09-10", "19:00", 90, "p-zhou"),
		},
		Practices: []Practice{
			practice("x-df-01", "为一个业务域梳理指标树", "作业", "2025-09-17", "p-yan"),
		},
	}, {
		Key: "sql-analysis", Title: "SQL 分析与固定口径", ContentHash: "sql-2025-1",
		Summary: "用 SQL 完成留存、漏斗和固定报表分析。", OwnerID: "p-su", Duration: 120,
		Objectives:    []string{"编写可复用分析 SQL", "核对查询与业务口径", "解释结果异常"},
		Prerequisites: []string{"data-foundation"},
		Materials: []Material{
			material("m-sql-quickref", "SQL 函数速查卡", "速查卡", "active"),
			material("m-sql-lab", "留存分析实验数据", "数据集", "active"),
		},
		Lessons: []Lesson{
			lesson("l-sql-01", "分析 SQL 精讲", "2025-09-17", "19:00", 60, "p-su"),
			lesson("l-sql-02", "留存漏斗实战", "2025-09-24", "19:00", 60, "p-su"),
		},
		Practices: []Practice{
			practice("x-sql-01", "复现周留存漏斗", "实验", "2025-10-01", "p-yan"),
		},
	}, {
		Key: "visualization", Title: "可视化叙事", ContentHash: "viz-2025-1",
		Summary: "选择合适图表，把分析结论变成可行动的叙事。", OwnerID: "p-zhou", Duration: 90,
		Objectives:    []string{"匹配图表与分析任务", "构建结论优先的页面", "完成一次数据故事汇报"},
		Prerequisites: []string{"sql-analysis"},
		Materials: []Material{
			material("m-viz-guide", "图表选择手册", "手册", "active"),
			material("m-viz-story", "优秀数据故事拆解", "案例", "active"),
		},
		Lessons: []Lesson{
			lesson("l-viz-01", "数据故事评审会", "2025-10-15", "19:00", 90, "p-zhou"),
		},
		Practices: []Practice{
			practice("x-viz-01", "制作一页指标复盘", "作品", "2025-10-22", "p-yan"),
		},
	}}
}

func fallCohorts() []Cohort {
	all := []string{"data-foundation", "sql-analysis", "visualization", "modeling", "legacy-report", "capstone"}
	return []Cohort{{
		ID: "c-fall-a", Name: "2025 秋季 · 周三班", OwnerID: "p-hao",
		Learners: 24, Schedule: "每周三 19:00 · 直播", Status: "进行中", ChapterKeys: all,
	}, {
		ID: "c-fall-b", Name: "2025 秋季 · 周末班", OwnerID: "p-hao",
		Learners: 18, Schedule: "每周六 09:30 · 混合", Status: "进行中", ChapterKeys: all,
	}}
}

func fallProgress() []LearnerProgress {
	return []LearnerProgress{
		{ID: "lp-01", CohortID: "c-fall-a", Learner: "陈可", ChapterKey: "data-foundation", CompletedAt: "2025-09-12", Status: "completed"},
		{ID: "lp-02", CohortID: "c-fall-a", Learner: "赵一", ChapterKey: "sql-analysis", CompletedAt: "2025-09-26", Status: "completed"},
		{ID: "lp-03", CohortID: "c-fall-a", Learner: "孙禾", ChapterKey: "visualization", CompletedAt: "2025-10-18", Status: "completed"},
		{ID: "lp-04", CohortID: "c-fall-a", Learner: "钱多多", ChapterKey: "legacy-report", CompletedAt: "2025-11-05", Status: "completed"},
		{ID: "lp-05", CohortID: "c-fall-b", Learner: "林溪", ChapterKey: "data-foundation", CompletedAt: "2025-09-14", Status: "completed"},
		{ID: "lp-06", CohortID: "c-fall-b", Learner: "何一", ChapterKey: "sql-analysis", CompletedAt: "2025-09-28", Status: "completed"},
		{ID: "lp-07", CohortID: "c-fall-b", Learner: "白榆", ChapterKey: "legacy-report", CompletedAt: "2025-11-09", Status: "completed"},
		{ID: "lp-08", CohortID: "c-fall-b", Learner: "周然", ChapterKey: "visualization", CompletedAt: "2025-10-20", Status: "completed"},
	}
}

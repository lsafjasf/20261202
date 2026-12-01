package main

func springChapters() []Chapter {
	return append(springCoreChapters(), springAdvancedChapters()...)
}

func springCoreChapters() []Chapter {
	return []Chapter{{
		Key: "data-foundation", Title: "数据基础与指标体系", ContentHash: "df-2026-2",
		Summary: "从业务问题出发，建立可评审、可追踪、可演进的指标口径。", OwnerID: "p-zhou", Duration: 90,
		Objectives: []string{"区分原子指标与派生指标", "绘制指标口径树", "建立指标变更日志"},
		Materials: []Material{
			material("m-df-guide", "指标体系讲义（2026）", "讲义", "active"),
			material("m-df-dashboard", "经营看板样例", "案例", "active"),
			material("m-df-change", "指标变更记录模板", "模板", "active"),
		},
		Lessons: []Lesson{
			lesson("l-df-01", "指标口径评审工作坊", "2026-02-25", "19:00", 90, "p-zhou"),
		},
		Practices: []Practice{
			practice("x-df-01", "提交指标树与变更日志", "作业", "2026-03-04", "p-yan"),
		},
	}, {
		Key: "sql-analysis", Title: "SQL 分析与数据口径", ContentHash: "sql-2026-2",
		Summary: "从查询技巧转向口径治理，确保分析结果可复现、可审计。", OwnerID: "p-su", Duration: 120,
		Objectives:    []string{"编写可复用分析 SQL", "设计口径校验流程", "定位跨表口径偏差"},
		Prerequisites: []string{"data-foundation"},
		Materials: []Material{
			material("m-sql-quickref", "SQL 函数速查卡（旧）", "速查卡", "disabled"),
			material("m-sql-lab", "留存分析实验数据", "数据集", "active"),
			material("m-sql-caliber", "口径校验清单", "清单", "active"),
		},
		Lessons: []Lesson{
			lesson("l-sql-01", "分析 SQL 与口径校验", "2026-03-04", "19:00", 60, "p-su"),
			lesson("l-sql-02", "留存漏斗审计", "2026-03-11", "19:00", 60, "p-su"),
		},
		Practices: []Practice{
			practice("x-sql-01", "提交留存口径审计报告", "实验", "2026-03-18", "p-yan"),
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
			lesson("l-viz-01", "数据故事评审会", "2026-03-25", "19:00", 90, "p-zhou"),
		},
		Practices: []Practice{
			practice("x-viz-01", "制作一页指标复盘", "作品", "2026-04-01", "p-yan"),
		},
	}}
}

func springCohorts() []Cohort {
	all := []string{"data-foundation", "sql-analysis", "visualization", "modeling", "ab-testing", "capstone"}
	return []Cohort{{
		ID: "c-spring-a", Name: "2026 春季 · 周三班", OwnerID: "p-hao",
		Learners: 28, Schedule: "每周三 19:00 · 直播", Status: "筹备中", ChapterKeys: all,
	}, {
		ID: "c-spring-b", Name: "企业定制 · 增长分析班", OwnerID: "p-hao",
		Learners: 16, Schedule: "每周五 14:00 · 线下", Status: "已签约", ChapterKeys: all,
	}}
}

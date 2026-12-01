package main

func fallAdvancedChapters() []Chapter {
	return []Chapter{{
		Key: "modeling", Title: "预测模型入门", ContentHash: "model-2025-1",
		Summary: "理解特征、训练和评估，完成一个可解释的基线模型。", OwnerID: "p-gu", Duration: 150,
		Objectives:    []string{"划分训练与验证数据", "解释模型评估指标", "识别过拟合风险"},
		Prerequisites: []string{"sql-analysis"},
		Materials: []Material{
			material("m-model-feature", "特征卡设计模板", "模板", "active"),
			material("m-model-notebook", "流失预测 Notebook", "实验", "active"),
		},
		Lessons: []Lesson{
			lesson("l-model-01", "从问题到特征", "2025-10-29", "19:00", 75, "p-gu"),
			lesson("l-model-02", "模型评估门诊", "2025-11-05", "19:00", 75, "p-gu"),
		},
		Practices: []Practice{
			practice("x-model-01", "完成流失预测基线", "项目", "2025-11-19", "p-yan"),
		},
	}, {
		Key: "legacy-report", Title: "旧版报表专题", ContentHash: "legacy-2025-1",
		Summary: "维护历史经营报表，并处理月末固定取数需求。", OwnerID: "p-su", Duration: 60,
		Objectives:    []string{"维护旧版报表模板", "完成月度取数检查"},
		Prerequisites: []string{"sql-analysis"},
		Materials: []Material{
			material("m-legacy-report", "旧版报表操作手册", "手册", "active"),
		},
		Lessons: []Lesson{
			lesson("l-legacy-01", "历史报表维护答疑", "2025-11-12", "19:00", 60, "p-su"),
		},
		Practices: []Practice{
			practice("x-legacy-01", "修复一张旧版月报", "作业", "2025-11-19", "p-yan"),
		},
	}, {
		Key: "capstone", Title: "结业项目：经营分析", ContentHash: "cap-2025-1",
		Summary: "围绕真实经营问题完成端到端分析并答辩。", OwnerID: "p-lin", Duration: 180,
		Objectives:    []string{"定义可验证的业务问题", "组合使用分析与可视化", "完成结论答辩"},
		Prerequisites: []string{"visualization", "modeling"},
		Materials: []Material{
			material("m-cap-brief", "结业项目任务书", "任务书", "active"),
			material("m-cap-rubric", "答辩评分表", "量表", "active"),
		},
		Lessons: []Lesson{
			lesson("l-cap-01", "结业项目答辩", "2025-12-10", "19:00", 180, "p-lin"),
		},
		Practices: []Practice{
			practice("x-cap-01", "提交经营分析报告", "项目", "2025-12-03", "p-yan"),
		},
	}}
}

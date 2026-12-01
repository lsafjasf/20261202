package main

func springAdvancedChapters() []Chapter {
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
			lesson("l-model-01", "从问题到特征", "2026-04-08", "19:00", 75, "p-gu"),
			lesson("l-model-02", "模型评估门诊", "2026-04-15", "19:00", 75, "p-gu"),
		},
		Practices: []Practice{
			practice("x-model-01", "完成流失预测基线", "项目", "2026-04-22", "p-yan"),
		},
	}, {
		Key: "ab-testing", Title: "实验设计与 A/B 测试", ContentHash: "ab-2026-1",
		Summary: "设计可解释的增长实验，正确读取显著性与业务收益。", OwnerID: "p-gu", Duration: 120,
		Objectives:    []string{"写出可证伪的实验假设", "计算样本量", "识别实验中的偏差"},
		Prerequisites: []string{"sql-analysis"},
		Materials: []Material{
			material("m-ab-design", "实验设计单", "模板", "active"),
			material("m-ab-cases", "实验失败案例集", "案例", "active"),
		},
		Lessons: []Lesson{
			lesson("l-ab-01", "实验设计工作坊", "2026-04-22", "19:00", 60, "p-gu"),
			lesson("l-ab-02", "实验结果辩论会", "2026-04-29", "19:00", 60, "p-gu"),
		},
		Practices: []Practice{
			practice("x-ab-01", "设计一次首页改版实验", "项目", "2026-05-06", "p-yan"),
		},
	}, {
		Key: "capstone", Title: "结业项目：增长决策分析", ContentHash: "cap-2026-2",
		Summary: "围绕真实增长问题，完成从实验设计到决策建议的端到端答辩。", OwnerID: "p-lin", Duration: 180,
		Objectives:    []string{"定义可验证的业务问题", "组合使用分析与实验证据", "提交可执行的决策建议"},
		Prerequisites: []string{"visualization", "modeling", "ab-testing"},
		Materials: []Material{
			material("m-cap-brief", "结业项目任务书（2026）", "任务书", "active"),
			material("m-cap-rubric", "决策答辩评分表", "量表", "active"),
		},
		Lessons: []Lesson{
			lesson("l-cap-01", "结业项目决策答辩", "2026-05-20", "19:00", 180, "p-lin"),
		},
		Practices: []Practice{
			practice("x-cap-01", "提交增长决策分析报告", "项目", "2026-05-13", "p-yan"),
		},
	}}
}

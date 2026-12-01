package main

func seedGoals() []Goal {
	return []Goal{
		{ID: "g1", Title: "提升系统稳定性", Description: "将核心服务可用性提升至 99.95%", PeriodStart: "2026-01-01", PeriodEnd: "2026-12-31"},
		{ID: "g2", Title: "交付新版报表模块", Description: "Q3 前完成报表模块重构并上线", PeriodStart: "2026-01-01", PeriodEnd: "2026-09-30"},
		{ID: "g3", Title: "带教新人", Description: "帮助两名新同事在半年内独立承担需求", PeriodStart: "2026-01-01", PeriodEnd: "2026-06-30"},
	}
}

func seedAchievements() []Achievement {
	return []Achievement{
		{ID: "a1", GoalID: "g1", Title: "可用性提升至 99.96%", Detail: "通过引入熔断与灰度发布，核心服务 Q2 可用性达 99.96%", Date: "2026-06-30"},
		{ID: "a2", GoalID: "g1", Title: "旧监控体系整改", Detail: "2025 年完成的监控整改，已被新观测平台取代", Date: "2025-11-15", SupersededBy: "a1"},
		{ID: "a3", GoalID: "g2", Title: "报表模块 Beta 上线", Detail: "报表模块 Beta 版于 8 月上线，覆盖 80% 核心场景", Date: "2026-08-20"},
	}
}

func seedFeedbacks() []Feedback {
	return []Feedback{
		{ID: "f1", GoalID: "g1", Author: "下游服务负责人", Date: "2026-07-05", Text: "故障响应明显变快，跨团队协作顺畅", Sentiment: "positive"},
		{ID: "f2", GoalID: "g2", Author: "产品经理", Date: "2026-09-01", Text: "Beta 版反馈不错，但导出功能仍需完善", Sentiment: "neutral"},
		{ID: "f3", GoalID: "g3", Author: "新同事小李", Date: "2026-05-20", Text: "代码评审很细致，学到了很多", Sentiment: "positive"},
	}
}

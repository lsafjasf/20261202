package store

import "weeklyreport/internal/model"

// seed fills an empty store with demo source records. The dataset spans the
// 2026-11-30/2026-12-06 week boundary so month-cross recalculation can be
// demonstrated out of the box.
func (s *Store) seed() {
	seedTime := "2026-12-02T09:00:00Z"

	s.taskSeq = 4
	s.tasks = []model.Task{
		{
			ID: "task-1", Title: "登录页接入 SSO", Description: "对接企业统一身份认证，替换本地密码登录。",
			Owner: "林晓", Status: model.StatusDone, DueDate: "2026-12-04", UpdatedAt: seedTime,
			History: []model.StatusEvent{{From: "", To: model.StatusTodo, At: "2026-11-30T09:00:00Z"},
				{From: model.StatusTodo, To: model.StatusInProgress, At: "2026-12-01T09:00:00Z"},
				{From: model.StatusInProgress, To: model.StatusDone, At: seedTime}},
		},
		{
			ID: "task-2", Title: "报表导出性能优化", Description: "将大报表导出耗时从 40s 降到 10s 内。",
			Owner: "周岩", Status: model.StatusInProgress, DueDate: "2026-12-10", UpdatedAt: seedTime,
			History: []model.StatusEvent{{From: "", To: model.StatusTodo, At: "2026-11-30T09:00:00Z"},
				{From: model.StatusTodo, To: model.StatusInProgress, At: "2026-12-01T09:00:00Z"}},
		},
		{
			ID: "task-3", Title: "移动端适配回归测试", Description: "覆盖 iOS/Android 主流机型的回归用例。",
			Owner: "陈默", Status: model.StatusTodo, DueDate: "2026-12-12", UpdatedAt: seedTime,
			History: []model.StatusEvent{{From: "", To: model.StatusTodo, At: "2026-11-30T09:00:00Z"}},
		},
		{
			ID: "task-4", Title: "数据看板权限模型", Description: "按角色控制看板与指标的可见范围。",
			Owner: "林晓", Status: model.StatusDone, DueDate: "2026-12-02", UpdatedAt: seedTime,
			History: []model.StatusEvent{{From: "", To: model.StatusTodo, At: "2026-11-29T09:00:00Z"},
				{From: model.StatusTodo, To: model.StatusDone, At: seedTime}},
		},
	}

	s.meetingSeq = 2
	s.meetings = []model.Meeting{
		{
			ID: "meeting-1", Title: "周度项目例会", Date: "2026-11-30",
			Attendees: []string{"林晓", "周岩", "陈默"},
			Summary:   "同步 SSO、性能优化与移动端测试进展，确认下周交付节点。",
			Decisions: []string{"SSO 灰度范围扩大到 30% 用户", "性能优化优先改造导出查询路径"},
		},
		{
			ID: "meeting-2", Title: "风险评审会", Date: "2026-12-01",
			Attendees: []string{"周岩", "产品负责人"},
			Summary:   "评审第三方支付接口稳定性及移动端测试资源问题。",
			Decisions: []string{"为支付接口增加熔断与降级预案"},
		},
	}

	s.riskSeq = 3
	s.risks = []model.Risk{
		{
			ID: "risk-1", Title: "第三方支付接口抖动", Level: "高",
			Description: "支付通道近一周出现 3 次超时，影响下单成功率。",
			Mitigation:  "增加本地重试与熔断降级，并与供应商对齐 SLA。",
			Status:      model.RiskOpen, UpdatedAt: seedTime,
		},
		{
			ID: "risk-2", Title: "移动端测试机不足", Level: "中",
			Description: "回归测试缺少两款主流 Android 机型。",
			Mitigation:  "向测试平台租借设备，本周内补齐。",
			Status:      model.RiskOpen, UpdatedAt: seedTime,
		},
		{
			ID: "risk-3", Title: "旧密码登录下线窗口", Level: "低",
			Description: "SSO 上线后旧入口需要安排下线通知。",
			Mitigation:  "已发布下线公告并设置两周观察期。",
			Status:      model.RiskClosed, UpdatedAt: seedTime,
		},
	}
}

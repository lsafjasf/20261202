package main

import "time"

func seedState(now time.Time) *State {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := func(offset int) string {
		return today.AddDate(0, 0, offset).Format("2006-01-02")
	}
	stamp := func(offsetDays, hour int) time.Time {
		return today.AddDate(0, 0, offsetDays).Add(time.Duration(hour) * time.Hour)
	}
	decided := stamp(-4, 15)
	meetingName := decided.Format("01 月 02 日") + " · 增长体验周会"

	st := &State{
		SchemaVersion: 1,
		Revision:      18,
		UpdatedAt:     now,
		Meeting: Meeting{
			ID:        "MTG-2026-11-26",
			Title:     "增长体验周会",
			StartedAt: decided,
			Attendees: []string{"林岚", "江屿", "苏禾", "罗晴", "陈墨", "周可", "俞宁"},
		},
		Decisions: []*Decision{
			{
				ID: "DEC-101", Title: "新手引导改为场景化任务",
				Summary: "首次进入后直接完成一个真实场景任务，不再以多页功能说明开场。",
				Meeting: meetingName, Owner: "林岚", Status: decisionActive,
				SourceQuote: "先把首次关键动作前置，别继续堆功能说明。",
				DecidedAt:   decided, UpdatedAt: stamp(-1, 11), StatusHistory: []StatusChange{},
			},
			{
				ID: "DEC-102", Title: "企业版试用申请启用双人审批",
				Summary: "所有新试用申请需业务负责人和财务代表同时确认，保留审批留痕。",
				Meeting: meetingName, Owner: "江屿", Status: decisionActive,
				SourceQuote: "额度不是问题，责任链不清楚才是问题。",
				DecidedAt:   decided, UpdatedAt: stamp(-2, 10), StatusHistory: []StatusChange{},
			},
			{
				ID: "DEC-103", Title: "邀请奖励继续沿用固定返现",
				Summary: "维持每位被邀请人 30 元的固定奖励，不改变核销规则。",
				Meeting: meetingName, Owner: "苏禾", Status: decisionSuperseded,
				SourceQuote: "这一版先不引入复杂规则，确保月底能上线。",
				DecidedAt:   decided, UpdatedAt: stamp(-2, 16),
				SupersededBy: "DEC-104",
				StatusHistory: []StatusChange{
					{From: decisionActive, To: decisionSuperseded, At: stamp(-2, 16), Actor: "苏禾", Reason: "被 DEC-104 阶梯返现决定替代"},
				},
			},
			{
				ID: "DEC-104", Title: "邀请奖励切换为阶梯返现",
				Summary: "按有效邀请人数分 30 / 45 / 60 元三档结算，设置单账号月上限。",
				Meeting: "11 月 30 日 · 奖励策略临时评审", Owner: "苏禾", Status: decisionActive,
				SourceQuote: "把预算留给真正带来有效激活的人。",
				DecidedAt:   stamp(-2, 16), UpdatedAt: stamp(-2, 17),
				Supersedes:    []string{"DEC-103"},
				StatusHistory: []StatusChange{},
			},
			{
				ID: "DEC-105", Title: "支付失败页增加人工客服入口",
				Summary: "高价值订单支付失败时展示人工客服入口，首轮覆盖企业版订单。",
				Meeting: "11 月 27 日 · 支付体验复盘", Owner: "江屿", Status: decisionReopened,
				SourceQuote: "先让客户找得到人，再讨论自动化兜底。",
				DecidedAt:   stamp(-3, 11), UpdatedAt: stamp(-1, 9),
				StatusHistory: []StatusChange{
					{From: decisionActive, To: decisionReopened, At: stamp(-1, 9), Actor: "江屿", Reason: "客服团队反馈需要重新讨论兜底话术边界"},
				},
			},
		},
	}

	st.Actions = seedActions(day, stamp)
	st.FollowUps = seedFollowUps(day, stamp)
	st.Events = seedEvents(stamp)
	st.Derived = make(map[string]*Derived)
	Recalculate(st, seedNodeIDs(st), now)
	st.Recalcs = []RecalcRun{{
		ID: "RC-18", At: now, Trigger: "bootstrap",
		Reason: "载入工作区并建立初始依赖图",
		Seeds:  seedNodeIDs(st), Affected: seedNodeIDs(st),
		Revision: 18, DurationMS: 2,
	}}
	return st
}

func seedFollowUps(day func(int) string, stamp func(int, int) time.Time) []*FollowUp {
	return []*FollowUp{
		{
			ID: "TASK-301", DecisionID: "DEC-101", ActionID: "ACT-202",
			Title: "确认灰度看板的埋点口径", Type: "followup", Owner: "陈墨",
			DueDate: day(4), Status: taskOpen,
			CreatedAt: stamp(-1, 10), UpdatedAt: stamp(-1, 10),
			StatusHistory: []StatusChange{},
		},
		{
			ID: "TASK-302", DecisionID: "DEC-102", ActionID: "ACT-203",
			Title: "与财务复核审批 SLA", Type: "followup", Owner: "罗晴",
			DueDate: day(2), Status: taskInProgress,
			CreatedAt: stamp(-2, 10), UpdatedAt: stamp(-1, 15),
			StatusHistory: []StatusChange{
				{From: taskOpen, To: taskInProgress, At: stamp(-1, 15), Actor: "罗晴", Reason: "已拿到财务排期"},
			},
		},
		{
			ID: "TASK-303", DecisionID: "DEC-105", ActionID: "ACT-207",
			Title: "重新评估支付失败兜底话术", Type: "rediscuss", Owner: "江屿",
			DueDate: day(3), Status: taskOpen,
			CreatedAt: stamp(-1, 9), UpdatedAt: stamp(-1, 9),
			StatusHistory: []StatusChange{},
		},
	}
}

func seedEvents(stamp func(int, int) time.Time) []Event {
	return []Event{
		{
			ID: "EVT-SEED-01", At: stamp(-2, 16), Kind: "status_change",
			EntityType: "decision", EntityID: "DEC-103", Actor: "苏禾",
			Summary: "DEC-103 被 DEC-104 废止",
			Detail:  "新决定将固定返现改为阶梯返现", Revision: 12,
		},
		{
			ID: "EVT-SEED-02", At: stamp(-2, 16), Kind: "status_change",
			EntityType: "action", EntityID: "ACT-204", Actor: "苏禾",
			Summary: "ACT-204 随旧决定自动废止",
			Detail:  "只重算 DEC-103 分支中的行动项", Revision: 12,
		},
		{
			ID: "EVT-SEED-03", At: stamp(-1, 9), Kind: "evidence_added",
			EntityType: "action", EntityID: "ACT-207", Actor: "江屿",
			Summary: "ACT-207 补充完成证据并标记完成",
			Detail:  "企业版灰度漏斗截图与客服点击率 +18.6%", Revision: 15,
		},
		{
			ID: "EVT-SEED-04", At: stamp(-1, 9), Kind: "rediscuss",
			EntityType: "decision", EntityID: "DEC-105", Actor: "江屿",
			Summary: "DEC-105 发起重新讨论",
			Detail:  "保留完成证据，新建后续任务 TASK-303", Revision: 16,
		},
		{
			ID: "EVT-SEED-05", At: stamp(-1, 10), Kind: "owner_change",
			EntityType: "action", EntityID: "ACT-202", Actor: "林岚",
			Summary: "ACT-202 负责人由许澄变更为陈墨",
			Detail:  "许澄转岗，指标口径由陈墨接手", Revision: 17,
		},
	}
}

func seedNodeIDs(st *State) []string {
	ids := make([]string, 0, len(st.Decisions)+len(st.Actions)+len(st.FollowUps))
	for _, d := range st.Decisions {
		ids = append(ids, d.ID)
	}
	for _, a := range st.Actions {
		ids = append(ids, a.ID)
	}
	for _, t := range st.FollowUps {
		ids = append(ids, t.ID)
	}
	return uniqueSorted(ids)
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func seedActions(day func(int) string, stamp func(int, int) time.Time) []*Action {
	return []*Action{
		{
			ID: "ACT-201", DecisionID: "DEC-101", Title: "拆出场景化引导三套文案",
			Owner: "周可", DueDate: day(2), Status: actionInProgress,
			CreatedAt: stamp(-4, 16), UpdatedAt: stamp(-2, 14),
			StatusHistory: []StatusChange{
				{From: actionOpen, To: actionInProgress, At: stamp(-2, 14), Actor: "周可", Reason: "文案方向已对齐，开始拆稿"},
			},
		},
		{
			ID: "ACT-202", DecisionID: "DEC-101", Title: "完成灰度指标看板配置",
			Owner: "陈墨", DueDate: day(-2), Status: actionOpen,
			CreatedAt: stamp(-4, 16), UpdatedAt: stamp(-1, 10),
			OwnerHistory: []OwnerChange{
				{From: "许澄", To: "陈墨", At: stamp(-1, 10), Actor: "林岚", Note: "许澄转岗，指标口径由陈墨接手"},
			},
		},
		{
			ID: "ACT-203", DecisionID: "DEC-102", Title: "上线双人审批开关",
			Owner: "罗晴", DueDate: day(7), Status: actionInProgress,
			CreatedAt: stamp(-4, 16), UpdatedAt: stamp(-2, 10),
			StatusHistory: []StatusChange{
				{From: actionOpen, To: actionInProgress, At: stamp(-2, 10), Actor: "罗晴", Reason: "审批服务已进入联调"},
			},
		},
		{
			ID: "ACT-204", DecisionID: "DEC-103", Title: "更新邀请奖励规则页",
			Owner: "苏禾", DueDate: day(-5), Status: actionSuperseded,
			CreatedAt: stamp(-4, 16), UpdatedAt: stamp(-2, 16),
			StatusHistory: []StatusChange{
				{From: actionOpen, To: actionSuperseded, At: stamp(-2, 16), Actor: "苏禾", Reason: "被 DEC-104 阶梯返现决定替代"},
			},
		},
		{
			ID: "ACT-205", DecisionID: "DEC-104", Title: "配置阶梯返现规则与限额",
			Owner: "苏禾", DueDate: day(10), Status: actionOpen,
			CreatedAt: stamp(-2, 16), UpdatedAt: stamp(-2, 16),
		},
		{
			ID: "ACT-206", DecisionID: "DEC-104", Title: "补发首轮阶梯奖励",
			Owner: "俞宁", DueDate: day(1), Status: actionOpen,
			CreatedAt: stamp(-2, 16), UpdatedAt: stamp(-2, 16),
		},
		{
			ID: "ACT-207", DecisionID: "DEC-105", Title: "上线企业版支付失败客服入口",
			Owner: "江屿", DueDate: day(-1), Status: actionDone,
			CreatedAt: stamp(-3, 12), UpdatedAt: stamp(-1, 9),
			CompletedAt: ptrTime(stamp(-1, 9)),
			StatusHistory: []StatusChange{
				{From: actionOpen, To: actionInProgress, At: stamp(-2, 9), Actor: "江屿", Reason: "入口已进入发布清单"},
				{From: actionInProgress, To: actionDone, At: stamp(-1, 9), Actor: "江屿", Reason: "灰度环境验证通过"},
			},
			Evidence: []Evidence{
				{ID: "EVD-001", Summary: "企业版灰度漏斗截图与客服点击率 +18.6%", Link: "https://example.local/evidence/pay-fallback", AddedBy: "江屿", At: stamp(-1, 9)},
			},
		},
	}
}

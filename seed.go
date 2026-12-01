package main

// seedThreads returns demo threads exercising the tricky cases: out-of-order
// arrival, duplicate message copies, missing attachments, and duplicate
// attachment names across messages.
func seedThreads() []Thread {
	return []Thread{
		{
			ID:      "t-001",
			Subject: "Q4 发布计划评审",
			Messages: []Message{
				{
					ID: "m1", ThreadID: "t-001",
					From: "pm@example.com", To: []string{"dev@example.com", "qa@example.com"},
					Subject: "Q4 发布计划评审",
					Body:    "各位好，这里汇总 Q4 发布计划的讨论背景。原计划 10 月底冻结需求，但因为合规审查延后了一周。请大家先阅读《合规清单.xlsx》了解约束。",
					SentAt:  "2026-10-08T09:00:00+08:00", Arrival: 0,
					Attachments: []Attachment{{Name: "合规清单.xlsx", Present: true}},
				},
				{
					ID: "m2", ThreadID: "t-001",
					From: "qa@example.com", To: []string{"pm@example.com"},
					Subject: "Re: Q4 发布计划评审",
					Body:    "测试侧结论：回归测试需要 5 个工作日。请确认冻结时间是否可以顺延到 11 月 6 日。另外我这边没有收到《合规清单.xlsx》，麻烦重发一下。",
					SentAt:  "2026-10-09T14:30:00+08:00", Arrival: 1,
				},
				{
					// Arrived after m4 but sent earlier: time disorder.
					ID: "m3", ThreadID: "t-001",
					From: "dev@example.com", To: []string{"pm@example.com"},
					Subject: "Re: Q4 发布计划评审",
					Body:    "开发评估完成，工作量约 12 人日。需要产品确认需求冻结范围后再排期。",
					SentAt:  "2026-10-09T10:05:00+08:00", Arrival: 3,
				},
				{
					ID: "m4", ThreadID: "t-001",
					From: "pm@example.com", To: []string{"dev@example.com", "qa@example.com"},
					Subject: "Re: Q4 发布计划评审",
					Body:    "结论：需求冻结定为 11 月 6 日，发布日定为 11 月 20 日。请开发在周五前提交排期表，请 QA 同步更新测试计划。",
					SentAt:  "2026-10-10T11:00:00+08:00", Arrival: 2,
					Attachments: []Attachment{{Name: "排期模板.xlsx", Present: true}},
				},
				{
					// Duplicate copy of m4 (same content re-delivered).
					ID: "m4-copy", ThreadID: "t-001",
					From: "pm@example.com", To: []string{"dev@example.com", "qa@example.com"},
					Subject: "Re: Q4 发布计划评审",
					Body:    "结论：需求冻结定为 11 月 6 日，发布日定为 11 月 20 日。请开发在周五前提交排期表，请 QA 同步更新测试计划。",
					SentAt:  "2026-10-10T11:00:00+08:00", Arrival: 4,
					CopyOf: "m4",
					Attachments: []Attachment{
						// Same attachment name as m4, but content missing.
						{Name: "排期模板.xlsx", Present: false},
					},
				},
			},
		},
		{
			ID:      "t-002",
			Subject: "机房迁移窗口确认",
			Messages: []Message{
				{
					ID: "n1", ThreadID: "t-002",
					From: "ops@example.com", To: []string{"infra@example.com"},
					Subject: "机房迁移窗口确认",
					Body:    "背景：老机房租约 12 月底到期，需要在此之前完成迁移。初步窗口定在 12 月 14 日凌晨。请基础设施团队确认该窗口是否可行。",
					SentAt:  "2026-11-20T16:00:00+08:00", Arrival: 0,
				},
				{
					ID: "n2", ThreadID: "t-002",
					From: "infra@example.com", To: []string{"ops@example.com"},
					Subject: "Re: 机房迁移窗口确认",
					Body:    "结论：12 月 14 日凌晨窗口可行，但需要提前 48 小时冻结变更。请提供迁移清单《inventory.csv》的最终版。",
					SentAt:  "2026-11-21T09:20:00+08:00", Arrival: 1,
				},
			},
		},
	}
}

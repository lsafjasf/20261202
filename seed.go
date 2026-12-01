package main

import (
	"fmt"
	"time"
)

func seedData() StoreData {
	return seedDataAt(time.Now())
}

func seedDataAt(now time.Time) StoreData {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cnDate := func(offset int) string {
		date := today.AddDate(0, 0, offset)
		return fmt.Sprintf("%d 月 %d 日", date.Month(), date.Day())
	}
	ago := func(minutes int) string {
		return now.Add(-time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	}

	messages := []Message{
		{
			ID: "msg_email_migration", Kind: "email",
			Title: "Q4 数据迁移验收时间确认", Sender: "林晓", SenderRole: "客户成功",
			OccurredAt: ago(190), Unread: true, Labels: []string{"客户", "验收"},
			Body: "陈默，客户希望我们在 " + cnDate(3) + " 前完成 Q4 数据迁移的验收，并同步当前风险清单。请在周四前回复一份可执行排期，如果字段映射还有阻塞项，也请一并标注。",
		},
		{
			ID: "msg_chat_growth", Kind: "chat",
			Title: "新用户引导实验埋点方案", Sender: "王柠", SenderRole: "增长产品",
			Participants: []string{"陈默", "王柠", "唐可"}, OccurredAt: ago(150), Unread: true,
			Labels: []string{"增长周会"},
			Body:   "@陈默 增长周会定了，" + cnDate(6) + " 前把新用户引导实验的埋点方案补齐，周四评审。事件字典里还缺首次引导完成和实验分流两个字段。",
		},
		{
			ID: "msg_email_website", Kind: "email",
			Title: "官网改版上线阻塞项", Sender: "周屿", SenderRole: "研发负责人",
			OccurredAt: ago(220), Unread: true, Labels: []string{"上线", "风险"},
			Body: "支付回调文档还没更新，法务说隐私条款也必须在 " + cnDate(4) + " 前确认。请拉齐相关负责人，在今天下班前给出明确的上线结论，否则本周窗口需要顺延。",
		},
		{
			ID: "msg_chat_copy", Kind: "chat",
			Title: "首页空状态文案", Sender: "唐可", SenderRole: "产品设计",
			Participants: []string{"陈默", "唐可"}, OccurredAt: ago(55),
			Labels: []string{"设计走查"},
			Body:   "首页空状态文案还差移动端版本，今天下班前回复我最终文案，明天设计走查要用。语气保持轻松，不要出现感叹号。",
		},
		{
			ID: "msg_email_visits", Kind: "email",
			Title: "12 月客户回访名单", Sender: "韩梅", SenderRole: "客户运营",
			OccurredAt: ago(240), Labels: []string{"运营", "续约"},
			Body: "请在周五前补齐 12 月客户回访名单，重点关注续约风险客户和上月未解决问题。名单放到共享表格即可，备注一列写明建议回访时间。",
		},
		{
			ID: "msg_chat_regression", Kind: "chat",
			Title: "API 兼容性回归", Sender: "罗一", SenderRole: "后端工程",
			Participants: []string{"陈默", "罗一"}, OccurredAt: ago(130),
			Labels: []string{"研发"},
			Body:   "新版本 SDK 已经合并，麻烦尽快跑一遍 API 兼容性回归，有阻塞项直接 @我。重点看旧版鉴权头和分页参数。",
		},
		{
			ID: "msg_email_lunch", Kind: "email",
			Title: "周五团队午餐投票", Sender: "行政小助手", SenderRole: "行政",
			OccurredAt: ago(250), Labels: []string{"团队"},
			Body: "周五团队午餐投票已经开放，请大家在明天下班前选择想吃的餐厅。本次有两家新店参与，结果会在群里同步。",
		},
	}

	view := func(id string) (Message, string, string) {
		for _, message := range messages {
			if message.ID == id {
				quote, label := selectEvidence(message, "")
				return message, quote, label
			}
		}
		panic("seed message not found: " + id)
	}
	seedTask := func(id string, status string, title string, dueAt string) Task {
		message, quote, label := view(id)
		draft := buildDraft([]Message{message}, now)
		due := dueAt
		if due == "" {
			due = draft.DueAt
		}
		return Task{
			ID: stableTaskID([]string{id}), Title: title, DueAt: due,
			Background: draft.Background, Priority: draft.Priority, Status: status,
			Sources:  []SourceRef{sourceFromMessage(message, quote)},
			Evidence: []Evidence{{MessageID: id, Quote: quote, Label: label}},
			Model:    mockModelName, CreatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
			UpdatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339), Revision: 1,
		}
	}

	return StoreData{
		Version:  1,
		Messages: messages,
		Tasks: []Task{
			seedTask("msg_email_visits", "todo", "补齐 12 月客户回访名单", today.AddDate(0, 0, 2).Format("2006-01-02")),
			seedTask("msg_email_lunch", "done", "确认周五团队午餐", today.Format("2006-01-02")),
		},
	}
}

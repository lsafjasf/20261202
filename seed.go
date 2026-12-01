package main

import (
	"fmt"
	"time"
)

// seed fills an empty store with sample mail, including a cross-account
// duplicate thread to demonstrate dedupe/merge.
func seed(s *Store) {
	now := time.Now()
	samples := []Message{
		{
			MessageID: "<q4-plan-1@corp.com>", Account: "work@corp.com",
			From: "boss@corp.com", To: []string{"me@corp.com"},
			Subject: "Q4 规划评审 - 请审批",
			Body:    "请在明天前完成 Q4 规划文档的审批，action required。截止明天 18:00。",
			Date:    now.Add(-3 * time.Hour),
		},
		{
			MessageID: "<invoice-8812@bank.com>", Account: "personal@gmail.com",
			From: "alerts@bank.com", To: []string{"me@gmail.com"},
			Subject: "您的信用卡账单已生成",
			Body:    "本期账单截止 2026-12-05 还款，请务必及时 follow up。",
			Date:    now.Add(-26 * time.Hour),
		},
		{
			MessageID: "<newsletter-42@news.io>", Account: "personal@gmail.com",
			From: "newsletter@news.io", To: []string{"me@gmail.com"},
			Subject: "本周科技要闻速递",
			Body:    "欢迎阅读本周新闻简报。",
			Date:    now.Add(-2 * time.Hour),
		},
		{
			MessageID: "<deploy-77@corp.com>", Account: "work@corp.com",
			From: "pm@corp.com", To: []string{"team@corp.com"},
			Subject: "发布窗口确认",
			Body:    "请回复确认本周五发布窗口，RSVP by 2026-12-04。",
			Date:    now.Add(-5 * time.Hour),
		},
		// Same thread reported by a second account: should merge, not duplicate.
		{
			MessageID: "<deploy-77@corp.com>", Account: "backup@corp.com",
			From: "pm@corp.com", To: []string{"team@corp.com"},
			Subject: "发布窗口确认",
			Body:    "请回复确认本周五发布窗口，RSVP by 2026-12-04。",
			Date:    now.Add(-5 * time.Hour),
		},
		{
			MessageID: "<deploy-78@corp.com>", Account: "backup@corp.com",
			From: "pm@corp.com", To: []string{"team@corp.com"},
			Subject: "Re: 发布窗口确认",
			Body:    "补充：窗口提前到今天 EOD，请尽快确认。",
			Date:    now.Add(-1 * time.Hour),
		},
		{
			MessageID: "<lunch-9@friend.com>", Account: "personal@gmail.com",
			From: "friend@friend.com", To: []string{"me@gmail.com"},
			Subject: "周末聚餐？",
			Body:    "这周末有空一起吃饭吗？",
			Date:    now.Add(-8 * time.Hour),
		},
	}
	for _, m := range samples {
		if _, _, err := s.Ingest(m); err != nil {
			panic(fmt.Sprintf("seed: %v", err))
		}
	}
}

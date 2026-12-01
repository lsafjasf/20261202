package store

import "feedback2card/internal/models"

// seedDatabase 提供首次启动时的演示数据，包含一组跨渠道重复上报。
func seedDatabase() *Database {
	t1 := "2026-11-30T02:10:00Z"
	t2 := "2026-11-30T09:24:00Z"
	t3 := "2026-12-01T01:05:00Z"

	return &Database{
		Feedbacks: []models.Feedback{
			{
				ID:              "fb-seed-checkout",
				Fingerprint:     Fingerprint("iOS 端购物车结算时点击提交订单一直转圈，等了很久最后提示支付失败，购物车里的商品还在。"),
				Content:         "iOS 端购物车结算时点击提交订单一直转圈，等了很久最后提示支付失败，购物车里的商品还在。",
				PrimaryChannel:  "app_store",
				Status:          "new",
				SubmissionCount: 3,
				AffectedUserIDs: []string{"u1001", "u1002", "u1042"},
				Evidence: []models.Evidence{
					{
						Channel: "app_store", Excerpt: "App Store 评论：提交订单转圈后支付失败",
						UserIDs: []string{"u1001", "u1042"}, Count: 2, FirstAt: t1, LastAt: t3,
					},
					{
						Channel: "customer_ticket", Excerpt: "工单 #88231：iOS 结算支付失败，商品仍在购物车",
						UserIDs: []string{"u1002"}, Count: 1, FirstAt: t2, LastAt: t2,
					},
				},
				FirstAt: t1,
				LastAt:  t3,
			},
			{
				ID:              "fb-seed-search",
				Fingerprint:     Fingerprint("搜索结果里筛选“仅看有货”之后，翻到第二页筛选条件会失效，又出现无货商品。"),
				Content:         "搜索结果里筛选“仅看有货”之后，翻到第二页筛选条件会失效，又出现无货商品。",
				PrimaryChannel:  "in_app_feedback",
				Status:          "new",
				SubmissionCount: 1,
				AffectedUserIDs: []string{"u2033"},
				Evidence: []models.Evidence{
					{
						Channel: "in_app_feedback", Excerpt: "应用内反馈：翻页后库存筛选失效",
						UserIDs: []string{"u2033"}, Count: 1, FirstAt: t2, LastAt: t2,
					},
				},
				FirstAt: t2,
				LastAt:  t2,
			},
			{
				ID:              "fb-seed-darkmode",
				Fingerprint:     Fingerprint("夜间模式下消息中心的未读数字颜色和背景几乎一样，看不清有几条未读。"),
				Content:         "夜间模式下消息中心的未读数字颜色和背景几乎一样，看不清有几条未读。",
				PrimaryChannel:  "wechat",
				Status:          "new",
				SubmissionCount: 2,
				AffectedUserIDs: []string{"u3051", "u3090"},
				Evidence: []models.Evidence{
					{
						Channel: "wechat", Excerpt: "公众号留言：夜间模式未读数字看不清",
						UserIDs: []string{"u3051", "u3090"}, Count: 2, FirstAt: t1, LastAt: t3,
					},
				},
				FirstAt: t1,
				LastAt:  t3,
			},
		},
		Cards: []models.ReqCard{},
	}
}

package seed

import (
	"time"

	"gapanalysis/internal/model"
)

func buildArticles(now time.Time) []model.Article {
	//nolint:lll // Chinese sample titles are intentionally long
	return []model.Article{
		article("art-0001", "用户增长实战：从拉新到留存的完整漏斗拆解", "官方公众号", now.Add(-20*24*time.Hour)),
		article("art-0002", "新增注册转化率提升 30% 的五个关键动作", "产品周报", now.Add(-18*24*time.Hour)),
		article("art-0003", "沉默用户召回策略：Push 与短信的组合拳", "产品周报", now.Add(-15*24*time.Hour)),
		article("art-0004", "DAU 连续三月增长背后的活跃体系设计", "官方公众号", now.Add(-12*24*time.Hour)),
		article("art-0005", "获客成本居高不下？渠道投放归因模型实践", "市场部资料", now.Add(-10*24*time.Hour)),

		article("art-0006", "需求优先级怎么排：RICE 模型在产品团队的落地", "产品周报", now.Add(-16*24*time.Hour)),
		article("art-0007", "用用户反馈驱动 Roadmap：需求池治理实践", "产品周报", now.Add(-9*24*time.Hour)),

		article("art-0008", "埋点方案设计指南：让每个指标都可追溯", "技术博客", now.Add(-17*24*time.Hour)),
		article("art-0009", "数据看板搭建实录：从指标定义到自助分析", "技术博客", now.Add(-13*24*time.Hour)),
		article("art-0010", "产品数据分析的三个层次：描述、诊断与预测", "官方公众号", now.Add(-8*24*time.Hour)),
		article("art-0011", "A/B 实验平台如何支撑数据驱动决策", "技术博客", now.Add(-6*24*time.Hour)),

		article("art-0012", "微服务拆分的边界原则：DDD 在团队的实践", "技术博客", now.Add(-19*24*time.Hour)),
		article("art-0013", "从单体到微服务：一次不停机的架构演进", "技术博客", now.Add(-14*24*time.Hour)),
		article("art-0014", "分布式事务选型：TCC、Saga 与本地消息表", "技术博客", now.Add(-11*24*time.Hour)),
		article("art-0015", "服务网格 Service Mesh 落地：流量治理实战", "技术博客", now.Add(-5*24*time.Hour)),

		article("art-0016", "一次 P0 故障复盘：监控告警为什么没拦住", "技术博客", now.Add(-7*24*time.Hour)),
		article("art-0017", "构建全链路监控体系：从指标采集到链路追踪", "技术博客", now.Add(-4*24*time.Hour)),

		article("art-0018", "接口延迟从 800ms 降到 80ms 的性能优化清单", "技术博客", now.Add(-3*24*time.Hour)),

		article("art-0019", "品牌升级背后：我们如何重塑对外传播口径", "官方公众号", now.Add(-16*24*time.Hour)),
		article("art-0020", "一篇爆款公关稿的诞生：口碑事件策划复盘", "官方公众号", now.Add(-12*24*time.Hour)),

		article("art-0021", "公众号选题库搭建：让内容营销不再靠灵感", "官方公众号", now.Add(-14*24*time.Hour)),
		article("art-0022", "爆款标题的 10 个公式与自检清单", "官方公众号", now.Add(-10*24*time.Hour)),
		article("art-0023", "内容矩阵运营：知乎、公众号与视频号协同", "市场部资料", now.Add(-7*24*time.Hour)),
		article("art-0024", "从阅读量到留资：内容营销的转化闭环", "市场部资料", now.Add(-2*24*time.Hour)),

		article("art-0025", "用户生命周期分层运营：新客、成长与流失预警", "产品周报", now.Add(-11*24*time.Hour)),
		article("art-0026", "流失用户召回实验：短信文案 A/B 测试", "产品周报", now.Add(-3*24*time.Hour)),
		article("art-0027", "客户生命周期管理：私域复购体系搭建指南", "市场部资料", now.Add(-6*24*time.Hour)),
		article("art-0028", "高价值客户的复购唤醒：会员权益设计", "市场部资料", now.Add(-1*24*time.Hour)),

		article("art-0029", "大模型在客服场景的落地：智能问答机器人实践", "技术博客", now.Add(-20*time.Hour)),

		excludedArticle(
			"art-0030",
			"用户增长周会纪要：本周数据同步（重复稿件）",
			"内部资料",
			"与 art-0001《用户增长实战：从拉新到留存的完整漏斗拆解》重复，经运营核对后排除",
			now.Add(-26*time.Hour),
		),
	}
}

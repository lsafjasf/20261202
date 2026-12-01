package seed

import (
	"time"

	"gapanalysis/internal/model"
)

func buildTopics(now time.Time) []model.Topic {
	at := now.Add(-30 * 24 * time.Hour)
	mk := func(id, name, dept string, kws []string) model.Topic {
		return model.Topic{
			ID:         id,
			Name:       name,
			Department: dept,
			Keywords:   kws,
			Kind:       "planned",
			Status:     model.StatusActive,
			CreatedAt:  at,
			UpdatedAt:  at,
		}
	}
	return []model.Topic{
		mk("t-growth", "用户增长", "产品部", []string{"用户增长", "拉新", "获客", "留存", "活跃", "转化"}),
		mk("t-req", "需求管理", "产品部", []string{"需求", "优先级", "Roadmap", "反馈"}),
		mk("t-data", "数据分析", "产品部", []string{"数据分析", "指标", "看板", "埋点", "数据"}),
		mk("t-lc-p", "用户生命周期运营", "产品部", []string{"生命周期", "分层", "用户运营", "召回", "流失"}),

		mk("t-arch", "微服务架构", "技术部", []string{"微服务", "架构", "服务拆分", "分布式", "服务网格"}),
		mk("t-stab", "稳定性监控", "技术部", []string{"监控", "告警", "稳定性", "故障"}),
		mk("t-perf", "性能优化", "技术部", []string{"性能", "优化", "延迟", "吞吐"}),
		mk("t-ai", "AI 能力落地", "技术部", []string{"AI", "大模型", "LLM", "智能", "问答机器人"}),

		mk("t-brand", "品牌传播", "市场部", []string{"品牌", "传播", "公关", "口碑"}),
		mk("t-content", "内容营销", "市场部", []string{"内容营销", "公众号", "选题", "爆款", "内容矩阵"}),
		mk("t-lc-m", "客户生命周期营销", "市场部", []string{"生命周期", "客户", "私域", "复购", "会员"}),
		mk("t-oversea", "海外市场拓展", "市场部", []string{"海外", "出海", "跨境", "本地化"}),

		mk("t-cs", "客户成功", "客户成功部", []string{"客户成功", "续约", "续费", "Churn"}),
	}
}

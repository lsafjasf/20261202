package seed

import (
	"time"

	"metriccaliber/internal/model"
	"metriccaliber/internal/store"
)

var baseTime = time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)

func metrics() []*model.Metric {
	return []*model.Metric{
		{
			ID:             "M-0001",
			Name:           "月活跃用户数 MAU",
			Category:       "用户增长",
			CurrentVersion: 2,
			Versions: []model.MetricVersion{
				{
					Version: 1, Formula: "COUNT(DISTINCT user_id) WHERE event='login'",
					Scope: "全量注册用户，含内部测试账号", TimeWindow: "自然月（每月1日至月末）",
					Description: "统计当月至少登录一次的去重用户数", Owner: "王敏",
					CreatedAt: baseTime, Note: "初版口径",
				},
				{
					Version: 2, Formula: "COUNT(DISTINCT user_id) WHERE event IN ('login','app_open')",
					Scope: "全量注册用户，剔除内部测试账号", TimeWindow: "自然月（每月1日至月末）",
					Description: "统计当月有登录或 App 打开行为的去重用户数", Owner: "王敏",
					CreatedAt: baseTime.AddDate(0, 1, 0), Note: "纳入 app_open 事件并剔除测试账号",
				},
			},
		},
		{
			ID:             "M-0002",
			Name:           "订单转化率",
			Category:       "交易分析",
			CurrentVersion: 1,
			Versions: []model.MetricVersion{
				{
					Version: 1, Formula: "paid_orders / visit_uv",
					Scope: "全站 H5 与 App 流量，含取消订单", TimeWindow: "自然周（周一至周日）",
					Description: "支付订单数除以访问独立访客数", Owner: "李强",
					CreatedAt: baseTime, Note: "初版口径",
				},
			},
		},
		{
			ID:             "M-0003",
			Name:           "净收入留存率 NRR",
			Category:       "商业分析",
			CurrentVersion: 1,
			Versions: []model.MetricVersion{
				{
					Version: 1, Formula: "(ARR_start + expansion - churn - downgrade) / ARR_start",
					Scope: "全部付费企业客户，含已流失客户", TimeWindow: "滚动 12 个月（TTM）",
					Description: "衡量存量客户收入在一年内的留存与扩张情况", Owner: "陈静",
					CreatedAt: baseTime, Note: "初版口径",
				},
			},
		},
	}
}

func assets() []*model.Asset {
	return []*model.Asset{
		{
			ID: "C-0001", Name: "MAU 趋势折线图", Type: model.AssetChart, Owner: "赵琳",
			Path: "看板/增长概览/MAU趋势", MetricRefs: []string{"M-0001"},
			Published: true, SnapshotVersion: map[string]int{"M-0001": 1},
			LastPublishedAt: "2026-10-05T10:00:00Z",
		},
		{
			ID: "C-0002", Name: "新客转化漏斗图", Type: model.AssetChart, Owner: "李强",
			Path: "看板/交易分析/转化漏斗", MetricRefs: []string{"M-0002", "M-0001"},
			Published:       true,
			SnapshotVersion: map[string]int{"M-0002": 1, "M-0001": 1},
			LastPublishedAt: "2026-10-12T03:30:00Z",
		},
		{
			ID: "C-0003", Name: "NRR 客户分层柱图", Type: model.AssetChart, Owner: "陈静",
			Path: "看板/商业分析/NRR分层", MetricRefs: []string{"M-0003"},
			Published: false,
		},
		{
			ID: "R-0001", Name: "月度经营分析报告", Type: model.AssetReport, Owner: "周婷",
			Path: "报表/管理层/月度经营分析", MetricRefs: []string{"M-0001", "M-0002", "M-0003"},
			Published:       true,
			SnapshotVersion: map[string]int{"M-0001": 1, "M-0002": 1, "M-0003": 1},
			LastPublishedAt: "2026-11-01T08:00:00Z",
		},
		{
			ID: "R-0002", Name: "增长团队周报", Type: model.AssetReport, Owner: "赵琳",
			Path: "报表/增长团队/周报", MetricRefs: []string{"M-0001"},
			Published: false,
		},
		{
			ID: "A-0001", Name: "MAU 异常告警任务", Type: model.AssetAutomation, Owner: "孙浩",
			Path: "自动化/告警/MAU异常检测", MetricRefs: []string{"M-0001"},
			Published: true, SnapshotVersion: map[string]int{"M-0001": 1},
			LastPublishedAt: "2026-10-20T02:00:00Z",
		},
		{
			ID: "A-0002", Name: "转化率周报推送任务", Type: model.AssetAutomation, Owner: "孙浩",
			Path: "自动化/推送/转化率周报", MetricRefs: []string{"M-0002"},
			Published: false,
		},
		{
			ID: "A-0003", Name: "NRR 季度汇总任务", Type: model.AssetAutomation, Owner: "陈静",
			Path: "自动化/汇总/NRR季度", MetricRefs: []string{"M-0003", "M-0001"},
			Published: false,
		},
	}
}

// Seed 在数据库为空时写入演示数据。
func Seed(db *store.DB) error {
	if len(db.ListMetrics()) > 0 {
		return nil
	}
	for _, m := range metrics() {
		if err := db.SaveMetric(m); err != nil {
			return err
		}
	}
	for _, a := range assets() {
		db.SaveAsset(a)
	}
	db.SeedSeq()
	return nil
}

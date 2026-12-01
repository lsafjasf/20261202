package seed

import (
	"time"

	"anomalyexplainer/internal/model"
)

func buildEvents() []model.Event {
	return []model.Event{
		{
			ID: "evt_deploy_paygw_v283", Title: "支付网关发布 v2.8.3（CHG-20261201-07）",
			Type:  "deploy",
			Start: ts(2026, time.December, 1, 19, 45), End: ts(2026, time.December, 1, 20, 20),
			Status: model.EventActive, Source: "变更管理平台",
			Detail: "支付网关 pay-gw 集群滚动发布 v2.8.3，调整下单链路超时与重试配置；发布后 node-07、node-03 超时率升高。",
			Impact: "下单接口 P99 时延 120ms → 480ms，网关超时错误率峰值 6.8%。",
		},
		{
			ID: "evt_incident_wxpay_2012", Title: "微信支付渠道超时故障通告（INC-20261201-11）",
			Type:  "incident",
			Start: ts(2026, time.December, 1, 20, 5), End: ts(2026, time.December, 1, 21, 40),
			Status: model.EventActive, Source: "渠道监控 / 微信支付商户平台",
			Detail: "微信支付网关侧返回 WXPAY_TIMEOUT，华东区域为主；渠道方 20:10 通告部分请求超时，21:40 通告恢复。",
			Impact: "微信支付成功率最低 88.9%，WXPAY_TIMEOUT 占支付错误 63%。",
		},
		{
			ID: "evt_campaign_1212_preheat", Title: "「12.12 抢先购」预热活动开启",
			Type:  "campaign",
			Start: ts(2026, time.December, 1, 18, 0), End: ts(2026, time.December, 2, 0, 0),
			Status: model.EventActive, Source: "营销活动平台",
			Detail: "晚会预热流量达到日常 2.4 倍，20:00 整点秒杀场次集中下单。",
			Impact: "下单 QPS 峰值 12,800（基线 5,300），支付网关 CPU 峰值 92%。",
		},
		{
			ID: "evt_pipeline_ods_delay", Title: "埋点 ETL 任务 ods_order_event 延迟告警",
			Type:  "pipeline",
			Start: ts(2026, time.December, 1, 20, 30), End: ts(2026, time.December, 1, 21, 10),
			Status: model.EventActive, Source: "数据平台调度",
			Detail: "ODS 层订单事件同步延迟约 40 分钟，晚高峰下单与支付回调事件未及时入仓，实时指标完整性下降。",
			Impact: "实时支付成功率口径少计约 1.8 万笔成功事件，数据完整度 82%。",
		},
		{
			ID: "evt_incident_unionpay_1130", Title: "银联云闪付通道短时超时（INC-20261201-06）",
			Type:  "incident",
			Start: ts(2026, time.December, 1, 11, 12), End: ts(2026, time.December, 1, 11, 46),
			Status: model.EventActive, Source: "渠道监控",
			Detail: "银联通道返回超时码，约 30 分钟后自行恢复，未影响其他支付方式。",
			Impact: "云闪付成功率最低 94.2%。",
		},
		{
			ID: "evt_batch_recon_noon", Title: "日间对账批处理占用网关连接池",
			Type:  "batch",
			Start: ts(2026, time.December, 1, 10, 55), End: ts(2026, time.December, 1, 11, 25),
			Status: model.EventActive, Source: "运维调度",
			Detail: "每日 11:00 对账批处理启动，批量查询与午间流量叠加，连接池使用率升高。",
			Impact: "支付网关连接池使用率峰值 88%，部分请求排队。",
		},
	}
}

func buildHistoryWindows() []model.HistoryWindow {
	return []model.HistoryWindow{
		{
			ID: "hist_20261111_double11", MetricID: "m_pay_success",
			Title: "2026 双 11 晚高峰网关容量告警",
			Start: ts(2026, time.November, 11, 20, 0), End: ts(2026, time.November, 11, 21, 30),
			DurationMin: 90, Baseline: 98.7, MinValue: 91.6,
			Profile:        []float64{0.5, 1.8, 4.6, 6.9, 7.1, 5.2, 2.4, 0.7},
			Outcome:        "紧急扩容支付网关并对秒杀流量限流后恢复；复盘确认大促流量超预期导致容量瓶颈。",
			ConfirmedCause: "大促流量导致支付网关容量瓶颈",
		},
		{
			ID: "hist_20261018_wxpay", MetricID: "m_pay_success",
			Title: "10-18 微信支付渠道抖动",
			Start: ts(2026, time.October, 18, 19, 30), End: ts(2026, time.October, 18, 21, 0),
			DurationMin: 90, Baseline: 98.6, MinValue: 90.4,
			Profile:        []float64{0.4, 1.6, 5.2, 8.2, 7.6, 4.8, 1.9, 0.3},
			Outcome:        "微信支付渠道侧故障，渠道恢复后指标回升；确认为第三方渠道超时。",
			ConfirmedCause: "微信支付渠道侧故障",
		},
		{
			ID: "hist_20260822_gwrelease", MetricID: "m_pay_success",
			Title: "08-22 网关发布后超时升高",
			Start: ts(2026, time.August, 22, 21, 10), End: ts(2026, time.August, 22, 22, 20),
			DurationMin: 70, Baseline: 98.8, MinValue: 90.3,
			Profile:        []float64{0.2, 0.4, 1.4, 6.6, 8.5, 7.0, 2.2, 0.5},
			Outcome:        "回滚网关版本后超时消失；确认为发布变更引入的超时配置问题。",
			ConfirmedCause: "支付网关发布引入超时",
		},
		{
			ID: "hist_20260905_pipeline", MetricID: "m_pay_success",
			Title: "09-05 埋点延迟造成假性下跌",
			Start: ts(2026, time.September, 5, 14, 0), End: ts(2026, time.September, 5, 15, 30),
			DurationMin: 90, Baseline: 98.5, MinValue: 92.6,
			Profile:        []float64{0.2, 0.9, 3.1, 5.4, 5.9, 3.5, 1.1, 0.2},
			Outcome:        "数据管道延迟导致实时口径偏低，回刷补数后指标恢复；确认为统计偏差。",
			ConfirmedCause: "埋点/数据上报延迟导致统计偏差",
		},
	}
}

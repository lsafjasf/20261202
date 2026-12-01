package seed

import "anomalyexplainer/internal/model"

// BackfillScenario is the deterministic "data reprocessing" demo scenario:
// the ODS order-event pipeline is re-run and the missing evening events are
// backfilled. It carries the corrected absolute values and the mock model's
// expected re-verification stance per cause category.
type BackfillScenario struct {
	ID                 string
	Key                string
	Title              string
	Summary            string
	RangeStart         string
	RangeEnd           string
	CompletenessBefore float64
	CompletenessAfter  float64
	RecoveredEvents    int
	// CorrectedPoints are absolute corrected metric values keyed by time.
	CorrectedPoints []model.PointChange
	// CorrectedSlices are absolute corrected dimension slices.
	CorrectedSlices []model.SliceCorrection
	// CategoryEffects drives the mock re-verification verdict per cause type.
	CategoryEffects map[string]CategoryEffect
}

// CategoryEffect is the mock model's re-verification result for one category.
type CategoryEffect struct {
	Verdict    string
	Confidence float64
	Note       string
}

// TrackingCorrection is the single built-in backfill scenario.
func TrackingCorrection() BackfillScenario {
	return BackfillScenario{
		ID:                 "bf-20261201-tracking",
		Key:                "tracking_correction",
		Title:              "埋点回刷：补回 12-01 晚高峰延迟订单事件",
		Summary:            "数据平台重跑 ods_order_event（19:00–22:00），补回约 18,200 笔延迟上报的成功事件，实时指标完整度 82% → 99.6%；晚高峰下跌幅度相应收窄，但微信支付/网关节点仍有真实异常残留。",
		RangeStart:         ts(2026, 12, 1, 19, 0),
		RangeEnd:           ts(2026, 12, 1, 22, 0),
		CompletenessBefore: 0.82,
		CompletenessAfter:  0.996,
		RecoveredEvents:    18200,
		CorrectedPoints: []model.PointChange{
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 19, 0), After: 98.1},
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 19, 30), After: 97.2},
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 20, 0), After: 95.6},
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 20, 30), After: 96.4},
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 21, 0), After: 97.6},
			{MetricID: "m_pay_success", T: ts(2026, 12, 1, 21, 30), After: 98.4},
		},
		CorrectedSlices: []model.SliceCorrection{
			{DimensionKey: "channel", SliceName: "iOS App", Value: 92.6, Delta: -6.1, Note: "回刷补回延迟事件后上修 1.8pp，仍显著低于基线"},
			{DimensionKey: "channel", SliceName: "Android App", Value: 93.4, Delta: -5.1, Note: "回刷补回延迟事件后上修 1.8pp"},
			{DimensionKey: "channel", SliceName: "微信小程序", Value: 95.0, Delta: -3.6, Note: "回刷补回延迟事件后上修 1.9pp"},
			{DimensionKey: "channel", SliceName: "Web 站点", Value: 98.8, Delta: 0.1, Note: "回刷后恢复至基线附近，原轻微偏差为上报延迟"},
			{DimensionKey: "pay_method", SliceName: "微信支付", Value: 93.6, Delta: -4.8, Note: "回刷后仍为最低支付方式，渠道故障的真实成分保留"},
			{DimensionKey: "pay_method", SliceName: "银联云闪付", Value: 96.1, Delta: -2.4, Note: "回刷后跌幅收窄"},
			{DimensionKey: "pay_method", SliceName: "支付宝", Value: 98.2, Delta: -0.6, Note: "回刷后接近基线"},
			{DimensionKey: "region", SliceName: "华东", Value: 92.8, Delta: -5.8, Note: "回刷后仍为受影响最大区域，与微信故障通告一致"},
			{DimensionKey: "region", SliceName: "华北", Value: 94.9, Delta: -3.6, Note: "回刷后跌幅收窄"},
			{DimensionKey: "gateway_node", SliceName: "pay-gw-node-07 (v2.8.3)", Value: 92.9, Delta: -5.9, Note: "回刷后仍低于基线 5.9pp，发布节点超时证据不变"},
			{DimensionKey: "gateway_node", SliceName: "pay-gw-node-03 (v2.8.3)", Value: 97.4, Delta: -1.3, Note: "回刷后接近基线，超时主要集中在 node-07"},
		},
		CategoryEffects: map[string]CategoryEffect{
			"data_quality": {
				Verdict: model.VerifyStrengthened, Confidence: 0.78,
				Note: "回刷补回约 1.82 万笔延迟事件后，20:00 成功率由 91.1% 上修至 95.6%，约 3.4pp 的跌幅可由上报延迟解释；数据偏差假设增强。",
			},
			"deploy": {
				Verdict: model.VerifySupported, Confidence: 0.80,
				Note: "回刷仅修正统计口径：node-07 修正后仍低于基线 5.9pp，v2.8.3 超时日志与发布时间线不受回刷影响，发布变更原因仍成立。",
			},
			"incident": {
				Verdict: model.VerifySupported, Confidence: 0.74,
				Note: "回刷后微信支付维度仍为最低（93.6%，低于基线 4.8pp），WXPAY_TIMEOUT 错误来自渠道网关日志、独立于埋点，渠道故障判断仍成立。",
			},
			"capacity": {
				Verdict: model.VerifySupported, Confidence: 0.60,
				Note: "回刷未改变流量曲线：QPS 峰值 12,800、网关 CPU 92% 与扩容记录仍支持容量瓶颈；但修正后整体跌幅收窄，容量因素贡献下调。",
			},
			"batch": {
				Verdict: model.VerifyWeakened, Confidence: 0.4,
				Note: "回刷范围不包含午间窗口，该原因未受本次回刷影响。",
			},
		},
	}
}

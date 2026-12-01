package seed

import (
	"time"

	"anomalyexplainer/internal/model"
)

func buildEveningAnomaly(m *model.Metric) model.Anomaly {
	pointTime := ts(2026, time.December, 1, 20, 0)
	trough := PointAt(m, pointTime)
	actual := 91.2
	if trough != nil {
		actual = trough.V
	}
	return model.Anomaly{
		ID: "an_20261201_evening", MetricID: m.ID,
		Title:               "晚高峰支付成功率异常下跌",
		Start:               ts(2026, time.December, 1, 19, 0),
		End:                 ts(2026, time.December, 1, 21, 30),
		PointTime:           pointTime,
		Severity:            "high",
		Status:              model.AnomalyAnalyzing,
		ExpectedValue:       m.Baseline,
		DetectedActualValue: actual,
		ActualValue:         actual,
		DataVersion:         1,
		Dimensions:          eveningDimensions(),
		Notes:               []model.Note{},
		Reopens:             []model.ReopenRecord{},
		CreatedAt:           ts(2026, time.December, 1, 20, 6),
		UpdatedAt:           ts(2026, time.December, 1, 20, 6),
	}
}

func buildNoonAnomaly(m *model.Metric) model.Anomaly {
	pointTime := ts(2026, time.December, 1, 11, 30)
	trough := PointAt(m, pointTime)
	actual := 96.1
	if trough != nil {
		actual = trough.V
	}
	return model.Anomaly{
		ID: "an_20261201_noon", MetricID: m.ID,
		Title:               "午间云闪付通道抖动导致成功率小幅下跌",
		Start:               ts(2026, time.December, 1, 11, 0),
		End:                 ts(2026, time.December, 1, 12, 0),
		PointTime:           pointTime,
		Severity:            "medium",
		Status:              model.AnomalyAnalyzing,
		ExpectedValue:       m.Baseline,
		DetectedActualValue: actual,
		ActualValue:         actual,
		DataVersion:         1,
		Dimensions:          noonDimensions(),
		Notes:               []model.Note{},
		Reopens:             []model.ReopenRecord{},
		CreatedAt:           ts(2026, time.December, 1, 11, 35),
		UpdatedAt:           ts(2026, time.December, 1, 11, 35),
	}
}

func eveningDimensions() []model.Dimension {
	return []model.Dimension{
		{
			Key: "channel", Label: "客户端渠道",
			Slices: []model.DimensionSlice{
				{Name: "iOS App", Value: 90.8, Baseline: 98.7, Delta: -7.9, Contribution: 0.34, Anomalous: true, Note: "超时错误集中在下单/支付确认接口"},
				{Name: "Android App", Value: 91.6, Baseline: 98.5, Delta: -6.9, Contribution: 0.28, Anomalous: true},
				{Name: "微信小程序", Value: 93.1, Baseline: 98.6, Delta: -5.5, Contribution: 0.21, Anomalous: true},
				{Name: "Web 站点", Value: 97.9, Baseline: 98.7, Delta: -0.8, Contribution: 0.07, Anomalous: false},
				{Name: "其他渠道", Value: 98.2, Baseline: 98.6, Delta: -0.4, Contribution: 0.10, Anomalous: false},
			},
		},
		{
			Key: "pay_method", Label: "支付方式",
			Slices: []model.DimensionSlice{
				{Name: "微信支付", Value: 88.9, Baseline: 98.4, Delta: -9.5, Contribution: 0.55, Anomalous: true, Note: "WXPAY_TIMEOUT 错误码占该通道错误 63%"},
				{Name: "银联云闪付", Value: 94.2, Baseline: 98.5, Delta: -4.3, Contribution: 0.25, Anomalous: true},
				{Name: "支付宝", Value: 97.6, Baseline: 98.8, Delta: -1.2, Contribution: 0.12, Anomalous: false},
				{Name: "余额支付", Value: 98.9, Baseline: 99.0, Delta: -0.1, Contribution: 0.08, Anomalous: false},
			},
		},
		{
			Key: "region", Label: "区域",
			Slices: []model.DimensionSlice{
				{Name: "华东", Value: 90.2, Baseline: 98.6, Delta: -8.4, Contribution: 0.48, Anomalous: true, Note: "微信支付故障通告覆盖华东"},
				{Name: "华北", Value: 92.8, Baseline: 98.5, Delta: -5.7, Contribution: 0.27, Anomalous: true},
				{Name: "华南", Value: 95.4, Baseline: 98.7, Delta: -3.3, Contribution: 0.15, Anomalous: true},
				{Name: "西南", Value: 97.1, Baseline: 98.4, Delta: -1.3, Contribution: 0.07, Anomalous: false},
				{Name: "其他区域", Value: 98.0, Baseline: 98.6, Delta: -0.6, Contribution: 0.03, Anomalous: false},
			},
		},
		{
			Key: "gateway_node", Label: "支付网关节点",
			Slices: []model.DimensionSlice{
				{Name: "pay-gw-node-07 (v2.8.3)", Value: 89.7, Baseline: 98.8, Delta: -9.1, Contribution: 0.58, Anomalous: true, Note: "19:45 升级 v2.8.3，超时率 6.8%"},
				{Name: "pay-gw-node-03 (v2.8.3)", Value: 95.8, Baseline: 98.7, Delta: -2.9, Contribution: 0.22, Anomalous: true},
				{Name: "pay-gw-node-11 (v2.8.2)", Value: 96.9, Baseline: 98.7, Delta: -1.8, Contribution: 0.12, Anomalous: false},
				{Name: "其他节点 (v2.8.2)", Value: 98.3, Baseline: 98.7, Delta: -0.4, Contribution: 0.08, Anomalous: false},
			},
		},
	}
}

func noonDimensions() []model.Dimension {
	return []model.Dimension{
		{
			Key: "pay_method", Label: "支付方式",
			Slices: []model.DimensionSlice{
				{Name: "银联云闪付", Value: 94.2, Baseline: 98.5, Delta: -4.3, Contribution: 0.62, Anomalous: true, Note: "银联超时码集中出现"},
				{Name: "微信支付", Value: 98.1, Baseline: 98.4, Delta: -0.3, Contribution: 0.10, Anomalous: false},
				{Name: "支付宝", Value: 98.4, Baseline: 98.8, Delta: -0.4, Contribution: 0.12, Anomalous: false},
				{Name: "余额支付", Value: 99.0, Baseline: 99.0, Delta: 0.0, Contribution: 0.16, Anomalous: false},
			},
		},
		{
			Key: "region", Label: "区域",
			Slices: []model.DimensionSlice{
				{Name: "华东", Value: 95.6, Baseline: 98.6, Delta: -3.0, Contribution: 0.50, Anomalous: true},
				{Name: "华北", Value: 96.8, Baseline: 98.5, Delta: -1.7, Contribution: 0.28, Anomalous: true},
				{Name: "华南", Value: 98.2, Baseline: 98.7, Delta: -0.5, Contribution: 0.12, Anomalous: false},
				{Name: "其他区域", Value: 98.5, Baseline: 98.6, Delta: -0.1, Contribution: 0.10, Anomalous: false},
			},
		},
		{
			Key: "gateway_node", Label: "支付网关节点",
			Slices: []model.DimensionSlice{
				{Name: "pay-gw-node-03", Value: 96.4, Baseline: 98.7, Delta: -2.3, Contribution: 0.55, Anomalous: true, Note: "对账批处理期间连接池使用率 88%"},
				{Name: "pay-gw-node-07", Value: 97.8, Baseline: 98.8, Delta: -1.0, Contribution: 0.20, Anomalous: false},
				{Name: "其他节点", Value: 98.6, Baseline: 98.7, Delta: -0.1, Contribution: 0.25, Anomalous: false},
			},
		},
	}
}

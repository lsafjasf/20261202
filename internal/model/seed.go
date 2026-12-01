package model

import "time"

// SeedState 构造首次启动时的演示数据：包含缺失指标、偏离历史与冲突样例，
// 其中 revenue 被人工锁定，用于演示重算不能覆盖锁定假设。
func SeedState() *State {
	now := time.Now()
	hyps := []Hypothesis{
		hyp("gdp_growth", 5.1, ""),
		hyp("cpi", 2.4, "通胀温和，与居民消费价格指数涨幅假设一致。"),
		hyp("unit_price", 102, ""),
		hyp("volume", 145, ""),
		hyp("revenue", 18.6, "管理层目标已人工锁定。"),
		hyp("ad_spend", 2.9, ""),
		hyp("market_size", 104.05, ""),
		hyp("market_share", 17.9, ""),
		hyp("gross_margin", 36, ""),
		hyp("retention", 83, ""),
	}
	for i := range hyps {
		hyps[i].Locked = hyps[i].Key == "revenue"
		v := hyps[i].Value
		hyps[i].CheckedValue = v
	}
	return &State{
		Hypotheses: hyps,
		CurrentNote: "本年度假设覆盖宏观环境、定价、销量与市场份额，" +
			"并参考美元兑人民币汇率评估进口成本。",
		UpdatedAt: now,
		Reports:   []ReportMeta{},
	}
}

func hyp(key string, value float64, note string) Hypothesis {
	metric := MetricMap()[key]
	return Hypothesis{
		Key:      key,
		Label:    metric.Label,
		Unit:     metric.Unit,
		Value:    &value,
		Note:     note,
		Upstream: append([]string{}, metric.Upstream...),
	}
}

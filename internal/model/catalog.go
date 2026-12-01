package model

// Metric 是本地 mock 模型掌握的一个指标定义。
type Metric struct {
	Key      string
	Label    string
	Unit     string
	History  []float64
	Upstream []string
	// Compute 根据上游假设值推导该指标；ok=false 表示上游数据不足。
	Compute func(values map[string]float64) (value float64, ok bool)
}

// Catalog 返回 mock 模型的全部指标目录。
func Catalog() []Metric {
	return []Metric{
		{Key: "gdp_growth", Label: "实际GDP增速", Unit: "%", History: []float64{5.2, 5.0, 5.3, 4.8}},
		{Key: "cpi", Label: "居民消费价格指数涨幅", Unit: "%", History: []float64{2.0, 2.1, 2.3, 2.5}},
		{Key: "fx_usdcny", Label: "美元兑人民币汇率", Unit: "元", History: []float64{6.9, 6.7, 7.1, 7.2}},
		{Key: "unit_price", Label: "产品平均单价", Unit: "元", History: []float64{98, 100, 103, 105}},
		{Key: "volume", Label: "销量", Unit: "万件", History: []float64{120, 132, 140, 148}},
		{
			Key: "revenue", Label: "营业收入", Unit: "亿元",
			History:  []float64{11.8, 13.2, 14.4, 15.5},
			Upstream: []string{"unit_price", "volume"},
			Compute: func(v map[string]float64) (float64, bool) {
				p, ok1 := v["unit_price"]
				q, ok2 := v["volume"]
				if !ok1 || !ok2 {
					return 0, false
				}
				return round2(p * q / 10000), true
			},
		},
		{Key: "ad_spend", Label: "广告投放", Unit: "千万元", History: []float64{2.1, 2.4, 2.6, 2.8}},
		{
			Key: "market_size", Label: "目标市场规模", Unit: "亿元",
			History:  []float64{80, 86, 92, 99},
			Upstream: []string{"gdp_growth"},
			Compute: func(v map[string]float64) (float64, bool) {
				g, ok := v["gdp_growth"]
				if !ok {
					return 0, false
				}
				return round2(99 * (1 + g/100)), true
			},
		},
		{
			Key: "market_share", Label: "目标市占率", Unit: "%",
			History:  []float64{14.8, 15.3, 15.7, 15.7},
			Upstream: []string{"revenue", "market_size"},
			Compute: func(v map[string]float64) (float64, bool) {
				r, ok1 := v["revenue"]
				s, ok2 := v["market_size"]
				if !ok1 || !ok2 || s == 0 {
					return 0, false
				}
				return round2(r / s * 100), true
			},
		},
		{
			Key: "gross_margin", Label: "毛利率", Unit: "%",
			History:  []float64{32, 33, 33.5, 34},
			Upstream: []string{"unit_price"},
		},
		{Key: "retention", Label: "客户留存率", Unit: "%", History: []float64{78, 80, 81, 82}},
	}
}

// MetricMap 以 key 索引指标目录。
func MetricMap() map[string]Metric {
	m := map[string]Metric{}
	for _, metric := range Catalog() {
		m[metric.Key] = metric
	}
	return m
}

func round2(x float64) float64 {
	return float64(int64(x*100+0.5)) / 100
}

// Round2 对外暴露的两位小数工具。
func Round2(x float64) float64 { return round2(x) }

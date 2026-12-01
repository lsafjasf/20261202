package main

import "fmt"

// mockAnalyze 本地 mock 模型：根据指标与涨跌幅生成原因候选分析文案。
// 当涨跌幅异常（绝对值超过 80%）时模拟模型失败，用于验证失败保留逻辑。
func mockAnalyze(spec MetricSpec, thisV, lastV, changePct float64) (string, error) {
	if changePct > 80 || changePct < -80 {
		return "", fmt.Errorf("mock 模型拒绝为指标 %s 生成分析：波动 %.1f%% 超出可信范围", spec.Name, changePct)
	}
	dir := "持平"
	if changePct > flatThresholdPct {
		dir = "上升"
	} else if changePct < -flatThresholdPct {
		dir = "下降"
	}
	good := (spec.HigherIsBetter && dir == "上升") || (!spec.HigherIsBetter && dir == "下降")
	impact := "影响中性"
	if good {
		impact = "对经营有利"
	} else if dir != "持平" {
		impact = "需关注风险"
	}
	reasons := reasonCandidates(spec.ID, dir)
	return fmt.Sprintf("【mock 模型】%s本周%s %.1f%%，%s。原因候选：%s。",
		spec.Name, dir, abs1(changePct), impact, reasons), nil
}

func abs1(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// reasonCandidates 按指标与方向给出原因候选。
func reasonCandidates(metricID, dir string) string {
	up := map[string]string{
		"revenue":     "① 大促活动带动成交；② 高客单订单占比提升；③ 新渠道投放见效",
		"orders":      "① 流量投放增加；② 转化率改善；③ 复购活动上线",
		"aov":         "① 高价商品销量占比提升；② 满减门槛引导凑单；③ 套餐组合销售",
		"conversion":  "① 落地页优化；② 精准人群投放；③ 促销活动刺激",
		"refund_rate": "① 商品质量问题；② 物流时效差；③ 描述与实物不符",
		"dau":         "① 拉新活动见效；② 内容运营提升留存；③ 推送召回",
	}
	down := map[string]string{
		"revenue":     "① 大促结束回落；② 竞品分流；③ 主力商品缺货",
		"orders":      "① 流量下滑；② 转化率走低；③ 活动力度减弱",
		"aov":         "① 低价引流款占比提升；② 折扣加深；③ 高价商品滞销",
		"conversion":  "① 流量质量下降；② 价格竞争力不足；③ 页面体验问题",
		"refund_rate": "① 品控改善；② 物流升级；③ 售前咨询完善",
		"dau":         "① 拉新减少；② 季节性回落；③ 竞品活动分流",
	}
	if dir == "上升" {
		if r, ok := up[metricID]; ok {
			return r
		}
	} else if dir == "下降" {
		if r, ok := down[metricID]; ok {
			return r
		}
	}
	return "① 业务自然波动；② 暂无显著驱动因素"
}

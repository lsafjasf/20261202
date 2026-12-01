package model

import (
	"math"
	"strconv"
)

// DeviationThreshold 是偏离历史均值的相对阈值（超过即预警）。
const DeviationThreshold = 0.25

// ConflictRule 描述一条本地 mock 模型内置的冲突检查规则。
type ConflictRule struct {
	ID         string
	Keys       []string
	Message    string
	Suggestion string
	// Violated 接收全部假设值（仅含非空），返回是否冲突及实际/期望值描述。
	Violated func(values map[string]float64) (bool, string)
}

// ConflictRules 返回 mock 模型内置的冲突规则集。
func ConflictRules() []ConflictRule {
	return []ConflictRule{
		{
			ID:         "identity_revenue",
			Keys:       []string{"revenue", "unit_price", "volume"},
			Message:    "营业收入与「单价 × 销量」勾稽不一致，差异超过 10%。",
			Suggestion: "按 单价 × 销量 / 10000 重算营业收入，或修正单价、销量中的异常值。",
			Violated: func(v map[string]float64) (bool, string) {
				r, ok1 := v["revenue"]
				p, ok2 := v["unit_price"]
				q, ok3 := v["volume"]
				if !ok1 || !ok2 || !ok3 || r == 0 {
					return false, ""
				}
				expected := Round2(p * q / 10000)
				if math.Abs(r-expected)/r > 0.10 {
					return true, "实际 " + fnum(r) + "，勾稽期望 " + fnum(expected)
				}
				return false, ""
			},
		},
		{
			ID:         "direction_price_margin",
			Keys:       []string{"unit_price", "gross_margin"},
			Message:    "单价下调但毛利率反而上升，方向相互冲突。",
			Suggestion: "若单价同比下行，毛利率通常承压；请调整毛利率假设或说明成本端改善依据。",
			Violated: func(v map[string]float64) (bool, string) {
				p, ok1 := v["unit_price"]
				m, ok2 := v["gross_margin"]
				if !ok1 || !ok2 {
					return false, ""
				}
				if p < 105 && m > 34 {
					return true, "单价 " + fnum(p) + " 低于上年 105，毛利率 " + fnum(m) + "% 高于上年 34%"
				}
				return false, ""
			},
		},
		{
			ID:         "share_consistency",
			Keys:       []string{"market_share", "revenue", "market_size"},
			Message:    "目标市占率与「营业收入 / 市场规模」推算值不一致，差异超过 10%。",
			Suggestion: "按 营业收入 / 市场规模 × 100 重算市占率，或复核市场规模假设。",
			Violated: func(v map[string]float64) (bool, string) {
				share, ok1 := v["market_share"]
				r, ok2 := v["revenue"]
				s, ok3 := v["market_size"]
				if !ok1 || !ok2 || !ok3 || s == 0 {
					return false, ""
				}
				expected := Round2(r / s * 100)
				if math.Abs(share-expected)/share > 0.10 {
					return true, "填报 " + fnum(share) + "%，推算 " + fnum(expected) + "%"
				}
				return false, ""
			},
		},
	}
}

func fnum(x float64) string {
	return strconv.FormatFloat(x, 'f', -1, 64)
}

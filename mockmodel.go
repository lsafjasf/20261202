package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// MockModel 是完全本地、确定性的“模型”：不发起任何网络请求，
// 根据科目类别、差异方向与幅度生成可能原因和待核实事项。
// 实现 Analyzer 接口，后续可替换为真实模型网关。
type MockModel struct{}

func NewMockModel() *MockModel { return &MockModel{} }

func (m *MockModel) Info() ModelInfo {
	return ModelInfo{Provider: "local-mock", Model: "budget-variance-mock-v1", Mode: "deterministic-rules"}
}

// Analyze 生成结构化分析。每条记录的输出只依赖输入，便于测试与复现。
func (m *MockModel) Analyze(in AnalysisInput) *ModelOutput {
	category := categorize(in.Account)
	direction := directionOf(in)
	wan := func(v float64) string { return fmt.Sprintf("%.1f 万", math.Abs(v)/10000) }
	pct := fmt.Sprintf("%.1f%%", math.Abs(in.VarianceRate)*100)

	causes := buildCauses(category, direction, in, wan, pct)
	checks := buildChecks(category, direction, in, wan, pct)

	confidence := 0.62
	if math.Abs(in.VarianceRate) >= 0.25 || in.Impact >= 300000 {
		confidence = 0.78
	}
	if in.Impact < 100000 {
		confidence -= 0.08
	}

	return &ModelOutput{
		Provider:    "local-mock",
		Model:       "budget-variance-mock-v1",
		GeneratedAt: time.Now(),
		Causes:      causes,
		Checks:      checks,
		Confidence:  math.Round(confidence*100) / 100,
	}
}

// categorize 按科目编码与名称归类，用于选择原因模板。
func categorize(a Account) string {
	hay := a.Code + a.Name
	switch {
	case strings.Contains(hay, "差旅"):
		return "travel"
	case strings.Contains(hay, "广告") || strings.Contains(hay, "宣传"):
		return "advertising"
	case strings.Contains(hay, "招待"):
		return "entertainment"
	case strings.Contains(hay, "咨询") || strings.Contains(hay, "服务") && a.Kind == KindExpense:
		return "consulting"
	case strings.Contains(hay, "材料"):
		return "material"
	case strings.Contains(hay, "人工") || strings.Contains(hay, "薪酬"):
		return "payroll"
	case strings.Contains(hay, "办公"):
		return "office"
	case strings.Contains(hay, "利息") || strings.Contains(hay, "财务"):
		return "finance"
	case strings.Contains(hay, "收入") || strings.Contains(hay, "销售"):
		return "revenue"
	default:
		return "generic"
	}
}

// directionOf 返回 over（实际高于预算）/ under（实际低于预算）。
func directionOf(in AnalysisInput) string {
	if in.Variance >= 0 {
		return "over"
	}
	return "under"
}

func buildCauses(cat, dir string, in AnalysisInput, wan func(float64) string, pct string) []string {
	head := fmt.Sprintf("【mock 模型】%s %s预算 %s，实际 %s，差异 %s（%s），影响金额约 %s。",
		in.Account.Name,
		directionPhrase(dir),
		money(in.Budget), money(in.Actual), signedMoney(in.Variance), pct, wan(in.Impact))

	templates := causeTemplates[cat]
	var picks []string
	if dir == "over" {
		picks = templates.over
	} else {
		picks = templates.under
	}
	if len(picks) == 0 {
		generic := causeTemplates["generic"]
		if dir == "over" {
			picks = generic.over
		} else {
			picks = generic.under
		}
	}
	causes := []string{head}
	for i, t := range picks {
		causes = append(causes, fmt.Sprintf("%d. %s", i+1, t))
	}
	return causes
}

func buildChecks(cat, dir string, in AnalysisInput, wan func(float64) string, pct string) []string {
	base := []string{
		fmt.Sprintf("核对「%s」1-11 月明细账与预算口径，确认差异 %s 是否含跨期计提 / 暂估。", in.Account.Name, wan(in.Variance)),
		"确认预算版本与实际快照的统计口径（是否含税、是否含内部往来）一致。",
		"向科目责任人取得差异说明与支撑单据（合同、发票、报销单、出库单）。",
	}
	specific := checkTemplates[cat]
	if len(specific) == 0 {
		specific = checkTemplates["generic"]
	}
	out := append([]string{}, base...)
	for _, c := range specific {
		out = append(out, c)
	}
	return out
}

func directionPhrase(dir string) string {
	if dir == "over" {
		return "高于"
	}
	return "低于"
}

func money(v float64) string {
	return fmt.Sprintf("¥%s", formatInt(math.Round(v)))
}

func signedMoney(v float64) string {
	if v >= 0 {
		return "+" + money(v)
	}
	return money(v)
}

func formatInt(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	n := len(s)
	for i, r := range s {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

type causeSet struct {
	over  []string
	under []string
}

var causeTemplates = map[string]causeSet{
	"travel": {
		over: []string{
			"出差频次或天数超计划，重点项目 / 客户现场支持增加",
			"机票、酒店价格上涨或预订偏晚导致单价上升",
			"存在集中报销的跨期差旅，11 月集中入账",
		},
		under: []string{
			"部分出差计划取消或推迟至 12 月",
			"差旅审批与标准收紧，住宿 / 交通均价下降",
			"差旅报销单尚未提交，实际入账不完整",
		},
	},
	"advertising": {
		over: []string{
			"双 11 / 年末投放加码，媒体采买与信息流费用超预算",
			"追加了预算外的品牌 campaign 或达人合作",
			"广告应计费用在回刷后补录入账",
		},
		under: []string{
			"投放节奏后移，部分排期未执行或未结算",
			"渠道返点 / 框架优惠冲减了费用",
			"广告合同付款账期延后，费用尚未计提",
		},
	},
	"entertainment": {
		over: []string{
			"年末客户维护与商务接待次数增加",
			"单次接待标准偏高或含大型商务活动",
			"招待费报销集中在 11 月入账",
		},
		under: []string{
			"接待计划压缩，部分客户拜访延期",
			"招待审批趋严，大额接待减少",
		},
	},
	"consulting": {
		over: []string{
			"新增咨询 / 审计 / 数字化项目，人天投入超预期",
			"咨询合同按里程碑集中确认费用",
			"超预算采购了额外专业服务",
		},
		under: []string{
			"项目里程碑延期，费用确认滞后",
			"部分咨询成果未验收，暂未结算",
		},
	},
	"material": {
		over: []string{
			"原材料价格上涨或采购批量增加",
			"生产投料超耗 / 废品率上升",
			"期末暂估入库金额较大，回刷后仍有补记",
		},
		under: []string{
			"采购量下降或供应商降价",
			"部分材料入库 / 发票跨期未到",
			"采购退货或冲回减少了本期成本",
		},
	},
	"payroll": {
		over: []string{
			"年中调薪或年终奖预提增加",
			"加班 / 外包人力投入增加",
			"社保公积金基数调整",
		},
		under: []string{
			"招聘到岗不及预期，空编未补",
			"奖金 / 绩效发放节奏后移",
		},
	},
	"office": {
		over:  []string{"办公采购集中、租金或物业费用上调", "新工位 / 设备采购一次性入账"},
		under: []string{"办公支出管控收紧", "部分采购付款跨期"},
	},
	"finance": {
		over:  []string{"贷款规模或利率上升导致利息增加", "汇兑损失扩大"},
		under: []string{"提前还款或融资结构优化减少利息", "汇兑收益冲减财务费用"},
	},
	"revenue": {
		over: []string{
			"核心产品销量或客单价超预期",
			"大促带动成交，渠道铺货增加",
			"部分收入确认节奏提前",
		},
		under: []string{
			"市场需求走弱或竞品分流，订单不及预算",
			"主力产品缺货 / 交付延期影响确认",
			"收入确认截止性问题，部分订单跨期至 12 月",
			"渠道退货或冲减超过预期",
		},
	},
	"generic": {
		over:  []string{"业务量或单价高于预算假设", "存在预算外的一次性支出", "跨期费用集中入账"},
		under: []string{"业务进度慢于预算节奏", "支出 / 确认存在跨期", "预算假设偏乐观"},
	},
}

var checkTemplates = map[string][]string{
	"travel": {
		"抽查超标准差旅报销单与审批记录，核对出差事由与项目归属。",
		"核对 11 月机票酒店订单与报销金额，检查是否有未报销借款。",
	},
	"advertising": {
		"拉取广告平台消耗报表与合同 / 发票对账，区分已消耗未结算部分。",
		"确认追加投放是否有预算调整审批，核对 campaign 效果数据。",
	},
	"entertainment": {
		"逐笔核对大额招待的审批、参与人员与业务事由。",
		"检查是否存在将招待费混入差旅 / 会议费的科目列报问题。",
	},
	"consulting": {
		"核对咨询合同、验收单与里程碑付款计划，确认费用归属期间。",
		"向采购 / 项目负责人确认追加服务的必要性与预算来源。",
	},
	"material": {
		"核对采购入库单、发票与暂估明细，验证价格与用量差异。",
		"检查期末盘点与成本结转，确认是否存在超耗或废品。",
	},
	"payroll": {
		"核对 HR 花名册、调薪记录与社保基数，复核薪酬计提。",
		"确认年终奖预提口径与发放计划。",
	},
	"office": {
		"核对办公采购合同与入库 / 验收记录，区分资本性与费用化支出。",
	},
	"finance": {
		"核对借款台账、利率与利息计提表，复核汇兑损益计算。",
	},
	"revenue": {
		"核对 11 月订单、发货与收入确认凭证，执行截止性测试。",
		"按区域 / 产品线拆分销量与单价，定位缺口来源。",
		"检查期后退货与冲减情况。",
	},
	"generic": {
		"取得科目责任人的书面说明并归档。",
		"评估差异是否需要在下次预算版本中调整。",
	},
}

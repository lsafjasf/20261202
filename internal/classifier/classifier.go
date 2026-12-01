package classifier

import (
	"strconv"
	"strings"

	"expenseclassifier/internal/domain"
)

// Classifier is a fully local, deterministic mock model. No network or
// external process is involved; rule changes flow in through the RuleSet.
type Classifier struct {
	rules domain.RuleSet
}

func New(rules domain.RuleSet) *Classifier {
	return &Classifier{rules: rules}
}

// Rules returns the rule set backing this classifier.
func (c *Classifier) Rules() domain.RuleSet {
	return c.rules
}

// Classify produces a suggestion with a category, project, basis, reason
// and confidence score. Priority: merchant > keyword > budget > mock fallback.
func (c *Classifier) Classify(merchant, desc string, amount float64) domain.Suggestion {
	hay := strings.ToLower(merchant + " " + desc)

	for _, rule := range c.rules.MerchantRules {
		token := strings.ToLower(rule.Contains)
		if token != "" && strings.Contains(hay, token) {
			return domain.Suggestion{
				Category: rule.Category,
				Project:  rule.Project,
				Basis:    "商户规则：" + rule.Name,
				Reason:   "商户名命中「" + rule.Name + "」，按商户规则映射",
				Source:   domain.SourceMerchant,
				Score:    rule.Score,
				RuleVer:  c.rules.Version,
			}
		}
	}

	for _, rule := range c.rules.KeywordRules {
		token := strings.ToLower(rule.Keyword)
		if token != "" && strings.Contains(hay, token) {
			return domain.Suggestion{
				Category: rule.Category,
				Project:  rule.Project,
				Basis:    "关键词规则：" + rule.Keyword,
				Reason:   "描述命中关键词「" + rule.Keyword + "」",
				Source:   domain.SourceKeyword,
				Score:    rule.Score,
				RuleVer:  c.rules.Version,
			}
		}
	}

	for _, rule := range c.rules.BudgetRules {
		if amount >= rule.MinAmount {
			return domain.Suggestion{
				Category: rule.Category,
				Project:  rule.Project,
				Basis:    "预算阈值规则：≥" + trimFloat(rule.MinAmount),
				Reason:   "金额达到预算阈值，按预算规则归类",
				Source:   domain.SourceBudget,
				Score:    rule.Score,
				RuleVer:  c.rules.Version,
			}
		}
	}

	return c.fallback(merchant, desc, amount)
}

// fallback is the generic local mock used when no configured rule matches.
func (c *Classifier) fallback(merchant, desc string, amount float64) domain.Suggestion {
	category, project, score := "待核实", "未分配项目", 0.35
	switch {
	case amount >= 2000:
		category, project, score = "其他大额", "待审批专项", 0.55
	case amount >= 200:
		category, project, score = "一般支出", "部门预算", 0.45
	default:
		category, project, score = "零星支出", "日常运营", 0.4
	}
	return domain.Suggestion{
		Category: category,
		Project:  project,
		Basis:    "本地 mock 兜底模型",
		Reason:   "无规则命中，按金额与文本特征给出低置信度建议",
		Source:   domain.SourceMock,
		Score:    score,
		RuleVer:  c.rules.Version,
	}
}

func trimFloat(v float64) string {
	if v == float64(int64(v)) {
		return strings.TrimRight(strings.TrimRight(
			strconv.FormatFloat(v, 'f', 2, 64), "0"), ".")
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

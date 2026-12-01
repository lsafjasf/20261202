package checker

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"handbook/internal/domain"
)

const MockModelName = "local-mock-v1"

type Evaluator interface {
	Evaluate(context.Context, domain.Policy, domain.Input) ([]domain.Assessment, error)
}

type Mock struct{}

func NewMock() *Mock {
	return &Mock{}
}

func (m *Mock) Evaluate(ctx context.Context, p domain.Policy, input domain.Input) ([]domain.Assessment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	type scored struct {
		assessment domain.Assessment
		score      int
	}

	results := make([]scored, 0, len(p.Clauses))
	for _, clause := range p.Clauses {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		typeMatch := matches(clause.EmploymentTypes, input.EmploymentType)
		locationMatch := matches(clause.WorkLocations, input.WorkLocation)
		keywordHits := matchingKeywords(clause.TriggerKeywords, input.Situation)

		if !typeMatch && len(keywordHits) == 0 {
			continue
		}
		if !locationMatch && len(keywordHits) == 0 {
			continue
		}

		score := 0
		if typeMatch {
			score += 2
		}
		if locationMatch {
			score += 2
		}
		score += len(keywordHits) * 3

		applicability := domain.ApplicabilityConditional
		switch {
		case typeMatch && locationMatch && len(keywordHits) > 0:
			applicability = domain.ApplicabilityLikely
		case typeMatch && locationMatch:
			applicability = domain.ApplicabilityPossible
		}

		results = append(results, scored{
			score: score,
			assessment: domain.Assessment{
				ClauseID:       clause.ID,
				ClauseTitle:    clause.Title,
				Chapter:        clause.Chapter,
				Article:        clause.Article,
				Page:           clause.Page,
				Location:       fmt.Sprintf("%s %s · 第 %d 页", clause.Chapter, clause.Article, clause.Page),
				Summary:        clause.Summary,
				Applicability:  applicability,
				Rationale:      rationale(p, input, clause, typeMatch, locationMatch, keywordHits),
				Exceptions:     append([]string{}, clause.Exceptions...),
				FactsToConfirm: copyFacts(clause.FactsToConfirm),
			},
		})
	}

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].score > results[j].score
	})

	assessments := make([]domain.Assessment, 0, len(results))
	for _, result := range results {
		assessments = append(assessments, result.assessment)
	}
	return assessments, nil
}

func matches(allowed []string, value string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, item := range allowed {
		if item == value || item == "all" {
			return true
		}
	}
	return false
}

func matchingKeywords(keywords []string, situation string) []string {
	text := strings.ToLower(situation)
	var hits []string
	for _, keyword := range keywords {
		if strings.Contains(text, strings.ToLower(keyword)) {
			hits = append(hits, keyword)
		}
	}
	return hits
}

func rationale(p domain.Policy, input domain.Input, clause domain.Clause, typeMatch, locationMatch bool, keywordHits []string) string {
	parts := make([]string, 0, 3)
	typeLabel := optionLabel(p.EmploymentTypes, input.EmploymentType)
	locationLabel := optionLabel(p.WorkLocations, input.WorkLocation)

	if typeMatch {
		parts = append(parts, fmt.Sprintf("雇佣类型“%s”在条款适用范围内", typeLabel))
	} else {
		parts = append(parts, fmt.Sprintf("雇佣类型“%s”不在条款明示范围内，需结合具体情形判断", typeLabel))
	}
	if locationMatch {
		parts = append(parts, fmt.Sprintf("工作地点“%s”在条款覆盖范围内", locationLabel))
	} else {
		parts = append(parts, fmt.Sprintf("工作地点“%s”不在条款明示范围内，可能存在地域例外", locationLabel))
	}
	if len(keywordHits) > 0 {
		parts = append(parts, fmt.Sprintf("情形命中关键词：%s", strings.Join(keywordHits, "、")))
	} else {
		parts = append(parts, "情形描述未命中明确关键词，仍需管理者核对事实")
	}
	return strings.Join(parts, "；") + "。"
}

func optionLabel(options []domain.Option, value string) string {
	for _, option := range options {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

func copyFacts(facts []domain.FactGuide) []domain.FactToConfirm {
	result := make([]domain.FactToConfirm, 0, len(facts))
	for _, fact := range facts {
		result = append(result, domain.FactToConfirm{
			Question: fact.Question,
			Reason:   fact.Reason,
		})
	}
	return result
}

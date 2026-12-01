package mockmodel

import (
	"fmt"
	"sort"
	"strings"

	"briefgen/internal/model"
)

type Request struct {
	Keyword   string
	Audience  string
	Materials []model.Material
}

type Result struct {
	Titles    []string
	Questions []string
	Matched   []model.Material
}

func tokenize(text string) []string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return nil
	}
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == ',' || r == '，' || r == '、' || r == ';' || r == '；'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func scoreMaterial(keyword string, mat model.Material) int {
	score := 0
	haystack := strings.ToLower(mat.Title + " " + mat.Summary + " " + strings.Join(mat.Tags, " "))
	for _, token := range tokenize(keyword) {
		if strings.Contains(haystack, token) {
			score += 2
		}
	}
	if strings.Contains(haystack, strings.ToLower(keyword)) {
		score += 3
	}
	return score
}

// Score 暴露资料与关键词的相关度评分，供服务层展示。
func Score(mat model.Material, keyword string) int {
	return scoreMaterial(keyword, mat)
}

func Generate(req Request) Result {
	keyword := strings.TrimSpace(req.Keyword)
	audience := strings.TrimSpace(req.Audience)

	type scored struct {
		mat   model.Material
		score int
	}
	ranked := make([]scored, 0, len(req.Materials))
	for _, mat := range req.Materials {
		ranked = append(ranked, scored{mat: mat, score: scoreMaterial(keyword, mat)})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].mat.UpdatedAt.After(ranked[j].mat.UpdatedAt)
	})

	matched := make([]model.Material, 0)
	for _, item := range ranked {
		if item.score > 0 {
			matched = append(matched, item.mat)
		}
	}
	// 核心流程优先：没有命中也保留最新的可用资料，保证建议可操作。
	if len(matched) == 0 && len(ranked) > 0 {
		limit := 2
		if len(ranked) < limit {
			limit = len(ranked)
		}
		for _, item := range ranked[:limit] {
			matched = append(matched, item.mat)
		}
	}
	if len(matched) > 4 {
		matched = matched[:4]
	}

	titles := []string{
		fmt.Sprintf("%s：面向%s的趋势与机会速览", keyword, audience),
		fmt.Sprintf("写给%s的%s实战指南", audience, keyword),
		fmt.Sprintf("从数据看%s：%s最关心的三个问题", keyword, audience),
	}
	questions := []string{
		fmt.Sprintf("%s当前最值得%s关注的变化是什么？", keyword, audience),
		fmt.Sprintf("%s在落地%s时会遇到哪些典型障碍？", audience, keyword),
		fmt.Sprintf("有哪些内部资料可以支撑%s相关判断？", keyword),
	}

	return Result{Titles: titles, Questions: questions, Matched: matched}
}

func SourceRef(mat model.Material) model.SourceRef {
	return model.SourceRef{
		MaterialID: mat.ID,
		Title:      mat.Title,
		Version:    mat.CurrentVersion,
		Tags:       append([]string(nil), mat.Tags...),
	}
}

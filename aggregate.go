package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const disagreementSpread = 2

// activeFeedbacks 过滤掉已被主管覆盖的历史意见，但原文仍保留在 Feedbacks 中。
func activeFeedbacks(iv *Interview) []Feedback {
	var out []Feedback
	for _, f := range iv.Feedbacks {
		if f.SupersededBy == "" {
			out = append(out, f)
		}
	}
	return out
}

// BuildAggregate 是本地 mock 模型：确定性规则汇总，不做平均掩盖分歧。
func BuildAggregate(iv *Interview) *Aggregate {
	fbs := activeFeedbacks(iv)
	byDim := map[string][]Source{}
	rubrics := map[string]map[string]bool{}
	for _, f := range fbs {
		dims := make([]string, 0, len(f.Scores))
		for d := range f.Scores {
			dims = append(dims, d)
		}
		sort.Strings(dims)
		for _, d := range dims {
			byDim[d] = append(byDim[d], Source{
				FeedbackID:    f.ID,
				Interviewer:   f.Interviewer,
				RubricVersion: f.RubricVersion,
				Score:         f.Scores[d],
				Excerpt:       excerpt(f.Comment),
			})
			if rubrics[d] == nil {
				rubrics[d] = map[string]bool{}
			}
			rubrics[d][f.RubricVersion] = true
		}
	}

	agg := &Aggregate{
		Strengths: []DimensionAgg{}, Disagreements: []DimensionAgg{},
		Gaps: []DimensionAgg{}, Unmergeable: []DimensionAgg{},
		GeneratedAt: time.Now(),
	}
	dims := make([]string, 0, len(byDim))
	for d := range byDim {
		dims = append(dims, d)
	}
	sort.Strings(dims)
	for _, d := range dims {
		entries := byDim[d]
		da := DimensionAgg{Dimension: d, Entries: entries, RubricMixed: len(rubrics[d]) > 1}
		lo, hi := entries[0].Score, entries[0].Score
		for _, e := range entries[1:] {
			if e.Score < lo {
				lo = e.Score
			}
			if e.Score > hi {
				hi = e.Score
			}
		}
		switch {
		case da.RubricMixed:
			da.Status = "unmergeable"
			da.Reason = "面试官使用的评分标准版本不一致，标记为不可直接合并，请主管核对后处理"
			agg.Unmergeable = append(agg.Unmergeable, da)
		case hi-lo >= disagreementSpread:
			da.Status = "disagreement"
			da.Reason = fmt.Sprintf("评分分差 %d 分（%d~%d），存在分歧，保留各方原文不取平均", hi-lo, lo, hi)
			agg.Disagreements = append(agg.Disagreements, da)
		case lo >= 4:
			da.Status = "strength"
			da.Reason = "所有面试官评分一致偏高，认定为共同优势"
			agg.Strengths = append(agg.Strengths, da)
		case hi <= 2:
			da.Status = "gap"
			da.Reason = "所有面试官评分一致偏低，认定为能力缺口"
			agg.Gaps = append(agg.Gaps, da)
		default:
			// 中性维度不进入三类清单，原始评分仍可在反馈列表查看。
		}
	}
	return agg
}

// DraftConclusion 由本地 mock 模型根据汇总结果生成结论草稿，供招聘人员编辑。
func DraftConclusion(iv *Interview, agg *Aggregate) string {
	var b strings.Builder
	fmt.Fprintf(&b, "候选人 %s（%s）共收到 %d 份有效评价。\n", iv.Candidate, iv.Position, len(activeFeedbacks(iv)))
	if len(agg.Strengths) > 0 {
		fmt.Fprintf(&b, "共同优势：%s。\n", dimNames(agg.Strengths))
	}
	if len(agg.Gaps) > 0 {
		fmt.Fprintf(&b, "能力缺口：%s。\n", dimNames(agg.Gaps))
	}
	if len(agg.Disagreements) > 0 {
		fmt.Fprintf(&b, "存在分歧（未取平均，请回看原文）：%s。\n", dimNames(agg.Disagreements))
	}
	if len(agg.Unmergeable) > 0 {
		fmt.Fprintf(&b, "评分标准版本不一致，不可直接合并：%s。\n", dimNames(agg.Unmergeable))
	}
	b.WriteString("请结合原始评价给出最终结论。")
	return b.String()
}

func dimNames(list []DimensionAgg) string {
	names := make([]string, len(list))
	for i, d := range list {
		names[i] = d.Dimension
	}
	return strings.Join(names, "、")
}

func excerpt(comment string) string {
	comment = strings.TrimSpace(comment)
	if idx := strings.IndexAny(comment, "。！？\n"); idx >= 0 {
		comment = comment[:idx]
	}
	r := []rune(comment)
	if len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return comment
}

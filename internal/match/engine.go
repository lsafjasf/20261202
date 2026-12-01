// Package match 实现本地 mock 的岗位匹配分析，不依赖外部模型服务。
package match

import (
	"fmt"
	"sort"

	"matchapp/internal/store"
)

const (
	ReasonInitial          = "initial"
	ReasonWeightChange     = "weight_change"
	ReasonJobVersionChange = "job_version_change"
)

type tagHit struct {
	tag     string
	caseIDs []string
}

// Analyze 对候选人与岗位执行一次 mock 匹配分析，生成不可变评分快照。
// weights 为招聘人员调整后的权重（键为技能名），manualMarks 为人工标记不匹配的技能集合。
func Analyze(cand store.Candidate, job store.Job, weights map[string]int,
	manualMarks map[string]bool, reason string, manualLocked bool, lockMsg, now, snapID string,
) store.MatchSnapshot {
	skillIndex := map[string]bool{}
	for _, sk := range cand.Skills {
		skillIndex[store.Normalize(sk)] = true
	}

	tagCases := map[string][]string{}
	for _, c := range cand.Cases {
		for _, tag := range c.Tags {
			tagCases[store.Normalize(tag)] = append(tagCases[store.Normalize(tag)], c.ID)
		}
	}

	requirements := effectiveWeights(job.Requirements, weights)
	assessments := make([]store.SkillAssessment, 0, len(requirements))
	var matched, gaps, questions []string
	weightSum := 0
	weighted := 0.0
	adjustedWeighted := 0.0
	mustHaveGap := false

	for _, req := range requirements {
		weightSum += req.Weight
		a := assessSkill(req, skillIndex, tagCases)
		assessments = append(assessments, a)

		weighted += float64(req.Weight) * a.Confidence
		effConfidence := a.Confidence
		if manualMarks != nil && manualMarks[req.Name] {
			effConfidence = 0
		}
		adjustedWeighted += float64(req.Weight) * effConfidence

		switch a.Status {
		case "matched", "weak":
			matched = append(matched, req.Name)
		case "gap":
			gaps = append(gaps, req.Name)
			questions = append(questions,
				fmt.Sprintf("简历未体现 %s 经验，请候选人补充实际项目与使用深度", req.Name))
			if req.MustHave {
				mustHaveGap = true
			}
		}
		if a.Status == "weak" {
			questions = append(questions,
				fmt.Sprintf("%s 仅找到间接案例依据，需面试确认掌握程度", req.Name))
		}
	}

	raw := 0.0
	adjusted := 0.0
	if weightSum > 0 {
		raw = weighted / float64(weightSum) * 100
		adjusted = adjustedWeighted / float64(weightSum) * 100
	}
	if mustHaveGap {
		raw = min(raw, 60)
		adjusted = min(adjusted, 60)
	}

	snap := store.MatchSnapshot{
		ID:                snapID,
		Reason:            reason,
		JobVersion:        job.Version,
		Weights:           weightMap(requirements),
		Assessments:       assessments,
		MatchedSkills:     matched,
		Gaps:              gaps,
		Questions:         dedup(questions),
		RawScore:          round1(raw),
		AdjustedScore:     round1(adjusted),
		Level:             level(raw),
		CreatedAt:         now,
		ManualLocked:      manualLocked,
		ManualLockMessage: lockMsg,
	}
	return snap
}

func effectiveWeights(reqs []store.SkillRequirement, overrides map[string]int) []store.SkillRequirement {
	out := make([]store.SkillRequirement, len(reqs))
	copy(out, reqs)
	for i := range out {
		if w, ok := overrides[out[i].Name]; ok && w > 0 {
			out[i].Weight = w
		}
	}
	return out
}

func assessSkill(req store.SkillRequirement, skills map[string]bool, tagCases map[string][]string) store.SkillAssessment {
	key := store.Normalize(req.Name)
	a := store.SkillAssessment{
		Skill:    req.Name,
		Weight:   req.Weight,
		MustHave: req.MustHave,
	}

	var tagHits []tagHit
	for tag, caseIDs := range tagCases {
		if tag == key || containsWord(tag, key) || containsWord(key, tag) {
			tagHits = append(tagHits, tagHit{tag: tag, caseIDs: caseIDs})
		}
	}
	sort.Slice(tagHits, func(i, j int) bool { return tagHits[i].tag < tagHits[j].tag })
	for _, hit := range tagHits {
		a.MatchedTags = append(a.MatchedTags, hit.tag)
		a.CaseIDs = append(a.CaseIDs, hit.caseIDs...)
	}
	a.CaseIDs = dedup(a.CaseIDs)

	switch {
	case skills[key] && len(a.CaseIDs) > 0:
		a.Status, a.Confidence = "matched", 0.95
		a.Reason = "简历技能清单与项目案例均可佐证"
	case skills[key]:
		a.Status, a.Confidence = "matched", 0.8
		a.Reason = "简历技能清单已列出，缺少直接项目案例"
	case len(a.CaseIDs) > 0:
		a.Status, a.Confidence = "weak", 0.55
		a.Reason = "技能清单未列出，仅项目标签存在间接依据"
	default:
		a.Status, a.Confidence = "gap", 0
		a.Reason = "简历与案例中均未找到该技能依据"
	}
	return a
}

func containsWord(s, sub string) bool {
	if len(sub) < 2 {
		return false
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func weightMap(reqs []store.SkillRequirement) map[string]int {
	m := map[string]int{}
	for _, r := range reqs {
		m[r.Name] = r.Weight
	}
	return m
}

func level(score float64) string {
	switch {
	case score >= 75:
		return "high"
	case score >= 55:
		return "medium"
	default:
		return "low"
	}
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

package main

import (
	"fmt"
	"sort"
	"time"
)

// MockModel 本地 mock 评价生成模型：基于所选目标/成果/反馈
// 生成确定性的评价草稿，并为缺少证据的判断打标。
type MockModel struct{}

type GenerateInput struct {
	EmployeeName string
	Period       string
	Goals        []Goal
	Achievements []Achievement
	Feedbacks    []Feedback
}

// Generate 为每个目标生成评价语句；有证据的语句附带引用，
// 没有任何证据支撑的目标会生成 Unsupported 标记的判断。
func (MockModel) Generate(in GenerateInput) []Statement {
	var stmts []Statement
	n := 0
	nextID := func() string {
		n++
		return fmt.Sprintf("st-%d", n)
	}
	for _, g := range in.Goals {
		var ev []EvidenceRef
		for _, a := range in.Achievements {
			if a.GoalID == g.ID {
				ev = append(ev, EvidenceRef{Kind: "achievement", ID: a.ID, Note: a.Title})
			}
		}
		for _, f := range in.Feedbacks {
			if f.GoalID == g.ID {
				ev = append(ev, EvidenceRef{Kind: "feedback", ID: f.ID, Note: f.Author})
			}
		}
		if len(ev) == 0 {
			stmts = append(stmts, Statement{
				ID:          nextID(),
				GoalID:      g.ID,
				Text:        fmt.Sprintf("在「%s」方面表现符合预期。", g.Title),
				Evidence:    nil,
				Unsupported: true,
				EditedBy:    "model",
			})
			continue
		}
		stmts = append(stmts, Statement{
			ID:       nextID(),
			GoalID:   g.ID,
			Text:     fmt.Sprintf("在「%s」方面取得了可验证的进展，相关成果与反馈见引用证据。", g.Title),
			Evidence: ev,
			EditedBy: "model",
		})
	}
	return stmts
}

// MergeEvidenceAcrossVersions 跨版本合并证据：
// 1. 汇总所有历史版本中语句引用的证据；
// 2. 按 kind+id 去重；
// 3. 对过期成果（早于考核周期开始、或已被更新成果取代）打 Stale 标记。
func MergeEvidenceAcrossVersions(d *Draft, goals []Goal, achievements []Achievement) []EvidenceRef {
	achByID := map[string]Achievement{}
	for _, a := range achievements {
		achByID[a.ID] = a
	}
	goalByID := map[string]Goal{}
	for _, g := range goals {
		goalByID[g.ID] = g
	}
	// 语句 -> 目标 的映射（用于按目标周期判断过期）
	stmtGoal := map[string]string{}
	for _, v := range d.Versions {
		for _, st := range v.Statements {
			if st.GoalID != "" {
				stmtGoal[st.ID] = st.GoalID
			}
		}
	}

	seen := map[string]bool{}
	var merged []EvidenceRef
	for _, v := range d.Versions {
		for _, st := range v.Statements {
			for _, ev := range st.Evidence {
				key := ev.Kind + ":" + ev.ID
				if seen[key] {
					continue
				}
				seen[key] = true
				if ev.Kind == "achievement" {
					ev.Stale = isStaleAchievement(achByID[ev.ID], goalByID[st.GoalID])
				}
				merged = append(merged, ev)
			}
		}
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Kind != merged[j].Kind {
			return merged[i].Kind < merged[j].Kind
		}
		return merged[i].ID < merged[j].ID
	})
	return merged
}

// isStaleAchievement 判断成果是否过期：被取代，或日期早于目标考核周期开始。
func isStaleAchievement(a Achievement, g Goal) bool {
	if a.ID == "" {
		return false
	}
	if a.SupersededBy != "" {
		return true
	}
	if g.PeriodStart != "" && a.Date != "" {
		if t, err := time.Parse("2006-01-02", a.Date); err == nil {
			if ps, err2 := time.Parse("2006-01-02", g.PeriodStart); err2 == nil {
				return t.Before(ps)
			}
		}
	}
	return false
}

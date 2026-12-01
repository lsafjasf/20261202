package store

import (
	"testing"

	"skillgap/internal/types"
)

func TestDiffVersions(t *testing.T) {
	prevReqs := []types.JobRequirement{{
		ID: "J1", Role: "后端",
		Requirements: []types.SkillRequirement{
			{Skill: "Go", MinLevel: 4, Headcount: 2},
			{Skill: "Old", MinLevel: 2, Headcount: 1},
		},
	}}
	nextReqs := []types.JobRequirement{{
		ID: "J1", Role: "后端",
		Requirements: []types.SkillRequirement{
			{Skill: "Go", MinLevel: 5, Headcount: 3},
			{Skill: "New", MinLevel: 3, Headcount: 1},
		},
	}}
	prevMembers := []types.Member{{
		ID: "M1", Name: "甲",
		Skills: []types.MemberSkill{{Skill: "Go", Level: 3}, {Skill: "Old", Level: 2}},
	}}
	nextMembers := []types.Member{{
		ID: "M1", Name: "甲",
		Skills: []types.MemberSkill{{Skill: "Go", Level: 4}, {Skill: "New", Level: 1}},
	}}

	changes := diffVersions(prevReqs, nextReqs, prevMembers, nextMembers)
	kinds := map[string]int{}
	for _, c := range changes {
		kinds[c.Kind]++
	}
	want := map[string]int{
		"requirement_level_changed":     1,
		"requirement_headcount_changed": 1,
		"requirement_added":             1,
		"requirement_removed":           1,
		"member_skill_level_changed":    1,
		"member_skill_added":            1,
		"member_skill_removed":          1,
	}
	for kind, n := range want {
		if kinds[kind] != n {
			t.Errorf("变更类型 %s 期望 %d 条，实际 %d 条", kind, n, kinds[kind])
		}
	}
}

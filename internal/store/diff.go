package store

import (
	"fmt"

	"skillgap/internal/types"
)

// diffVersions 计算新导入相对上一版本的变更映射，
// 覆盖岗位技能（新增/移除/等级或人数调整）与成员技能（新增/移除/等级变化）。
func diffVersions(prevReqs, nextReqs []types.JobRequirement,
	prevMembers, nextMembers []types.Member) []types.ChangeEntry {

	changes := []types.ChangeEntry{}

	type reqKey struct {
		role  string
		skill string
	}
	prevReqMap := map[reqKey]types.SkillRequirement{}
	for _, job := range prevReqs {
		for _, r := range job.Requirements {
			prevReqMap[reqKey{job.Role, r.Skill}] = r
		}
	}
	nextReqMap := map[reqKey]types.SkillRequirement{}
	for _, job := range nextReqs {
		for _, r := range job.Requirements {
			nextReqMap[reqKey{job.Role, r.Skill}] = r
		}
	}

	for key, next := range nextReqMap {
		prev, ok := prevReqMap[key]
		if !ok {
			changes = append(changes, types.ChangeEntry{
				Kind: "requirement_added", Entity: "job", EntityID: key.role,
				Skill: key.skill, To: next.MinLevel,
				Detail: fmt.Sprintf("岗位 %s 新增技能要求 %s（等级 %d，需 %d 人）",
					key.role, key.skill, next.MinLevel, next.Headcount),
			})
			continue
		}
		if prev.MinLevel != next.MinLevel {
			changes = append(changes, types.ChangeEntry{
				Kind: "requirement_level_changed", Entity: "job", EntityID: key.role,
				Skill: key.skill, From: prev.MinLevel, To: next.MinLevel,
				Detail: fmt.Sprintf("岗位 %s 的 %s 要求等级 %d → %d",
					key.role, key.skill, prev.MinLevel, next.MinLevel),
			})
		}
		if prev.Headcount != next.Headcount {
			changes = append(changes, types.ChangeEntry{
				Kind: "requirement_headcount_changed", Entity: "job", EntityID: key.role,
				Skill: key.skill, From: prev.Headcount, To: next.Headcount,
				Detail: fmt.Sprintf("岗位 %s 的 %s 需求人数 %d → %d",
					key.role, key.skill, prev.Headcount, next.Headcount),
			})
		}
	}
	for key, prev := range prevReqMap {
		if _, ok := nextReqMap[key]; !ok {
			changes = append(changes, types.ChangeEntry{
				Kind: "requirement_removed", Entity: "job", EntityID: key.role,
				Skill: key.skill, From: prev.MinLevel,
				Detail: fmt.Sprintf("岗位 %s 移除技能要求 %s", key.role, key.skill),
			})
		}
	}

	type memberKey struct {
		memberID string
		skill    string
	}
	prevSkillMap := map[memberKey]int{}
	prevNameMap := map[string]string{}
	for _, m := range prevMembers {
		prevNameMap[m.ID] = m.Name
		for _, sk := range m.Skills {
			prevSkillMap[memberKey{m.ID, sk.Skill}] = sk.Level
		}
	}
	nextSkillMap := map[memberKey]int{}
	for _, m := range nextMembers {
		for _, sk := range m.Skills {
			nextSkillMap[memberKey{m.ID, sk.Skill}] = sk.Level
		}
	}

	for key, nextLevel := range nextSkillMap {
		prevLevel, ok := prevSkillMap[key]
		name := memberName(nextMembers, key.memberID)
		if !ok {
			changes = append(changes, types.ChangeEntry{
				Kind: "member_skill_added", Entity: "member", EntityID: key.memberID,
				Skill: key.skill, To: nextLevel,
				Detail: fmt.Sprintf("成员 %s 新增技能 %s（等级 %d）", name, key.skill, nextLevel),
			})
			continue
		}
		if prevLevel != nextLevel {
			changes = append(changes, types.ChangeEntry{
				Kind: "member_skill_level_changed", Entity: "member", EntityID: key.memberID,
				Skill: key.skill, From: prevLevel, To: nextLevel,
				Detail: fmt.Sprintf("成员 %s 的 %s 等级 %d → %d",
					name, key.skill, prevLevel, nextLevel),
			})
		}
	}
	for key, prevLevel := range prevSkillMap {
		if _, ok := nextSkillMap[key]; !ok {
			name := prevNameMap[key.memberID]
			if name == "" {
				name = key.memberID
			}
			changes = append(changes, types.ChangeEntry{
				Kind: "member_skill_removed", Entity: "member", EntityID: key.memberID,
				Skill: key.skill, From: prevLevel,
				Detail: fmt.Sprintf("成员 %s 移除技能 %s", name, key.skill),
			})
		}
	}
	return changes
}

func memberName(members []types.Member, id string) string {
	for _, m := range members {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

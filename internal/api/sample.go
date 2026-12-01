package api

import "skillgap/internal/types"

// SamplePayload 返回内置 mock 数据，供页面一键载入体验完整流程。
func SamplePayload() types.ImportPayload {
	return types.ImportPayload{
		Source: "内置示例数据",
		Requirements: []types.JobRequirement{
			{
				ID: "J1", Role: "后端工程师", Department: "研发部",
				Requirements: []types.SkillRequirement{
					{Skill: "Go", MinLevel: 4, Headcount: 3, Importance: "高"},
					{Skill: "数据库设计", MinLevel: 3, Headcount: 2, Importance: "高"},
					{Skill: "Kubernetes", MinLevel: 3, Headcount: 2, Importance: "中"},
				},
			},
			{
				ID: "J2", Role: "前端工程师", Department: "研发部",
				Requirements: []types.SkillRequirement{
					{Skill: "JavaScript", MinLevel: 4, Headcount: 2, Importance: "高"},
					{Skill: "Go", MinLevel: 2, Headcount: 1, Importance: "低"},
				},
			},
		},
		Members: []types.Member{
			{
				ID: "M1", Name: "张伟", Role: "后端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "Go", Level: 4}, {Skill: "数据库设计", Level: 3}},
			},
			{
				ID: "M2", Name: "李娜", Role: "后端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "Go", Level: 3}, {Skill: "Kubernetes", Level: 2}},
			},
			{
				ID: "M3", Name: "王强", Role: "后端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "Go", Level: 2}, {Skill: "数据库设计", Level: 2}},
			},
			{
				ID: "M4", Name: "赵敏", Role: "前端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "JavaScript", Level: 4}},
			},
			{
				ID: "M5", Name: "陈杰", Role: "前端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "JavaScript", Level: 2}, {Skill: "Go", Level: 3}},
			},
		},
	}
}

package analysis

import (
	"testing"

	"skillgap/internal/types"
)

func sampleVersion() types.VersionRecord {
	return types.VersionRecord{
		Version: 1,
		Requirements: []types.JobRequirement{{
			ID: "J1", Role: "后端工程师", Department: "研发部",
			Requirements: []types.SkillRequirement{
				{Skill: "Go", MinLevel: 4, Headcount: 2},
				{Skill: "K8s", MinLevel: 3, Headcount: 1},
			},
		}},
		Members: []types.Member{
			{ID: "M1", Name: "甲", Role: "后端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "Go", Level: 4}}},
			{ID: "M2", Name: "乙", Role: "后端工程师", Department: "研发部",
				Skills: []types.MemberSkill{{Skill: "Go", Level: 2}}},
		},
	}
}

func TestRunClassifiesThreeStatuses(t *testing.T) {
	result := Run(sampleVersion(), types.AnalysisScope{})

	if result.Summary["totalSkills"] != 2 {
		t.Fatalf("期望 2 项技能，实际 %d", result.Summary["totalSkills"])
	}
	if result.Summary[types.StatusAdequate] != 0 ||
		result.Summary[types.StatusInsufficient] != 1 ||
		result.Summary[types.StatusMissing] != 1 {
		t.Fatalf("三类状态计数异常: %v", result.Summary)
	}

	bySkill := map[string]types.GapItem{}
	for _, g := range result.Gaps {
		bySkill[g.Skill] = g
	}
	goGap := bySkill["Go"]
	if goGap.Status != types.StatusInsufficient || goGap.CoveredCount != 1 || goGap.ShortageCount != 1 {
		t.Fatalf("Go 缺口判定错误: %+v", goGap)
	}
	if len(goGap.ShortMembers) != 1 || goGap.ShortMembers[0].Gap != 2 {
		t.Fatalf("未达标成员明细错误: %+v", goGap.ShortMembers)
	}
	k8sGap := bySkill["K8s"]
	if k8sGap.Status != types.StatusMissing {
		t.Fatalf("K8s 应为完全缺失，实际 %s", k8sGap.Status)
	}

	if len(result.Suggestions) != 2 {
		t.Fatalf("期望 2 条培训建议，实际 %d", len(result.Suggestions))
	}
	for _, sg := range result.Suggestions {
		if sg.Rationale == "" || sg.ModelID == "" {
			t.Fatalf("培训建议缺少依据或模型标识: %+v", sg)
		}
	}
}

func TestRunRespectsScope(t *testing.T) {
	rec := sampleVersion()
	rec.Requirements = append(rec.Requirements, types.JobRequirement{
		ID: "J2", Role: "前端工程师", Department: "研发部",
		Requirements: []types.SkillRequirement{{Skill: "JS", MinLevel: 3, Headcount: 1}},
	})
	result := Run(rec, types.AnalysisScope{RoleFilter: "前端工程师"})
	if result.Summary["totalSkills"] != 1 || result.Gaps[0].Skill != "JS" {
		t.Fatalf("范围过滤未生效: %+v", result.Gaps)
	}
}

package analysis

import (
	"sort"

	"skillgap/internal/mockmodel"
	"skillgap/internal/types"
)

// Run 基于指定版本数据与分析范围重算技能缺口，并由本地 mock 模型生成培训建议。
func Run(rec types.VersionRecord, scope types.AnalysisScope) types.GapAnalysis {
	gaps := []types.GapItem{}

	for _, job := range rec.Requirements {
		if scope.RoleFilter != "" && job.Role != scope.RoleFilter {
			continue
		}
		if scope.DepartmentFilter != "" && job.Department != scope.DepartmentFilter {
			continue
		}
		candidates := membersForRole(rec.Members, job)
		for _, req := range job.Requirements {
			gap := buildGap(job, req, candidates)
			gaps = append(gaps, gap)
		}
	}

	sort.SliceStable(gaps, func(i, j int) bool {
		order := map[string]int{types.StatusMissing: 0, types.StatusInsufficient: 1, types.StatusAdequate: 2}
		if order[gaps[i].Status] != order[gaps[j].Status] {
			return order[gaps[i].Status] < order[gaps[j].Status]
		}
		if gaps[i].ShortageCount != gaps[j].ShortageCount {
			return gaps[i].ShortageCount > gaps[j].ShortageCount
		}
		return gaps[i].Skill < gaps[j].Skill
	})

	suggestions := mockmodel.Suggest(gaps)
	summary := map[string]int{
		types.StatusAdequate:     0,
		types.StatusInsufficient: 0,
		types.StatusMissing:      0,
		"totalSkills":            len(gaps),
	}
	for _, g := range gaps {
		summary[g.Status]++
	}

	return types.GapAnalysis{
		GeneratedAt: rec.ImportedAt,
		Version:     rec.Version,
		Scope:       scope,
		Summary:     summary,
		Gaps:        gaps,
		Suggestions: suggestions,
	}
}

func membersForRole(members []types.Member, job types.JobRequirement) []types.Member {
	out := []types.Member{}
	for _, m := range members {
		if m.Role != job.Role {
			continue
		}
		if job.Department != "" && m.Department != "" && m.Department != job.Department {
			continue
		}
		out = append(out, m)
	}
	return out
}

func buildGap(job types.JobRequirement, req types.SkillRequirement,
	candidates []types.Member) types.GapItem {

	gap := types.GapItem{
		Skill:          req.Skill,
		Role:           job.Role,
		Department:     job.Department,
		MinLevel:       req.MinLevel,
		RequiredCount:  req.Headcount,
		CoveredMembers: []string{},
		ShortMembers:   []types.GapMember{},
	}

	for _, m := range candidates {
		level := skillLevel(m, req.Skill)
		if level >= req.MinLevel {
			gap.CoveredCount++
			gap.CoveredMembers = append(gap.CoveredMembers, m.Name)
			continue
		}
		gap.ShortMembers = append(gap.ShortMembers, types.GapMember{
			MemberID:  m.ID,
			Name:      m.Name,
			HaveLevel: level,
			NeedLevel: req.MinLevel,
			Gap:       req.MinLevel - level,
		})
	}

	gap.ShortageCount = req.Headcount - gap.CoveredCount
	if gap.ShortageCount < 0 {
		gap.ShortageCount = 0
	}
	switch {
	case gap.CoveredCount == 0:
		gap.Status = types.StatusMissing
	case gap.CoveredCount < req.Headcount:
		gap.Status = types.StatusInsufficient
	default:
		gap.Status = types.StatusAdequate
	}
	return gap
}

func skillLevel(m types.Member, skill string) int {
	for _, sk := range m.Skills {
		if sk.Skill == skill {
			return sk.Level
		}
	}
	return 0
}

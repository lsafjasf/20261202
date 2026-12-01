// Package mockmodel 提供本地的培训建议规则模型，不依赖任何外部服务。
package mockmodel

import (
	"fmt"
	"strings"

	"skillgap/internal/types"
)

const ModelID = "local-mock-trainer-1"

// Suggest 根据缺口列表产出培训建议，每条建议都附带可追溯的培训依据。
func Suggest(gaps []types.GapItem) []types.TrainingSuggestion {
	out := []types.TrainingSuggestion{}
	seq := 0
	for _, gap := range gaps {
		if gap.Status == types.StatusAdequate {
			continue
		}
		seq++
		audience := []string{}
		maxGap := 0
		for _, sm := range gap.ShortMembers {
			audience = append(audience, sm.Name)
			if sm.Gap > maxGap {
				maxGap = sm.Gap
			}
		}

		method := pickMethod(gap, maxGap)
		priority := pickPriority(gap)
		rationale := buildRationale(gap)

		out = append(out, types.TrainingSuggestion{
			ID:          fmt.Sprintf("SUG-%03d", seq),
			Skill:       gap.Skill,
			Role:        gap.Role,
			Department:  gap.Department,
			Method:      method,
			Priority:    priority,
			TargetLevel: gap.MinLevel,
			Audience:    audience,
			Rationale:   rationale,
			ModelID:     ModelID,
		})
	}
	return out
}

func pickMethod(gap types.GapItem, maxGap int) string {
	switch {
	case gap.Status == types.StatusMissing:
		return "外部专家集训 + 基础认证（从零建立能力）"
	case maxGap >= 2:
		return "系统培训课程 + 导师带教（跨级提升）"
	default:
		return "在岗实战工作坊 + 同伴学习（小幅补差）"
	}
}

func pickPriority(gap types.GapItem) string {
	switch {
	case gap.Status == types.StatusMissing:
		return "高"
	case gap.ShortageCount >= 2:
		return "高"
	default:
		return "中"
	}
}

func buildRationale(gap types.GapItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "岗位 %s 要求 %s 达到等级 %d、配备 %d 人；",
		gap.Role, gap.Skill, gap.MinLevel, gap.RequiredCount)
	switch gap.Status {
	case types.StatusMissing:
		fmt.Fprintf(&b, "当前无成员达标，属于完全缺失技能，需从零培养。")
	case types.StatusInsufficient:
		names := []string{}
		for _, sm := range gap.ShortMembers {
			names = append(names, fmt.Sprintf("%s（现等级 %d，差 %d 级）",
				sm.Name, sm.HaveLevel, sm.Gap))
		}
		fmt.Fprintf(&b, "达标 %d 人，缺口 %d 人；未达标成员：%s。",
			gap.CoveredCount, gap.ShortageCount, strings.Join(names, "、"))
	}
	return b.String()
}

package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func validDimensionChoice(choice string) bool {
	switch choice {
	case SideA, SideB, SideTie, SideSkip:
		return true
	default:
		return false
	}
}

func validPreference(choice string) bool {
	switch choice {
	case SideA, SideB, SideTie:
		return true
	default:
		return false
	}
}

func EvaluateConsistency(preference string, dimensions map[string]string, reason string, tags []string) Consistency {
	checks := make([]ConsistencyCheck, 0, 3)
	complete := true
	missing := make([]string, 0, len(dimensionOrder))
	for _, key := range dimensionOrder {
		if !validDimensionChoice(dimensions[key]) {
			complete = false
			missing = append(missing, dimensionMeta[key].Label)
		}
	}
	completeCheck := ConsistencyCheck{
		ID:     "dimensions",
		Label:  "四项判断完整",
		Passed: complete,
	}
	if complete {
		completeCheck.Detail = "事实、引用、完整性、表达均已独立判断"
	} else {
		completeCheck.Detail = "缺少：" + strings.Join(missing, "、")
	}
	checks = append(checks, completeCheck)

	aSupport, bSupport := 0, 0
	for _, key := range dimensionOrder {
		switch dimensions[key] {
		case SideA:
			aSupport++
		case SideB:
			bSupport++
		}
	}
	alignment := ConsistencyCheck{
		ID:     "alignment",
		Label:  "总体偏好与分项方向一致",
		Passed: true,
	}
	switch preference {
	case SideA:
		if aSupport == 0 {
			alignment.Passed = false
			alignment.Detail = "总体选择响应 A，但没有任何分项支持 A"
		} else if bSupport == len(dimensionOrder) {
			alignment.Passed = false
			alignment.Detail = "四项判断全部支持响应 B，与总体偏好相反"
		} else {
			alignment.Detail = fmt.Sprintf("响应 A 在 %d 个分项领先，响应 B 在 %d 个分项领先", aSupport, bSupport)
		}
	case SideB:
		if bSupport == 0 {
			alignment.Passed = false
			alignment.Detail = "总体选择响应 B，但没有任何分项支持 B"
		} else if aSupport == len(dimensionOrder) {
			alignment.Passed = false
			alignment.Detail = "四项判断全部支持响应 A，与总体偏好相反"
		} else {
			alignment.Detail = fmt.Sprintf("响应 B 在 %d 个分项领先，响应 A 在 %d 个分项领先", bSupport, aSupport)
		}
	case SideTie:
		if aSupport == len(dimensionOrder) || bSupport == len(dimensionOrder) {
			alignment.Passed = false
			alignment.Detail = "总体选择平局，但四项分项全部支持同一侧"
		} else if aSupport >= 3 || bSupport >= 3 {
			alignment.Warning = true
			alignment.Detail = "总体为平局，但分项明显偏向一侧，建议复核"
		} else {
			alignment.Detail = "总体平局与分项权衡基本一致"
		}
	default:
		alignment.Passed = false
		alignment.Detail = "总体偏好无效"
	}
	checks = append(checks, alignment)

	reasonText := strings.TrimSpace(reason)
	reasonCheck := ConsistencyCheck{
		ID:     "reason",
		Label:  "理由可用于复核",
		Passed: utf8.RuneCountInString(reasonText) >= 6 || len(tags) > 0,
	}
	if reasonCheck.Passed {
		if len(tags) > 0 {
			reasonCheck.Detail = "已记录结构化理由与补充说明"
		} else {
			reasonCheck.Detail = "已记录文字理由"
		}
	} else {
		reasonCheck.Detail = "补充至少 6 个字或选择一个理由标签，便于后续复核"
	}
	checks = append(checks, reasonCheck)

	status := "consistent"
	failed, warned := false, false
	for _, check := range checks {
		if !check.Passed {
			failed = true
		}
		if check.Warning {
			warned = true
		}
	}
	if failed || warned {
		status = "review"
	}
	summary := "判断完整，偏好、分项与理由之间未见矛盾"
	if status == "review" {
		summary = "判断已记录，但存在需要复核的冲突；该记录仍会按版本保留"
	}
	return Consistency{Status: status, Summary: summary, Checks: checks}
}

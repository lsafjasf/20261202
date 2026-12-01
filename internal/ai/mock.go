// Package ai 提供本地 mock 的反馈分析能力，不依赖任何外部模型服务。
package ai

import (
	"fmt"
	"strings"

	"feedback2card/internal/models"
)

// Draft 是 mock 模型生成的需求卡草稿。
type Draft struct {
	ProblemDescription string          `json:"problem_description"`
	AffectedUsers      string          `json:"affected_users"`
	Evidence           []string        `json:"evidence"`
	ExpectedOutcome    string          `json:"expected_outcome"`
	Priority           string          `json:"priority"`
	Owner              string          `json:"owner"`
	PendingFields      map[string]bool `json:"pending_fields"`
}

// Analyze 基于规则对反馈做确定性分析，字段依据不足时标记为待确认。
func Analyze(fb models.Feedback) Draft {
	channels := make([]string, 0, len(fb.Evidence))
	evidence := make([]string, 0, len(fb.Evidence))
	for _, ev := range fb.Evidence {
		channels = append(channels, ev.Channel)
		evidence = append(evidence, fmt.Sprintf("[%s] %s（%d 次上报）", ev.Channel, ev.Excerpt, ev.Count))
	}

	pending := map[string]bool{
		"problem_description": false,
		"affected_users":      len(fb.AffectedUserIDs) == 0,
		"evidence":            false,
		"expected_outcome":    false,
		"priority":            false,
		"owner":               true, // mock 无法决定负责人，一律待确认
	}

	scene, expected := inferScene(fb.Content)
	problem := fmt.Sprintf("%s。该问题已在 %s 共 %d 次上报，涉及 %d 名用户。",
		scene, strings.Join(channels, "、"), fb.SubmissionCount, len(fb.AffectedUserIDs))

	affected := fmt.Sprintf("当前已识别受影响用户 %d 名：%s",
		len(fb.AffectedUserIDs), strings.Join(fb.AffectedUserIDs, "、"))
	if len(fb.AffectedUserIDs) == 0 {
		affected = "缺少用户标识，受影响范围待确认"
	}

	priority := inferPriority(fb)

	return Draft{
		ProblemDescription: problem,
		AffectedUsers:      affected,
		Evidence:           evidence,
		ExpectedOutcome:    expected,
		Priority:           priority,
		Owner:              "",
		PendingFields:      pending,
	}
}

func inferScene(content string) (scene, expected string) {
	switch {
	case strings.Contains(content, "支付") || strings.Contains(content, "结算") || strings.Contains(content, "订单"):
		return "用户在结算/支付环节遇到阻塞，核心交易链路失败",
			"提交订单后应在 3 秒内进入支付结果页；失败时给出明确错误提示且购物车状态保持一致"
	case strings.Contains(content, "搜索") || strings.Contains(content, "筛选") || strings.Contains(content, "翻"):
		return "搜索筛选条件在分页后丢失，导致结果集与用户预期不一致",
			"翻页及返回时保留全部已选筛选条件，结果页仅展示符合条件的商品"
	case strings.Contains(content, "夜间") || strings.Contains(content, "颜色") || strings.Contains(content, "看不清"):
		return "夜间模式下界面元素对比度不足，关键信息可读性差",
			"夜间模式未读角标文字与背景对比度达到 WCAG AA 标准，用户可清晰辨识数量"
	default:
		return "用户反馈的问题场景需要人工进一步归类",
			"问题复现并修复后，相关操作结果与用户预期保持一致"
	}
}

func inferPriority(fb models.Feedback) string {
	blocking := false
	for _, kw := range []string{"支付", "结算", "订单", "登录", "崩溃", "闪退"} {
		if strings.Contains(fb.Content, kw) {
			blocking = true
			break
		}
	}
	switch {
	case blocking && fb.SubmissionCount >= 3:
		return "P0"
	case blocking:
		return "P1"
	case fb.SubmissionCount >= 2:
		return "P2"
	default:
		return "P3"
	}
}

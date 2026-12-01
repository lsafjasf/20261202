package mockmodel

import (
	"regexp"
	"strings"

	"reqbreak/internal/model"
)

const modelName = "local-mock-1"

var placeholderRe = regexp.MustCompile(`(待定|TBD|待补充|XXX|\?{2,}|未知|稍后确认)`)

type globalCheck struct {
	keywords []string
	label    string
}

// 全局缺失信息检查：整份需求里没有这些关键信息就提示。
var globalChecks = []globalCheck{
	{[]string{"性能", "响应", "耗时", "并发", "qps", "延迟"}, "未说明性能/响应时间要求"},
	{[]string{"兼容", "浏览器", "版本", "设备", "终端"}, "未说明兼容性/运行环境范围"},
	{[]string{"权限", "角色", "登录", "鉴权"}, "未说明权限或角色约束"},
}

// GenerateTasks 为每个条目生成开发、测试、验收三类任务。
func GenerateTasks(items []model.RequirementItem, raw string, seq *int) []model.Task {
	globalMissing := globalMissingInfo(raw)
	tasks := make([]model.Task, 0, len(items)*3)
	for _, item := range items {
		summary := summarize(item.Text)
		missing := itemMissingInfo(item.Text)
		missing = append(missing, globalMissing...)

		specs := []struct {
			typ   string
			title string
		}{
			{model.TypeDev, "开发：" + summary},
			{model.TypeTest, "测试：" + summary},
			{model.TypeAccept, "验收：" + summary},
		}
		for _, sp := range specs {
			*seq++
			tasks = append(tasks, model.Task{
				ID:          "T" + itoa(*seq),
				ItemKey:     item.Key,
				Type:        sp.typ,
				Title:       sp.title,
				Status:      model.StatusTodo,
				MissingInfo: append([]string{}, missing...),
				Criteria:    buildCriteria(item.Key, sp.typ, item.Text),
				SourceModel: modelName,
				Lifecycle:   model.LifecycleActive,
			})
		}
	}
	return tasks
}

func itemMissingInfo(text string) []string {
	var missing []string
	if placeholderRe.MatchString(text) {
		missing = append(missing, "条目包含待定/占位内容，需补充细节")
	}
	if !strings.ContainsAny(text, "0123456789") &&
		!containsAny(text, []string{"页面", "接口", "按钮", "流程", "报告", "列表", "导出", "登录", "支付"}) {
		missing = append(missing, "缺少可验证的交付物或交互对象描述")
	}
	return missing
}

func globalMissingInfo(raw string) []string {
	var missing []string
	for _, check := range globalChecks {
		if !containsAny(raw, check.keywords) {
			missing = append(missing, check.label)
		}
	}
	return missing
}

func buildCriteria(itemKey, typ, text string) []model.Criterion {
	summary := summarize(text)
	id := func(idx int) string { return itemKey + "-" + typ + "-" + itoa(idx) }
	switch typ {
	case model.TypeDev:
		return []model.Criterion{
			{ID: id(1), Text: "「" + summary + "」代码实现完成并通过自测"},
		}
	case model.TypeTest:
		return []model.Criterion{
			{ID: id(1), Text: "「" + summary + "」正常路径用例通过"},
			{ID: id(2), Text: "「" + summary + "」异常/边界用例通过"},
		}
	default:
		return []model.Criterion{
			{ID: id(1), Text: "「" + summary + "」按需求原文演示验收通过"},
			{ID: id(2), Text: "「" + summary + "」缺失信息补充确认后关闭"},
		}
	}
}

func summarize(text string) string {
	r := []rune(strings.TrimSpace(text))
	if len(r) <= 24 {
		return string(r)
	}
	return string(r[:24]) + "…"
}

func containsAny(text string, keywords []string) bool {
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

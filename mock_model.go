package main

import "strings"

func localModelInfo() ModelInfo {
	return ModelInfo{Provider: "local-mock", Model: "curriculum-impact-v1", Status: "ready"}
}

func generateSubstitute(chapterTitle string, item Material, reason string) Substitute {
	kind := item.Type
	if kind == "" {
		kind = "学习资料"
	}
	format := "8 分钟微课 + 可打印清单"
	if strings.Contains(kind, "手册") || strings.Contains(kind, "讲义") {
		format = "图文速览 + 关键步骤卡"
	}
	if strings.Contains(kind, "数据") || strings.Contains(kind, "实验") {
		format = "脱敏样例数据 + 操作演示"
	}
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = "待停用资料"
	}
	summary := "围绕《" + chapterTitle + "》的核心目标重建内容，确保不依赖已停用资料也能完成本章练习。"
	if reason != "" {
		summary += " 原资料状态：" + reason + "。"
	}
	return Substitute{
		Title:   title + " · 替代内容",
		Format:  format,
		Summary: summary,
		Steps: []string{
			"保留原资料中的关键概念，并标注新版口径差异",
			"提供 1 个可独立完成的示例与 1 个检查清单",
			"由章节负责人在发布前完成内容与练习的一致性复核",
		},
		Source: "local-mock/curriculum-v1",
	}
}

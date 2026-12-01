// Package llm 提供本地 mock 模型。
//
// 真实环境会调用大模型；这里用确定性的模板规则替代，输出可预测、可测试，
// 并且把栏目序号、篇序号纳入生成结果，使得重排后未锁定内容的变化可被观察。
package llm

import (
	"fmt"
	"strings"

	"newsletter/internal/model"
)

type Mock struct{}

func New() *Mock { return &Mock{} }

var sectionNameMap = map[string]string{
	"后端技术":    "技术深潜",
	"运维与基础设施": "基础设施观察",
	"前端体验":    "前端新风向",
	"团队与流程":   "团队效能",
}

// SectionName 按主题生成栏目名称。
func (m *Mock) SectionName(topic string) string {
	if name, ok := sectionNameMap[topic]; ok {
		return name
	}
	return topic + "观察"
}

// RefTitle 为一次文章引用生成最终标题，包含栏目与篇序号。
func (m *Mock) RefTitle(article model.Article, sectionPosition, refPosition int) string {
	return fmt.Sprintf("【第%d栏·%d】%s", sectionPosition, refPosition, article.Title)
}

// RefSummary 为一次文章引用生成摘要，包含栏目与篇序号。
func (m *Mock) RefSummary(article model.Article, sectionPosition, refPosition int) string {
	return fmt.Sprintf("第%d栏第%d篇｜%s（原载于 %s）", sectionPosition, refPosition, article.Summary, article.Published)
}

// BriefingTitle 生成简报总标题。
func (m *Mock) BriefingTitle(date string, topics []string) string {
	return fmt.Sprintf("技术周报 · %s · 聚焦 %s", date, strings.Join(topics, "、"))
}

// BriefingIntro 生成简报导语。
func (m *Mock) BriefingIntro(date string, sectionNames []string, articleCount int) string {
	return fmt.Sprintf("本期周报（%s）共收录 %d 篇已发布文章，按主题分为 %d 个栏目：%s。以下内容由本地 mock 模型按引用位置自动生成，人工锁定的条目不会被覆盖。",
		date, articleCount, len(sectionNames), strings.Join(sectionNames, "、"))
}

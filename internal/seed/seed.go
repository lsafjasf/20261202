// Package seed builds the bundled demo workspace: realistic Chinese article
// titles and planned topics across four departments, including one excluded
// duplicate article and the cross-department lifecycle merge candidate.
package seed

import (
	"time"

	"gapanalysis/internal/model"
)

// Build returns a fresh, fully populated demo state. All timestamps are fixed
// relative to now so snapshots remain natural but deterministic in ordering.
func Build() *model.State {
	now := time.Now()
	st := model.NewState()
	st.Revision = 1
	st.Articles = buildArticles(now)
	st.Topics = buildTopics(now)

	base := now.Add(-48 * time.Hour)
	st.Audit = []model.AuditEntry{
		{
			ID: "aud-0001", Seq: 1, At: base, Actor: "运营",
			Action: "demo.load", EntityType: "workspace", EntityID: "seed",
			Summary: "载入示例工作区：导入 30 篇已有文章标题与 13 个计划主题",
			Basis:   "示例数据覆盖产品、技术、市场、客户成功四个部门，用于演示缺口分析全流程",
		},
		{
			ID: "aud-0002", Seq: 2, At: base.Add(2 * time.Hour), Actor: "运营",
			Action: "article.exclude", EntityType: "article", EntityID: "art-0030",
			Summary: "排除文章《用户增长周会纪要：本周数据同步（重复稿件）》",
			Basis:   "与 art-0001《用户增长实战：从拉新到留存的完整漏斗拆解》主题与内容重复，不计入覆盖统计",
			Detail:  map[string]any{"excluded": true, "reason": "重复稿件，运营核对后排除"},
		},
	}
	st.SeqCounter = 2
	return st
}

func article(id, title, source string, at time.Time) model.Article {
	return model.Article{
		ID:        id,
		Title:     title,
		Source:    source,
		BatchID:   "batch-seed-1",
		CreatedAt: at,
	}
}

func excludedArticle(id, title, source, reason string, at time.Time) model.Article {
	a := article(id, title, source, at)
	a.Excluded = true
	a.ExcludeReason = reason
	ts := at.Add(time.Hour)
	a.ExcludedAt = &ts
	return a
}

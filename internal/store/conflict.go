package store

import (
	"fmt"

	"contentapproval/internal/model"
)

// buildConflictLocked 基于客户端基线修订号，逐字段计算三方差异。
// client 为 nil 表示客户端本次不提交正文（如审阅人提交意见），其基线值即 base。
func (s *Store) buildConflictLocked(a *model.Article, baseRev int64, client *ContentInput) *Conflict {
	base := contentAtRevision(a, baseRev)
	cur := a.Versions[len(a.Versions)-1]
	c := &Conflict{
		BaseRevision:     baseRev,
		CurrentRevision:  a.Revision,
		BaseVersionNo:    base.No,
		CurrentVersionNo: cur.No,
		Fields:           []FieldConflict{},
		Article:          cloneArticle(a),
	}

	clientTitle := base.Title
	if client != nil {
		clientTitle = client.Title
	}
	if base.Title != cur.Title || base.Title != clientTitle {
		change := classifyChange(base.Title != clientTitle, base.Title != cur.Title)
		c.Fields = append(c.Fields, FieldConflict{
			Key: "title", Label: "文章标题", Kind: "title", Change: change,
			Base: base.Title, Client: clientTitle, Server: cur.Title,
		})
	}

	baseParas := paraMap(base.Paragraphs)
	serverParas := paraMap(cur.Paragraphs)
	clientParas := baseParas
	if client != nil {
		clientParas = paraMap(client.Paragraphs)
	}

	ids := orderedIDs(base.Paragraphs, cur.Paragraphs, paragraphsFromMap(clientParas))
	for _, pid := range ids {
		b, bok := baseParas[pid]
		cp, cok := clientParas[pid]
		sv, sok := serverParas[pid]
		baseText, clientText, serverText := b.Text, cp.Text, sv.Text
		clientChanged := bok != cok || b.Text != cp.Text
		serverChanged := bok != sok || b.Text != sv.Text
		if !clientChanged && !serverChanged {
			continue
		}
		label := paragraphLabel(cur.Paragraphs, pid, base.Paragraphs)
		c.Fields = append(c.Fields, FieldConflict{
			Key: "paragraph:" + pid, Label: label, Kind: "paragraph",
			ParagraphID: pid, Change: classifyChange(clientChanged, serverChanged),
			Base: baseText, Client: clientText, Server: serverText,
		})
	}

	var newReviews []model.Review
	baseReviewCount := 0
	for _, r := range a.Reviews {
		if r.Revision <= baseRev {
			baseReviewCount++
		}
		if r.Revision > baseRev {
			newReviews = append(newReviews, *cloneReview(&r))
		}
	}
	if len(newReviews) > 0 {
		c.Fields = append(c.Fields, FieldConflict{
			Key: "reviews", Label: "审批意见与状态", Kind: "reviews", Change: "server",
			BaseCount: baseReviewCount, ServerCount: len(a.Reviews),
			ServerReviews: newReviews,
			BaseStatus:    statusAtRevision(a, baseRev), ServerStatus: a.Status,
		})
	}
	if bs := statusAtRevision(a, baseRev); bs != a.Status && len(newReviews) == 0 {
		c.Fields = append(c.Fields, FieldConflict{
			Key: "status", Label: "审批状态", Kind: "status", Change: "server",
			BaseStatus: bs, ServerStatus: a.Status,
		})
	}
	return c
}

func classifyChange(clientChanged, serverChanged bool) string {
	switch {
	case clientChanged && serverChanged:
		return "both"
	case clientChanged:
		return "client"
	default:
		return "server"
	}
}

// contentAtRevision 返回修订号 rev 时对应的内容快照（取 Revision <= rev 的最新版本）。
func contentAtRevision(a *model.Article, rev int64) model.Version {
	var best model.Version
	found := false
	for _, v := range a.Versions {
		if v.Revision <= rev {
			best = v
			found = true
		}
	}
	if !found && len(a.Versions) > 0 {
		return a.Versions[0]
	}
	return best
}

// statusAtRevision 重放截至 rev 的提交与审批事件，得到当时状态。
func statusAtRevision(a *model.Article, rev int64) string {
	type event struct {
		rev    int64
		status string
		order  int
	}
	events := []event{}
	for _, v := range a.Versions {
		if v.Revision <= rev && v.Kind == model.VersionSubmit {
			events = append(events, event{rev: v.Revision, status: model.StatusSubmitted, order: 0})
		}
	}
	for i, r := range a.Reviews {
		if r.Revision <= rev {
			events = append(events, event{rev: r.Revision, status: actionStatus(r.Action), order: i + 1})
		}
	}
	status := model.StatusDraft
	// 修订号单调递增，直接按 rev 排序（同 rev 时审批在后）。
	for i := 0; i < len(events); i++ {
		for j := i + 1; j < len(events); j++ {
			if events[j].rev < events[i].rev ||
				(events[j].rev == events[i].rev && events[j].order < events[i].order) {
				events[i], events[j] = events[j], events[i]
			}
		}
	}
	for _, e := range events {
		status = e.status
	}
	return status
}

func actionStatus(action string) string {
	switch action {
	case model.ActionApprove:
		return model.StatusApproved
	case model.ActionReturn:
		return model.StatusReturned
	case model.ActionSupplement:
		return model.StatusSupplement
	default:
		return model.StatusDraft
	}
}

func validAction(action string) bool {
	return action == model.ActionApprove || action == model.ActionReturn || action == model.ActionSupplement
}

func statusLabel(status string) string {
	switch status {
	case model.StatusDraft:
		return "草稿"
	case model.StatusSubmitted:
		return "待审阅"
	case model.StatusApproved:
		return "已通过"
	case model.StatusReturned:
		return "已退回"
	case model.StatusSupplement:
		return "要求补充"
	default:
		return fmt.Sprintf("未知状态(%s)", status)
	}
}

func paragraphLabel(cur []model.Paragraph, pid string, base []model.Paragraph) string {
	if idx := paragraphIndexByID(cur, pid); idx >= 0 {
		return fmt.Sprintf("第 %d 段", idx+1)
	}
	if idx := paragraphIndexByID(base, pid); idx >= 0 {
		return fmt.Sprintf("第 %d 段（服务器已删除）", idx+1)
	}
	return "新增段落"
}

func paragraphIndexByID(ps []model.Paragraph, pid string) int {
	for i, p := range ps {
		if p.ID == pid {
			return i
		}
	}
	return -1
}

func paraMap(ps []model.Paragraph) map[string]model.Paragraph {
	m := make(map[string]model.Paragraph, len(ps))
	for _, p := range ps {
		m[p.ID] = p
	}
	return m
}

func paragraphsFromMap(m map[string]model.Paragraph) []model.Paragraph {
	out := make([]model.Paragraph, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out
}

// orderedIDs 按基线、服务器、客户端出现顺序合并段落 ID，去重。
func orderedIDs(groups ...[]model.Paragraph) []string {
	seen := map[string]bool{}
	ids := []string{}
	for _, g := range groups {
		for _, p := range g {
			if !seen[p.ID] {
				seen[p.ID] = true
				ids = append(ids, p.ID)
			}
		}
	}
	return ids
}

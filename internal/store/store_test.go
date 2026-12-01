package store

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"contentapproval/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenEmpty(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("OpenEmpty: %v", err)
	}
	return st
}

func createArticle(t *testing.T, st *Store, title string, texts ...string) *model.Article {
	t.Helper()
	ps := make([]model.Paragraph, 0, len(texts))
	for _, tx := range texts {
		ps = append(ps, model.Paragraph{Text: tx})
	}
	a, err := st.Create(CreateInput{Title: title, Owner: "林岚", Paragraphs: ps})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return a
}

func mustGet(t *testing.T, st *Store, id string) *model.Article {
	t.Helper()
	a, err := st.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return a
}

// 退回 -> 段落锚点意见 -> 正文继续修改 -> 重新提交：旧版本与锚点均不丢失。
func TestReturnAnchorEditResubmitPreservesHistory(t *testing.T) {
	st := newTestStore(t)
	a := createArticle(t, st, "一刻钟生活圈", "第一段：买菜难。", "第二段：案例待补充。")
	p1, p2 := a.Paragraphs[0].ID, a.Paragraphs[1].ID

	sub, conflict, err := st.SaveContent(a.ID, ContentInput{
		Title: "一刻钟生活圈（改）",
		Paragraphs: []model.Paragraph{
			{ID: p1, Text: "第一段：居民反映买菜难、修鞋难。"},
			{ID: p2, Text: "第二段：已有杭州案例，更多数据待补充。"},
		},
		BaseRevision: a.Revision, Author: "林岚", Note: "提交前润色",
	}, true)
	if err != nil || conflict != nil {
		t.Fatalf("Submit failed: err=%v conflict=%v", err, conflict)
	}
	if sub.VersionNo != 2 || sub.Status != model.StatusSubmitted {
		t.Fatalf("unexpected submit state: v%d %s", sub.VersionNo, sub.Status)
	}
	if _, ok := sub.Analyses["2"]; !ok {
		t.Fatal("提交后应生成 v2 的 Mock 分析")
	}
	if len(sub.Analyses["2"].Issues) == 0 {
		t.Fatal("v2 正文含“待补充”占位，Mock 应检出问题位置")
	}

	review, conflict, err := st.AddReview(a.ID, ReviewInput{
		Action: model.ActionReturn, Reviewer: "周明", Comment: "请补充数据",
		BaseRevision: sub.Revision,
		Anchors:      []model.Anchor{{ParagraphID: p1, Quote: "买菜难、修鞋难", Note: "补样本量"}},
	})
	if err != nil || conflict != nil {
		t.Fatalf("AddReview failed: err=%v conflict=%v", err, conflict)
	}
	if review.VersionNo != 2 || review.Revision != 3 {
		t.Fatalf("review 应基于 v2/r3，实际 v%d/r%d", review.VersionNo, review.Revision)
	}

	cur := mustGet(t, st, a.ID)
	saved, conflict, err := st.SaveContent(a.ID, ContentInput{
		Title: cur.Title,
		Paragraphs: []model.Paragraph{
			{ID: p1, Text: "第一段：调研发现居民买菜难、修鞋难的反映仍然存在（已补 12 个社区样本）。"},
			{ID: p2, Text: "第二段：杭州案例日均服务 300 人次。"},
		},
		BaseRevision: cur.Revision, Author: "林岚", Note: "按退回意见修改",
	}, false)
	if err != nil || conflict != nil {
		t.Fatalf("post-return save failed: err=%v conflict=%v", err, conflict)
	}

	resub, conflict, err := st.SaveContent(a.ID, ContentInput{
		Title: saved.Title,
		Paragraphs: []model.Paragraph{
			{ID: p1, Text: "第一段：调研发现居民买菜难、修鞋难的反映仍然存在（已补 12 个社区样本，覆盖率 82%）。"},
			{ID: p2, Text: "第二段：杭州案例日均服务 300 人次，成都新增点位 47 个。"},
		},
		BaseRevision: saved.Revision, Author: "林岚",
	}, true)
	if err != nil || conflict != nil {
		t.Fatalf("resubmit failed: err=%v conflict=%v", err, conflict)
	}
	if resub.Status != model.StatusSubmitted || resub.VersionNo != 4 {
		t.Fatalf("重新提交后应为 submitted v4，实际 %s v%d", resub.Status, resub.VersionNo)
	}

	got := mustGet(t, st, a.ID)
	if len(got.Versions) != 4 {
		t.Fatalf("应保留 4 个版本，实际 %d", len(got.Versions))
	}
	if got.Versions[0].Title != "一刻钟生活圈" || got.Versions[0].Kind != model.VersionCreate {
		t.Fatal("v1 旧版本快照必须原样保留")
	}
	if len(got.Reviews) != 1 || got.Reviews[0].Action != model.ActionReturn {
		t.Fatal("退回意见必须保留")
	}
	an := got.Reviews[0].Anchors[0]
	if an.ParagraphID != p1 || an.Quote != "买菜难、修鞋难" {
		t.Fatalf("历史锚点应仍定位到 p1 与引文，实际 %+v", an)
	}
	analysis := got.Analyses["4"]
	if len(analysis.ChangeList) == 0 {
		t.Fatalf("v4 分析应含修改清单: %+v", analysis)
	}
}

// 审阅意见先写入、编辑后保存：旧基线保存应得到字段级冲突，且合并后意见不被覆盖。
func TestArticleSaveConflictAfterReview(t *testing.T) {
	st := newTestStore(t)
	a := createArticle(t, st, "冲突文章", "基线正文内容")
	pid := a.Paragraphs[0].ID
	sub, _, err := st.SaveContent(a.ID, ContentInput{
		Title: a.Title, Paragraphs: a.Paragraphs, BaseRevision: a.Revision, Author: "林岚",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, c, err := st.AddReview(a.ID, ReviewInput{
		Action: model.ActionReturn, Comment: "审阅人先提交退回", Reviewer: "周明",
		BaseRevision: sub.Revision,
	}); err != nil || c != nil {
		t.Fatalf("review: err=%v conflict=%v", err, c)
	}

	cur := mustGet(t, st, a.ID)
	_, conflict, err := st.SaveContent(a.ID, ContentInput{
		Title:        cur.Title,
		Paragraphs:   []model.Paragraph{{ID: pid, Text: "编辑并发修改后的正文"}},
		BaseRevision: 2, Author: "林岚",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if conflict == nil {
		t.Fatal("基线 r2 已过期，应返回字段级冲突")
	}
	if conflict.CurrentRevision != 3 {
		t.Fatalf("当前修订应为 3，实际 %d", conflict.CurrentRevision)
	}
	var reviewsField *FieldConflict
	for i := range conflict.Fields {
		if conflict.Fields[i].Key == "reviews" {
			reviewsField = &conflict.Fields[i]
		}
	}
	if reviewsField == nil || reviewsField.ServerCount != 1 || len(reviewsField.ServerReviews) != 1 {
		t.Fatalf("冲突载荷必须包含新增审批意见字段: %+v", conflict.Fields)
	}

	saved, c2, err := st.SaveContent(a.ID, ContentInput{
		Title:        cur.Title,
		Paragraphs:   []model.Paragraph{{ID: pid, Text: "编辑并发修改后的正文"}},
		BaseRevision: conflict.CurrentRevision, Author: "林岚",
	}, false)
	if err != nil || c2 != nil {
		t.Fatalf("合并保存失败: err=%v conflict=%v", err, c2)
	}
	got := mustGet(t, st, a.ID)
	if len(got.Reviews) != 1 || got.Status != model.StatusReturned {
		t.Fatal("合并保存不得覆盖审批意见与状态")
	}
	if got.Paragraphs[0].Text != "编辑并发修改后的正文" || got.Revision != saved.Revision {
		t.Fatal("合并保存的正文未生效")
	}
}

// 编辑先改正文、审阅人用旧基线提交意见：冲突应逐段落显示服务器变更，重载后可提交。
func TestReviewConflictAfterArticleEdit(t *testing.T) {
	st := newTestStore(t)
	a := createArticle(t, st, "双向冲突", "原始段落")
	pid := a.Paragraphs[0].ID
	sub, _, err := st.SaveContent(a.ID, ContentInput{
		Title: a.Title, Paragraphs: a.Paragraphs, BaseRevision: a.Revision,
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	edited, _, err := st.SaveContent(a.ID, ContentInput{
		Title:        a.Title,
		Paragraphs:   []model.Paragraph{{ID: pid, Text: "编辑在审阅期间改写了段落，包含 TODO 占位"}},
		BaseRevision: sub.Revision, Author: "林岚",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if edited.VersionNo != 3 {
		t.Fatalf("编辑应生成 v3，实际 v%d", edited.VersionNo)
	}
	_, conflict, err := st.AddReview(a.ID, ReviewInput{
		Action: model.ActionApprove, Comment: "我看到的是旧版本", Reviewer: "周明",
		BaseRevision: sub.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if conflict == nil {
		t.Fatal("审阅提交应检测到正文并发变更")
	}
	var paraField *FieldConflict
	for i := range conflict.Fields {
		if conflict.Fields[i].Key == "paragraph:"+pid {
			paraField = &conflict.Fields[i]
		}
	}
	if paraField == nil || paraField.Change != "server" || paraField.Server == "" {
		t.Fatalf("应包含服务器段落变更字段: %+v", conflict.Fields)
	}

	review, c2, err := st.AddReview(a.ID, ReviewInput{
		Action: model.ActionReturn, Comment: "按最新 v3 退回", Reviewer: "周明",
		BaseRevision: edited.Revision,
	})
	if err != nil || c2 != nil {
		t.Fatalf("基于最新修订提交意见失败: err=%v c=%v", err, c2)
	}
	if review.VersionNo != 3 {
		t.Fatalf("意见应基于当前 v3，实际 v%d", review.VersionNo)
	}
}

func TestRollbackCreatesNewVersionAndKeepsHistory(t *testing.T) {
	st := newTestStore(t)
	a := createArticle(t, st, "原始标题", "原始正文")
	pid := a.Paragraphs[0].ID
	updated, _, err := st.SaveContent(a.ID, ContentInput{
		Title: "新标题", Paragraphs: []model.Paragraph{{ID: pid, Text: "新正文"}},
		BaseRevision: a.Revision, Author: "林岚",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	rb, conflict, err := st.Rollback(a.ID, 1, updated.Revision, "林岚", "")
	if err != nil || conflict != nil {
		t.Fatalf("rollback: err=%v conflict=%v", err, conflict)
	}
	if rb.VersionNo != 3 || rb.Title != "原始标题" || rb.Status != model.StatusDraft {
		t.Fatalf("回退应生成 v3 且内容为 v1、状态草稿: v%d %s %s", rb.VersionNo, rb.Title, rb.Status)
	}
	if rb.Versions[len(rb.Versions)-1].BasedOn != 1 || rb.Versions[len(rb.Versions)-1].Kind != model.VersionRollback {
		t.Fatal("回退版本应记录 BasedOn=1 与 rollback 类型")
	}
	if len(rb.Versions) != 3 || rb.Versions[1].Title != "新标题" {
		t.Fatal("历史版本必须保留，包括被回退的 v2")
	}

	_, conflict, err = st.Rollback(a.ID, 1, 1, "林岚", "")
	if err != nil || conflict == nil {
		t.Fatalf("过期基线回退应返回冲突: err=%v conflict=%v", err, conflict)
	}
}

func TestConcurrentCreatesAndPersistenceReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	st, err := OpenEmpty(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = st.Create(CreateInput{Title: fmt.Sprintf("并发文章 %d", i), Owner: "g"})
		}(i)
	}
	wg.Wait()
	if got := len(st.List()); got != 20 {
		t.Fatalf("应创建 20 篇，实际 %d", got)
	}
	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reloaded.List()); got != 20 {
		t.Fatalf("重载后应仍为 20 篇，实际 %d", got)
	}
}

func TestSeedDBHasAnchoredReturnFlow(t *testing.T) {
	st := newTestStore(t)
	st.db = SeedDB()
	if err := st.persistLocked(); err != nil {
		t.Fatal(err)
	}
	a := mustGet(t, st, "art-demo-001")
	if a.Status != model.StatusReturned || len(a.Reviews) != 1 {
		t.Fatalf("种子第一篇应为退回且 1 条意见: %s %d", a.Status, len(a.Reviews))
	}
	if len(a.Reviews[0].Anchors) != 2 {
		t.Fatal("种子退回意见应有 2 个段落锚点")
	}
	for _, an := range a.Reviews[0].Anchors {
		if a.Paragraphs == nil {
			t.Fatal("no paragraphs")
		}
		found := false
		for _, p := range a.Paragraphs {
			if p.ID == an.ParagraphID && (an.Quote == "" || contains(p.Text, an.Quote)) {
				found = true
			}
		}
		if !found {
			t.Fatalf("锚点 %s/%s 在当前正文中无法定位", an.ParagraphID, an.Quote)
		}
	}
	submitted := mustGet(t, st, "art-demo-002")
	if submitted.Status != model.StatusSubmitted || submitted.Analyses["3"].Model == "" {
		t.Fatal("种子第二篇应为待审阅且带 Mock 分析")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

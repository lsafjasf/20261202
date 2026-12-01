package service

import (
	"path/filepath"
	"testing"

	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

const sampleCSV = "商户,描述,金额\n星巴克,咖啡,38\n未知店,杂项,50\n京东,打印纸,800\n"

func newTestService(t *testing.T) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return New(st)
}

func importThree(t *testing.T, svc *Service) {
	t.Helper()
	if _, _, err := svc.Import("test.csv", []byte(sampleCSV)); err != nil {
		t.Fatal(err)
	}
}

func TestImportAndLowConfidence(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)
	st := svc.State()
	if len(st.Rows) != 3 {
		t.Fatalf("应有 3 行, got %d", len(st.Rows))
	}
	low := 0
	for _, row := range st.Rows {
		if row.LowConfidence(st.LowThresh) {
			low++
		}
	}
	if low != 1 {
		t.Fatalf("未知店兜底建议应为低置信度, got %d", low)
	}
}

func TestConfirmKeepsEvidenceAndUndoRestores(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)

	out, locked, err := svc.ConfirmRows(ConfirmRequest{RowIDs: []string{"row_0001"}})
	if err != nil || locked != 1 {
		t.Fatalf("确认失败: %v locked=%d", err, locked)
	}
	row := findRow(out.Rows, "row_0001")
	if row.Status != domain.StatusConfirmed || row.Evidence == nil {
		t.Fatal("确认后应有证据快照")
	}
	if len(row.Evidence.InputHash) != 64 || row.Evidence.ConfirmBatch == "" {
		t.Fatal("证据内容不完整")
	}
	batchID := row.Evidence.ConfirmBatch

	if _, err := svc.EditRow("row_0001", EditRequest{Category: "x"}); err != store.ErrLocked {
		t.Fatalf("锁定行必须拒绝编辑, got %v", err)
	}

	state2, restored, err := svc.UndoBatch(batchID)
	if err != nil || restored != 1 {
		t.Fatalf("撤销失败: %v restored=%d", err, restored)
	}
	row = findRow(state2.Rows, "row_0001")
	if row.Status != domain.StatusPending || row.Evidence != nil {
		t.Fatal("撤销后应恢复待确认且清除证据")
	}
}

func TestRuleChangeRecomputesOnlyUnlocked(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)

	out, _, err := svc.ConfirmRows(ConfirmRequest{RowIDs: []string{"row_0001"}})
	if err != nil {
		t.Fatal(err)
	}
	confirmed := findRow(out.Rows, "row_0001")
	lockedCategory := confirmed.Suggestion.Category
	lockedHash := confirmed.Evidence.InputHash

	rules := store.DefaultRules()
	rules.KeywordRules = append(rules.KeywordRules, domain.KeywordRule{
		Keyword: "杂项", Category: "新分类", Project: "新项目", Score: 0.99,
	})
	res, state2, err := svc.UpdateRules(rules)
	if err != nil {
		t.Fatal(err)
	}
	if res.RuleVersion != "v2" || res.SkippedLock != 1 || res.Recomputed != 2 || res.SkippedManual != 0 {
		t.Fatalf("重算统计错误: %+v", res)
	}

	stillLocked := findRow(state2.Rows, "row_0001")
	if stillLocked.Suggestion.Category != lockedCategory ||
		stillLocked.Evidence.InputHash != lockedHash ||
		stillLocked.Evidence.Snapshot.RuleVer != "v1" {
		t.Fatal("已确认行的分类与证据必须原样保留")
	}
	changed := findRow(state2.Rows, "row_0002")
	if changed.Suggestion.Category != "新分类" || changed.Suggestion.RuleVer != "v2" {
		t.Fatalf("未确认行应按新规则重算, got %+v", changed.Suggestion)
	}
	if len(changed.History) == 0 {
		t.Fatal("重算应保留历史建议")
	}
}

func TestSplitAndRefund(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)

	state1, err := svc.SplitRow(SplitRequest{
		RowID: "row_0003",
		Parts: []SplitPart{
			{Amount: 300, Category: "办公用品", Project: "行政", Reason: "纸张"},
			{Amount: 500, Category: "IT 费用", Project: "技术", Reason: "耗材"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent := findRow(state1.Rows, "row_0003")
	if parent.Status != domain.StatusSplit || len(parent.ChildIDs) != 2 {
		t.Fatalf("拆分父行状态错误: %+v", parent)
	}

	if _, err := svc.SplitRow(SplitRequest{RowID: "row_0003", Parts: []SplitPart{
		{Amount: 1, Category: "a", Project: "p"}, {Amount: 2, Category: "b", Project: "p"},
	}}); err == nil {
		t.Fatal("已拆分父行不应再次拆分")
	}

	state2, err := svc.AddRefund(RefundRequest{RowID: "row_0002", Amount: 50, Reason: "退货"})
	if err != nil {
		t.Fatal(err)
	}
	var refund *domain.Row
	for _, row := range state2.Rows {
		if row.TxnType == domain.TxnRefund {
			refund = row
		}
	}
	if refund == nil || refund.Amount != -50 || refund.RefundOfID != "row_0002" {
		t.Fatalf("退款行创建错误: %+v", refund)
	}
	origin := findRow(state2.Rows, "row_0002")
	if origin.Status != domain.StatusReversed {
		t.Fatal("未确认原始行应标记为已冲正")
	}
}

func TestSplitRejectsLockedAndBadTotal(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)
	if _, _, err := svc.ConfirmRows(ConfirmRequest{RowIDs: []string{"row_0001"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SplitRow(SplitRequest{RowID: "row_0001", Parts: []SplitPart{
		{Amount: 10, Category: "a", Project: "p"}, {Amount: 28, Category: "b", Project: "p"},
	}}); err != store.ErrLocked {
		t.Fatalf("锁定行禁止拆分, got %v", err)
	}
	if _, err := svc.SplitRow(SplitRequest{RowID: "row_0002", Parts: []SplitPart{
		{Amount: 10, Category: "a", Project: "p"}, {Amount: 999, Category: "b", Project: "p"},
	}}); err == nil {
		t.Fatal("拆分金额合计不一致必须报错")
	}
}

func TestReimportDeduplicates(t *testing.T) {
	svc := newTestService(t)
	importThree(t, svc)
	_, skipped, err := svc.Import("test.csv", []byte(sampleCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 3 || len(svc.State().Rows) != 3 {
		t.Fatalf("重复导入应全部去重: skipped=%v", skipped)
	}
}

func findRow(rows []*domain.Row, id string) *domain.Row {
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	return nil
}

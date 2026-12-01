package main

import (
	"testing"
)

// newSeededState 从内嵌种子初始化并重算，返回状态与 mock 模型。
func newSeededState(t *testing.T) (*State, *MockModel) {
	t.Helper()
	seed, err := LoadSeed()
	if err != nil {
		t.Fatalf("LoadSeed: %v", err)
	}
	st := seed.ToState()
	mock := NewMockModel()
	Reconcile(st, mock)
	return st, mock
}

func record(st *State, code string) *VarianceRecord {
	return st.Records[code]
}

func TestComputeRollupAlongHierarchy(t *testing.T) {
	st, _ := newSeededState(t)
	bv := activeBudget(st)
	roll := ComputeRollup(st.Accounts, bv.Amounts)

	// 差旅费父节点 = 国内 + 国际。
	if got, want := roll["660101"], 300000.0+120000.0; got != want {
		t.Errorf("660101 rollup = %v, want %v", got, want)
	}
	// 销售费用顶层 = 差旅父项 + 广告 + 招待。
	if got, want := roll["6601"], 420000.0+900000.0+150000.0; got != want {
		t.Errorf("6601 rollup = %v, want %v", got, want)
	}
	// 收入顶层 = 产品销售（华东+华南）+ 服务。
	if got, want := roll["6001"], 3000000.0+2200000.0+800000.0; got != want {
		t.Errorf("6001 rollup = %v, want %v", got, want)
	}
}

func TestSeedClassificationFindsLargeDeviations(t *testing.T) {
	st, _ := newSeededState(t)

	cases := []struct {
		code     string
		severity string
		flagged  bool
	}{
		{"60010101", SeverityHigh, true},   // 华东收入 -12%，影响 36 万
		{"66010101", SeverityHigh, true},   // 国内差旅 +32%
		{"660102", SeverityHigh, true},     // 广告 +30%
		{"660203", SeverityHigh, true},     // 咨询 +28.14%
		{"6601", SeverityHigh, true},       // 销售费用汇总影响 36 万
		{"640101", SeverityMedium, true},   // 材料 +15%
		{"60010102", SeverityMedium, true}, // 华南 +8% 但影响 17.6 万
		{"640102", SeverityNone, false},    // 人工 -5% 且影响 6 万
		{"660201", SeverityNone, false},    // 薪酬 +2.5%
		{"660301", SeverityNone, false},    // 利息 -5%
	}
	for _, tc := range cases {
		r := record(st, tc.code)
		if r == nil {
			t.Fatalf("缺少记录 %s", tc.code)
		}
		if r.Severity != tc.severity || r.Flagged != tc.flagged {
			t.Errorf("%s severity=%s flagged=%v, want %s/%v (budget=%v actual=%v rate=%.4f impact=%v)",
				tc.code, r.Severity, r.Flagged, tc.severity, tc.flagged,
				r.Budget, r.Actual, r.VarianceRate, r.Impact)
		}
	}

	sum := BuildSummary(st)
	if sum.Workflow.FlaggedTotal != 15 {
		t.Errorf("flagged total = %d, want 15", sum.Workflow.FlaggedTotal)
	}
	if sum.BySeverity[SeverityHigh].Count != 5 {
		t.Errorf("high count = %d, want 5", sum.BySeverity[SeverityHigh].Count)
	}
	if sum.BySeverity[SeverityMedium].Count != 10 {
		t.Errorf("medium count = %d, want 10", sum.BySeverity[SeverityMedium].Count)
	}
}

func TestMockModelProducesCausesAndChecks(t *testing.T) {
	st, mock := newSeededState(t)
	r := record(st, "660102")
	if r.Analysis == nil {
		t.Fatal("大额记录应在首次重算时生成 mock 分析")
	}
	if r.Analysis.Provider != "local-mock" || r.Analysis.Model == "" {
		t.Errorf("模型元信息异常: %+v", r.Analysis)
	}
	if len(r.Analysis.Causes) < 2 || len(r.Analysis.Checks) < 3 {
		t.Errorf("原因/核实事项数量不足: causes=%d checks=%d", len(r.Analysis.Causes), len(r.Analysis.Checks))
	}
	// 确定性：同样输入两次输出一致。
	again := mock.Analyze(AnalysisInput{Account: st.AccountsByCode("660102"), Budget: r.Budget, Actual: r.Actual, Variance: r.Variance, VarianceRate: r.VarianceRate, Impact: r.Impact, Unfavorable: r.Unfavorable})
	if len(again.Causes) != len(r.Analysis.Causes) {
		t.Errorf("mock 输出不确定: %d vs %d", len(again.Causes), len(r.Analysis.Causes))
	}
}

// AccountsByCode 测试辅助（避免在测试里直接建索引）。
func (st *State) AccountsByCode(code string) Account {
	for _, a := range st.Accounts {
		if a.Code == code {
			return a
		}
	}
	return Account{}
}

func TestCompleteUpdatesSummaryAndKeepsConfirmation(t *testing.T) {
	st, _ := newSeededState(t)

	if _, _, err := CompleteRecord(st, "660203", "王财务"); err != nil {
		t.Fatal(err)
	}
	sum := BuildSummary(st)
	if sum.Workflow.Completed != 1 || sum.Workflow.Open != 14 {
		t.Errorf("完成后队列计数异常: %+v", sum.Workflow)
	}
	if got := sum.Workflow.CompletionRate; got != 1.0/15.0 {
		t.Errorf("completionRate = %v, want %v", got, 1.0/15.0)
	}
	r := record(st, "660203")
	if r.Status != StatusCompleted || r.LastConfirmation == nil {
		t.Fatal("完成后状态 / 确认快照缺失")
	}
	c := r.LastConfirmation
	if c.Actor != "王财务" || c.BudgetVersionID != "BV-2026Q4-V1" || c.ActualSnapshotID != "AS-202611-CLOSE" {
		t.Errorf("确认快照依据异常: %+v", c)
	}
	if c.Impact != r.Impact || c.Budget != r.Budget || c.Actual != r.Actual {
		t.Errorf("确认快照应冻结当时数值: conf=%+v rec=%+v", c, r)
	}
}

func TestBudgetVersionSwitchRecomputesAndPreservesArtifacts(t *testing.T) {
	st, mock := newSeededState(t)

	// 财务先写说明并完成 660203；再完成 60010101（无说明）。
	if _, err := SaveNote(st, "660203", "王财务", "咨询费超支来自数字化项目追加人天。"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CompleteRecord(st, "660203", "王财务"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CompleteRecord(st, "60010101", "李会计"); err != nil {
		t.Fatal(err)
	}
	oldConf660203 := *record(st, "660203").LastConfirmation
	oldConf600 := *record(st, "60010101").LastConfirmation

	// 预算版本切换到 V2 并重算。
	st.ActiveBudgetVersionID = "BV-2026Q4-V2"
	rep := Reconcile(st, mock)

	if len(rep.StaleNotes) != 1 || rep.StaleNotes[0] != "660203" {
		t.Errorf("过期说明列表异常: %+v", rep.StaleNotes)
	}
	if len(rep.Reopened) != 2 {
		t.Errorf("已完成但依据变化的记录应重新打开 2 条, got %v", rep.Reopened)
	}

	r := record(st, "660203")
	if r.Note != "咨询费超支来自数字化项目追加人天。" {
		t.Errorf("人工说明被覆盖: %q", r.Note)
	}
	if !r.NoteStale || r.NoteStaleReason == "" {
		t.Errorf("人工说明应标记过期并给出原因: stale=%v reason=%q", r.NoteStale, r.NoteStaleReason)
	}
	if r.Status != StatusOpen {
		t.Errorf("依据变化后完成状态应回到 open, got %s", r.Status)
	}
	if r.LastConfirmation == nil || *r.LastConfirmation != oldConf660203 {
		t.Errorf("上次确认结果必须原样保留")
	}
	if len(r.Confirmations) != 1 {
		t.Errorf("确认历史应保留 1 条, got %d", len(r.Confirmations))
	}
	// V2 下咨询费预算上调后该科目不再大额。
	if r.Flagged || r.Severity != SeverityNone {
		t.Errorf("V2 下 660203 应不再大额: flagged=%v severity=%s", r.Flagged, r.Severity)
	}

	r600 := record(st, "60010101")
	if r600.Status != StatusOpen {
		t.Errorf("60010101 应回到 open")
	}
	if r600.LastConfirmation == nil || *r600.LastConfirmation != oldConf600 {
		t.Errorf("60010101 上次确认结果必须保留")
	}
	if r600.Budget != 2850000 || r600.Impact != 210000 {
		t.Errorf("V2 重算数值错误: budget=%v impact=%v", r600.Budget, r600.Impact)
	}

	sum := BuildSummary(st)
	if sum.Workflow.NoteStale != 1 || sum.Workflow.NoteEdited != 1 {
		t.Errorf("保留统计异常: %+v", sum.Workflow)
	}
	if sum.Workflow.LastConfirmed != 2 || sum.Workflow.ConfirmationStale != 2 {
		t.Errorf("确认保留 / 过期统计异常: %+v", sum.Workflow)
	}
	if sum.Workflow.FlaggedTotal != 11 {
		t.Errorf("V2 下大额科目应为 11, got %d", sum.Workflow.FlaggedTotal)
	}

	// 财务重新保存说明后过期标记清除（按新依据重新确认说明）。
	if _, err := SaveNote(st, "660203", "王财务", "已按调整版预算复核：差异收窄，仍需核实里程碑。"); err != nil {
		t.Fatal(err)
	}
	if record(st, "660203").NoteStale {
		t.Error("重新保存说明后应清除过期标记")
	}
}

func TestActualRefreshAndRollbackRecompute(t *testing.T) {
	st, mock := newSeededState(t)
	if _, err := SaveNote(st, "660102", "赵经理", "广告超支因双11投放加码。"); err != nil {
		t.Fatal(err)
	}

	// 模拟回刷批次 A。
	batch := st.RefreshBatches[0]
	active := activeActual(st)
	amounts := map[string]float64{}
	for k, v := range active.Amounts {
		amounts[k] = v
	}
	for k, v := range batch.Patches {
		amounts[k] = v
	}
	snap := ActualSnapshot{ID: "AS-REFRESH-01", Name: batch.Name, Source: "ERP 回刷", Amounts: amounts}
	st.ActualSnapshots = append(st.ActualSnapshots, snap)
	st.ActualStack = append(st.ActualStack, snap.ID)
	st.ActiveActualSnapshotID = snap.ID
	st.RefreshSeq = 1
	rep := Reconcile(st, mock)

	r := record(st, "660102")
	if r.Actual != 1245000 {
		t.Errorf("回刷后广告实际应为 1245000, got %v", r.Actual)
	}
	if !r.NoteStale || r.Note != "广告超支因双11投放加码。" {
		t.Errorf("回刷后人工说明应保留并标过期: stale=%v note=%q", r.NoteStale, r.Note)
	}
	if len(rep.StaleNotes) != 1 || rep.StaleNotes[0] != "660102" {
		t.Errorf("回刷过期说明报告异常: %v", rep.StaleNotes)
	}

	// 回滚到结账快照并重算，说明依旧保留、再次标过期。
	st.ActualStack = st.ActualStack[:len(st.ActualStack)-1]
	st.ActiveActualSnapshotID = st.ActualStack[len(st.ActualStack)-1]
	Reconcile(st, mock)
	r = record(st, "660102")
	if r.Actual != 1170000 {
		t.Errorf("回滚后广告实际应恢复 1170000, got %v", r.Actual)
	}
	if !r.NoteStale {
		t.Error("回滚导致依据再次变化，说明应仍标记过期")
	}
	if r.Note != "广告超支因双11投放加码。" {
		t.Error("回滚后人工说明丢失")
	}
}

func TestFilterRecords(t *testing.T) {
	st, _ := newSeededState(t)
	if _, err := SaveNote(st, "660203", "x", "数字化项目咨询费"); err != nil {
		t.Fatal(err)
	}
	all := SortedRecords(st)

	if got := FilterRecords(all, RecordFilter{Scope: "flagged"}); len(got) != 15 {
		t.Errorf("默认大额筛选 = %d, want 15", len(got))
	}
	if got := FilterRecords(all, RecordFilter{Scope: "all"}); len(got) != 20 {
		t.Errorf("全部科目 = %d, want 20", len(got))
	}
	if got := FilterRecords(all, RecordFilter{Scope: "flagged", Severity: SeverityHigh}); len(got) != 5 {
		t.Errorf("高风险筛选 = %d, want 5", len(got))
	}
	if got := FilterRecords(all, RecordFilter{Scope: "all", Query: "咨询"}); len(got) != 1 {
		t.Errorf("关键字咨询 = %d, want 1", len(got))
	}
	if got := FilterRecords(all, RecordFilter{Scope: "all", NoteStale: true}); len(got) != 0 {
		t.Errorf("初始无过期说明, got %d", len(got))
	}
}

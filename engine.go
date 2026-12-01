package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Analyzer 是差异分析模型接口；生产可替换为真实模型网关，
// 当前由本地确定性 MockModel 实现。
type Analyzer interface {
	Analyze(in AnalysisInput) *ModelOutput
	Info() ModelInfo
}

// ModelInfo 描述当前接入的模型。
type ModelInfo struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Mode     string `json:"mode"`
}

// AnalysisInput 传给模型的差异上下文。
type AnalysisInput struct {
	Account            Account
	Budget             float64
	Actual             float64
	Variance           float64
	VarianceRate       float64
	Impact             float64
	Unfavorable        bool
	BudgetVersionName  string
	ActualSnapshotName string
}

// RecomputeReport 描述一次重算的影响范围。
type RecomputeReport struct {
	RecomputedAt       time.Time `json:"recomputedAt"`
	BudgetVersionID    string    `json:"budgetVersionId"`
	BudgetVersionName  string    `json:"budgetVersionName"`
	ActualSnapshotID   string    `json:"actualSnapshotId"`
	ActualSnapshotName string    `json:"actualSnapshotName"`
	TotalAccounts      int       `json:"totalAccounts"`
	FlaggedAccounts    int       `json:"flaggedAccounts"`
	Created            []string  `json:"created"`
	Changed            []string  `json:"changed"`
	StaleNotes         []string  `json:"staleNotes"`
	Reopened           []string  `json:"reopened"`
}

// BasisRef 是汇总中的当前依据引用。
type BasisRef struct {
	BudgetVersionID    string `json:"budgetVersionId"`
	BudgetVersionName  string `json:"budgetVersionName"`
	BudgetPeriod       string `json:"budgetPeriod"`
	ActualSnapshotID   string `json:"actualSnapshotId"`
	ActualSnapshotName string `json:"actualSnapshotName"`
	ActualSource       string `json:"actualSource"`
}

// AmountTotals 是顶层科目汇总金额。
type AmountTotals struct {
	Budget   float64 `json:"budget"`
	Actual   float64 `json:"actual"`
	Variance float64 `json:"variance"`
	Impact   float64 `json:"impact"`
}

// SeverityStat 按等级统计科目数与影响金额。
type SeverityStat struct {
	Count       int     `json:"count"`
	Impact      float64 `json:"impact"`
	Unfavorable int     `json:"unfavorable"`
}

// WorkflowSummary 是处理进度与确认保留情况。
type WorkflowSummary struct {
	FlaggedTotal    int     `json:"flaggedTotal"` // 当前达到大额偏差阈值的科目数
	Open            int     `json:"open"`         // 其中待处理
	Completed       int     `json:"completed"`    // 其中已完成
	CompletionRate  float64 `json:"completionRate"`
	CompletedImpact float64 `json:"completedImpact"` // 已完成记录的当前影响金额

	// 人工说明与上次确认的保留统计覆盖全部科目（含重算后不再大额的记录）。
	NoteEdited          int     `json:"noteEdited"`
	NoteStale           int     `json:"noteStale"`
	LastConfirmed       int     `json:"lastConfirmed"`
	LastConfirmedImpact float64 `json:"lastConfirmedImpact"`
	ConfirmationStale   int     `json:"confirmationStale"`
}

// Summary 是页面顶部的汇总数据，始终由当前记录派生，标记完成后即时同步。
type Summary struct {
	GeneratedAt   time.Time               `json:"generatedAt"`
	Basis         BasisRef                `json:"basis"`
	Totals        AmountTotals            `json:"totals"`
	FlaggedImpact float64                 `json:"flaggedImpact"`
	BySeverity    map[string]SeverityStat `json:"bySeverity"`
	Workflow      WorkflowSummary         `json:"workflow"`
	RecordsTotal  int                     `json:"recordsTotal"`
}

// ComputeRollup 沿科目层级把叶子金额向上汇总。
// 节点自身 Amounts[code] 若有值会与子节点汇总相加。
func ComputeRollup(accounts []Account, amounts map[string]float64) map[string]float64 {
	children := map[string][]string{}
	for _, a := range accounts {
		children[a.Parent] = append(children[a.Parent], a.Code)
	}
	values := map[string]float64{}
	var walk func(code string) float64
	walk = func(code string) float64 {
		if v, ok := values[code]; ok {
			return v
		}
		total := amounts[code]
		for _, child := range children[code] {
			total += walk(child)
		}
		values[code] = total
		return total
	}
	for _, a := range accounts {
		walk(a.Code)
	}
	return values
}

// AccountIndex 建立编码 -> 科目与排序索引。
func AccountIndex(accounts []Account) map[string]Account {
	idx := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		idx[a.Code] = a
	}
	return idx
}

// AccountPath 返回从顶层到该科目的中文层级路径。
func AccountPath(a Account, idx map[string]Account) string {
	parts := []string{a.Name}
	for cur := a.Parent; cur != ""; {
		parent, ok := idx[cur]
		if !ok {
			break
		}
		parts = append([]string{parent.Name}, parts...)
		cur = parent.Parent
	}
	return strings.Join(parts, " / ")
}

// AccountLevel 返回科目层级深度（顶层为 1）。
func AccountLevel(a Account, idx map[string]Account) int {
	level := 1
	for cur := a.Parent; cur != ""; {
		parent, ok := idx[cur]
		if !ok {
			break
		}
		level++
		cur = parent.Parent
	}
	return level
}

func isLeafAccount(a Account, accounts []Account) bool {
	for _, c := range accounts {
		if c.Parent == a.Code {
			return false
		}
	}
	return true
}

// Classify 计算单个科目的差异与偏差等级。
func Classify(a Account, budget, actual float64, th Threshold) (variance, rate, impact float64, unfavorable, flagged bool, severity string) {
	variance = actual - budget
	if budget != 0 {
		rate = variance / budget
	}
	impact = math.Abs(variance)
	switch a.Kind {
	case KindRevenue:
		unfavorable = variance < 0
	default: // expense 及其他成本费用类
		unfavorable = variance > 0
	}
	flagged = math.Abs(rate) >= th.flagRate() || impact >= th.FlagAmount
	switch {
	case !flagged:
		severity = SeverityNone
	case math.Abs(rate) >= th.highRate() || impact >= th.HighAmount:
		severity = SeverityHigh
	default:
		severity = SeverityMedium
	}
	return
}

func basisSignature(budgetID, actualID string, budget, actual float64) string {
	return fmt.Sprintf("%s|%s|%.2f|%.2f", budgetID, actualID, budget, actual)
}

func activeBudget(st *State) *BudgetVersion {
	for i := range st.BudgetVersions {
		if st.BudgetVersions[i].ID == st.ActiveBudgetVersionID {
			return &st.BudgetVersions[i]
		}
	}
	if len(st.BudgetVersions) > 0 {
		return &st.BudgetVersions[0]
	}
	return nil
}

func activeActual(st *State) *ActualSnapshot {
	for i := range st.ActualSnapshots {
		if st.ActualSnapshots[i].ID == st.ActiveActualSnapshotID {
			return &st.ActualSnapshots[i]
		}
	}
	if len(st.ActualSnapshots) > 0 {
		return &st.ActualSnapshots[len(st.ActualSnapshots)-1]
	}
	return nil
}

func budgetName(st *State, id string) string {
	for _, b := range st.BudgetVersions {
		if b.ID == id {
			return b.Name
		}
	}
	return id
}

func actualName(st *State, id string) string {
	for _, a := range st.ActualSnapshots {
		if a.ID == id {
			return a.Name
		}
	}
	return id
}

// Reconcile 按当前预算版本与实际快照沿科目层级重算全部差异记录。
// 关键语义：
//   - 数值 / 等级 / 模型建议按新依据重算；
//   - 人工说明 Note 原样保留，依据签名变化时置 NoteStale；
//   - LastConfirmation 与 Confirmations 原样保留（上次确认结果）；
//   - 已完成但依据已变化的记录回到 open，等待财务基于新依据重新确认。
func Reconcile(st *State, model Analyzer) *RecomputeReport {
	bv := activeBudget(st)
	as := activeActual(st)
	idx := AccountIndex(st.Accounts)

	var budgetAmounts, actualAmounts map[string]float64
	bvID, bvName := "", "（无预算版本）"
	asID, asName := "", "（无实际快照）"
	if bv != nil {
		budgetAmounts = bv.Amounts
		bvID, bvName = bv.ID, bv.Name
	}
	if as != nil {
		actualAmounts = as.Amounts
		asID, asName = as.ID, as.Name
	}
	rollBudget := ComputeRollup(st.Accounts, budgetAmounts)
	rollActual := ComputeRollup(st.Accounts, actualAmounts)

	rep := &RecomputeReport{
		RecomputedAt:       time.Now(),
		BudgetVersionID:    bvID,
		BudgetVersionName:  bvName,
		ActualSnapshotID:   asID,
		ActualSnapshotName: asName,
		TotalAccounts:      len(st.Accounts),
		Created:            []string{},
		Changed:            []string{},
		StaleNotes:         []string{},
		Reopened:           []string{},
	}

	now := time.Now()
	next := make(map[string]*VarianceRecord, len(st.Accounts))
	for _, acc := range st.Accounts {
		budget := rollBudget[acc.Code]
		actual := rollActual[acc.Code]
		variance, rate, impact, unfavorable, flagged, severity := Classify(acc, budget, actual, st.Threshold)
		sig := basisSignature(bvID, asID, budget, actual)
		path := AccountPath(acc, idx)
		level := AccountLevel(acc, idx)
		leaf := isLeafAccount(acc, st.Accounts)

		old := st.Records[acc.Code]
		if old == nil {
			rec := &VarianceRecord{
				Code: acc.Code, Name: acc.Name, Path: path, Kind: acc.Kind,
				Level: level, IsLeaf: leaf,
				Budget: budget, Actual: actual, Variance: variance, VarianceRate: rate,
				Impact: impact, Unfavorable: unfavorable, Flagged: flagged, Severity: severity,
				BudgetVersionID: bvID, ActualSnapshotID: asID, BasisKey: sig,
				Status: StatusOpen, CreatedAt: now, UpdatedAt: now,
			}
			if flagged && model != nil {
				rec.Analysis = model.Analyze(AnalysisInput{
					Account: acc, Budget: budget, Actual: actual, Variance: variance,
					VarianceRate: rate, Impact: impact, Unfavorable: unfavorable,
					BudgetVersionName: bvName, ActualSnapshotName: asName,
				})
			}
			next[acc.Code] = rec
			rep.Created = append(rep.Created, acc.Code)
			if flagged {
				rep.FlaggedAccounts++
			}
			continue
		}

		oldBV, oldAS := old.BudgetVersionID, old.ActualSnapshotID
		basisChanged := old.BasisKey != sig

		// 保留人工产物与确认历史，只更新由依据决定的字段。
		old.Name = acc.Name
		old.Path = path
		old.Kind = acc.Kind
		old.Level = level
		old.IsLeaf = leaf
		old.Budget = budget
		old.Actual = actual
		old.Variance = variance
		old.VarianceRate = rate
		old.Impact = impact
		old.Unfavorable = unfavorable
		old.Flagged = flagged
		old.Severity = severity
		old.BudgetVersionID = bvID
		old.ActualSnapshotID = asID
		old.BasisKey = sig
		old.UpdatedAt = now

		if basisChanged {
			rep.Changed = append(rep.Changed, acc.Code)
			if old.Note != "" {
				old.NoteStale = true
				old.NoteStaleReason = describeBasisChange(st, oldBV, oldAS, bvID, asID)
				rep.StaleNotes = append(rep.StaleNotes, acc.Code)
			}
			if old.Status == StatusCompleted {
				old.Status = StatusOpen
				old.CompletedAt = nil
				old.CompletedBy = ""
				rep.Reopened = append(rep.Reopened, acc.Code)
			}
		}
		if flagged && (old.Analysis == nil || basisChanged) && model != nil {
			old.Analysis = model.Analyze(AnalysisInput{
				Account: acc, Budget: budget, Actual: actual, Variance: variance,
				VarianceRate: rate, Impact: impact, Unfavorable: unfavorable,
				BudgetVersionName: bvName, ActualSnapshotName: asName,
			})
		}
		if flagged {
			rep.FlaggedAccounts++
		}
		next[acc.Code] = old
	}
	st.Records = next
	return rep
}

func describeBasisChange(st *State, oldBV, oldAS, newBV, newAS string) string {
	var parts []string
	if oldBV != newBV {
		parts = append(parts, fmt.Sprintf("预算版本由「%s」变更为「%s」", budgetName(st, oldBV), budgetName(st, newBV)))
	}
	if oldAS != newAS {
		parts = append(parts, fmt.Sprintf("实际值由「%s」回刷为「%s」", actualName(st, oldAS), actualName(st, newAS)))
	}
	if len(parts) == 0 {
		parts = append(parts, "科目预算或实际数值已变化")
	}
	return strings.Join(parts, "；") + "，原人工说明所依据的数据已过期"
}

// SaveNote 保存财务人员编辑的人工原因说明；保存即视为按当前依据重新确认说明，清除过期标记。
func SaveNote(st *State, code, actor, note string) (*VarianceRecord, error) {
	rec := st.Records[code]
	if rec == nil {
		return nil, ErrNotFound
	}
	now := time.Now()
	rec.Note = note
	rec.NoteEditor = actor
	rec.NoteUpdatedAt = &now
	rec.NoteStale = false
	rec.NoteStaleReason = ""
	rec.UpdatedAt = now
	return rec, nil
}

// CompleteRecord 将记录标记完成，并冻结“上次确认结果”快照。
func CompleteRecord(st *State, code, actor string) (*VarianceRecord, *Confirmation, error) {
	rec := st.Records[code]
	if rec == nil {
		return nil, nil, ErrNotFound
	}
	now := time.Now()
	conf := Confirmation{
		ID:                 newID("cfm"),
		Actor:              actor,
		ConfirmedAt:        now,
		Action:             StatusCompleted,
		BudgetVersionID:    rec.BudgetVersionID,
		BudgetVersionName:  budgetName(st, rec.BudgetVersionID),
		ActualSnapshotID:   rec.ActualSnapshotID,
		ActualSnapshotName: actualName(st, rec.ActualSnapshotID),
		Budget:             rec.Budget,
		Actual:             rec.Actual,
		Variance:           rec.Variance,
		VarianceRate:       rec.VarianceRate,
		Impact:             rec.Impact,
		Note:               rec.Note,
	}
	rec.LastConfirmation = &conf
	rec.Confirmations = append(rec.Confirmations, conf)
	rec.Status = StatusCompleted
	rec.CompletedBy = actor
	rec.CompletedAt = &now
	// 完成动作代表财务已基于当前依据核对说明，过期标记同步清除。
	rec.NoteStale = false
	rec.NoteStaleReason = ""
	rec.UpdatedAt = now
	return rec, &conf, nil
}

// ReopenRecord 把已完成记录重新打开；历史确认结果保留。
func ReopenRecord(st *State, code string) (*VarianceRecord, error) {
	rec := st.Records[code]
	if rec == nil {
		return nil, ErrNotFound
	}
	rec.Status = StatusOpen
	rec.CompletedAt = nil
	rec.CompletedBy = ""
	rec.UpdatedAt = time.Now()
	return rec, nil
}

// RegenerateAnalysis 调用本地 mock 模型重新生成可能原因与待核实事项。
func RegenerateAnalysis(st *State, code string, model Analyzer) (*VarianceRecord, error) {
	rec := st.Records[code]
	if rec == nil {
		return nil, ErrNotFound
	}
	idx := AccountIndex(st.Accounts)
	acc := idx[code]
	bv := activeBudget(st)
	as := activeActual(st)
	bvName, asName := "", ""
	if bv != nil {
		bvName = bv.Name
	}
	if as != nil {
		asName = as.Name
	}
	rec.Analysis = model.Analyze(AnalysisInput{
		Account: acc, Budget: rec.Budget, Actual: rec.Actual,
		Variance: rec.Variance, VarianceRate: rec.VarianceRate, Impact: rec.Impact,
		Unfavorable: rec.Unfavorable, BudgetVersionName: bvName, ActualSnapshotName: asName,
	})
	rec.UpdatedAt = time.Now()
	return rec, nil
}

// BuildSummary 从记录派生汇总；标记完成 / 重算后调用即得到最新汇总。
func BuildSummary(st *State) Summary {
	bv := activeBudget(st)
	as := activeActual(st)
	sum := Summary{
		GeneratedAt:  time.Now(),
		BySeverity:   map[string]SeverityStat{},
		RecordsTotal: len(st.Records),
	}
	if bv != nil {
		sum.Basis.BudgetVersionID = bv.ID
		sum.Basis.BudgetVersionName = bv.Name
		sum.Basis.BudgetPeriod = bv.Period
	}
	if as != nil {
		sum.Basis.ActualSnapshotID = as.ID
		sum.Basis.ActualSnapshotName = as.Name
		sum.Basis.ActualSource = as.Source
	}

	topLevel := map[string]bool{}
	for _, a := range st.Accounts {
		if a.Parent == "" {
			topLevel[a.Code] = true
		}
	}
	for _, rec := range st.Records {
		if topLevel[rec.Code] {
			sum.Totals.Budget += rec.Budget
			sum.Totals.Actual += rec.Actual
		}
		if rec.Note != "" {
			sum.Workflow.NoteEdited++
		}
		if rec.NoteStale {
			sum.Workflow.NoteStale++
		}
		if rec.LastConfirmation != nil {
			sum.Workflow.LastConfirmed++
			sum.Workflow.LastConfirmedImpact += rec.LastConfirmation.Impact
			if rec.LastConfirmation.BudgetVersionID != sum.Basis.BudgetVersionID ||
				rec.LastConfirmation.ActualSnapshotID != sum.Basis.ActualSnapshotID {
				sum.Workflow.ConfirmationStale++
			}
		}
		if !rec.Flagged {
			continue
		}
		sum.Workflow.FlaggedTotal++
		sum.FlaggedImpact += rec.Impact
		stat := sum.BySeverity[rec.Severity]
		stat.Count++
		stat.Impact += rec.Impact
		if rec.Unfavorable {
			stat.Unfavorable++
		}
		sum.BySeverity[rec.Severity] = stat

		switch rec.Status {
		case StatusCompleted:
			sum.Workflow.Completed++
			sum.Workflow.CompletedImpact += rec.Impact
		default:
			sum.Workflow.Open++
		}
	}
	sum.Totals.Variance = sum.Totals.Actual - sum.Totals.Budget
	sum.Totals.Impact = math.Abs(sum.Totals.Variance)
	if sum.Workflow.FlaggedTotal > 0 {
		sum.Workflow.CompletionRate = float64(sum.Workflow.Completed) / float64(sum.Workflow.FlaggedTotal)
	}
	return sum
}

// SortedRecords 按科目 Order（其次编码）返回记录切片。
func SortedRecords(st *State) []*VarianceRecord {
	order := map[string]int{}
	for _, a := range st.Accounts {
		order[a.Code] = a.Order
	}
	out := make([]*VarianceRecord, 0, len(st.Records))
	for _, r := range st.Records {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if order[out[i].Code] != order[out[j].Code] {
			return order[out[i].Code] < order[out[j].Code]
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// FilterRecords 按查询条件筛选记录（空条件不过滤）。
type RecordFilter struct {
	Query     string // 编码 / 名称 / 路径 / 说明关键字
	Status    string // open | completed
	Severity  string // high | medium | none
	Scope     string // flagged（默认）| all
	NoteStale bool
}

func FilterRecords(records []*VarianceRecord, f RecordFilter) []*VarianceRecord {
	q := strings.ToLower(strings.TrimSpace(f.Query))
	out := make([]*VarianceRecord, 0, len(records))
	for _, r := range records {
		if f.Scope != "all" && !r.Flagged {
			continue
		}
		if f.Status != "" && r.Status != f.Status {
			continue
		}
		if f.Severity != "" && r.Severity != f.Severity {
			continue
		}
		if f.NoteStale && !r.NoteStale {
			continue
		}
		if q != "" {
			hay := strings.ToLower(r.Code + " " + r.Name + " " + r.Path + " " + r.Note)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// AddAudit 追加一条操作日志（保留最近 50 条）。
func AddAudit(st *State, actor, action, target, detail string) {
	st.Audits = append(st.Audits, AuditEvent{
		ID: newID("aud"), At: time.Now(), Actor: actor,
		Action: action, Target: target, Detail: detail,
	})
	if len(st.Audits) > 50 {
		st.Audits = st.Audits[len(st.Audits)-50:]
	}
}

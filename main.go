package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// Bootstrap 是页面首屏所需的全部数据。
type Bootstrap struct {
	Accounts               []Account         `json:"accounts"`
	Threshold              Threshold         `json:"threshold"`
	BudgetVersions         []BudgetVersion   `json:"budgetVersions"`
	ActiveBudgetVersionID  string            `json:"activeBudgetVersionId"`
	ActualSnapshots        []ActualSnapshot  `json:"actualSnapshots"`
	ActiveActualSnapshotID string            `json:"activeActualSnapshotId"`
	ActualStack            []string          `json:"actualStack"`
	RefreshSeq             int               `json:"refreshSeq"`
	RefreshBatches         []RefreshBatch    `json:"refreshBatches"`
	Records                []*VarianceRecord `json:"records"`
	Summary                Summary           `json:"summary"`
	Model                  ModelInfo         `json:"model"`
	Audits                 []AuditEvent      `json:"audits"`
}

// Server 组合 JSON 存储与本地 mock 模型。
type Server struct {
	store *Store
	model Analyzer
}

func NewServer(dataDir string) (*Server, error) {
	store := NewStore(dataDir)
	st, err := store.Open()
	if err != nil {
		return nil, err
	}
	model := NewMockModel()
	if st == nil {
		seed, err := LoadSeed()
		if err != nil {
			return nil, err
		}
		state := seed.ToState()
		Reconcile(state, model)
		AddAudit(state, "system", "system.init", "", "首次启动：已按种子数据重算预算差异并生成 mock 分析")
		if err := store.Replace(state); err != nil {
			return nil, err
		}
		log.Printf("已初始化 %s/state.json", dataDir)
	}
	return &Server{store: store, model: model}, nil
}

// Handler 注册全部路由（Go 1.22+ 方法模式，Go 1.24 标准库）。
func (s *Server) Handler(staticDir string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/records", s.handleRecords)
	mux.HandleFunc("GET /api/records/{code}", s.handleRecord)
	mux.HandleFunc("PUT /api/records/{code}/note", s.handleSaveNote)
	mux.HandleFunc("POST /api/records/{code}/analyze", s.handleAnalyze)
	mux.HandleFunc("POST /api/records/{code}/complete", s.handleComplete)
	mux.HandleFunc("POST /api/records/{code}/reopen", s.handleReopen)
	mux.HandleFunc("POST /api/recompute", s.handleRecompute)

	mux.HandleFunc("POST /api/budget/activate", s.handleActivateBudgetAlias)
	mux.HandleFunc("POST /api/budget/versions/{id}/activate", s.handleActivateBudget)
	mux.HandleFunc("POST /api/actuals/refresh", s.handleActualRefresh)
	mux.HandleFunc("POST /api/actuals/rollback", s.handleActualRollback)
	mux.HandleFunc("POST /api/admin/reset", s.handleReset)

	mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))
	return logRequests(mux)
}

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	dataDir := flag.String("data", "data", "JSON 状态文件目录")
	staticDir := flag.String("static", "static", "原生前端静态文件目录")
	flag.Parse()

	srv, err := NewServer(*dataDir)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	h := srv.Handler(*staticDir)
	log.Printf("预算差异说明页面已启动: http://localhost%s （数据目录 %s）", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, h))
}

// ---- 响应辅助 ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrNoMoreBatches):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrBadRequest):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case err != nil && (strings.Contains(err.Error(), "无效") || strings.Contains(err.Error(), "缺少")):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decodeBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) {
			return fmt.Errorf("%w：请求体不是有效的 JSON", ErrBadRequest)
		}
		// 空 body（EOF）视为零值。
		if strings.Contains(err.Error(), "EOF") {
			return nil
		}
		return err
	}
	return nil
}

func actorFrom(r *http.Request, bodyActor string) string {
	actor := strings.TrimSpace(bodyActor)
	if actor == "" {
		actor = strings.TrimSpace(r.URL.Query().Get("actor"))
	}
	if actor == "" {
		return "财务专员"
	}
	return actor
}

func (s *Server) bootstrap() Bootstrap {
	st := s.store.Snapshot()
	return Bootstrap{
		Accounts:               st.Accounts,
		Threshold:              st.Threshold,
		BudgetVersions:         st.BudgetVersions,
		ActiveBudgetVersionID:  st.ActiveBudgetVersionID,
		ActualSnapshots:        st.ActualSnapshots,
		ActiveActualSnapshotID: st.ActiveActualSnapshotID,
		ActualStack:            st.ActualStack,
		RefreshSeq:             st.RefreshSeq,
		RefreshBatches:         st.RefreshBatches,
		Records:                SortedRecords(st),
		Summary:                BuildSummary(st),
		Model:                  s.model.Info(),
		Audits:                 st.Audits,
	}
}

// ---- 查询 ----

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.bootstrap())
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	st := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"summary": BuildSummary(st)})
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := RecordFilter{
		Query:     q.Get("q"),
		Status:    q.Get("status"),
		Severity:  q.Get("severity"),
		Scope:     q.Get("scope"),
		NoteStale: q.Get("noteStale") == "1" || q.Get("noteStale") == "true",
	}
	if filter.Scope == "" {
		filter.Scope = "flagged"
	}
	st := s.store.Snapshot()
	all := SortedRecords(st)
	records := FilterRecords(all, filter)
	writeJSON(w, http.StatusOK, map[string]any{
		"records": records,
		"count":   len(records),
		"total":   len(all),
		"summary": BuildSummary(st),
	})
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	st := s.store.Snapshot()
	rec := st.Records[code]
	if rec == nil {
		writeAPIError(w, ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"record": rec, "summary": BuildSummary(st)})
}

// ---- 记录操作 ----

type noteReq struct {
	Note  string `json:"note"`
	Actor string `json:"actor"`
}

func (s *Server) handleSaveNote(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req noteReq
	if err := decodeBody(r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	actor := actorFrom(r, req.Actor)
	st, err := s.store.Mutate(func(st *State) error {
		if _, err := SaveNote(st, code, actor, req.Note); err != nil {
			return err
		}
		AddAudit(st, actor, "note.save", code, "保存人工原因说明（"+itoa(noteLen(req.Note))+" 字）")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"record":  st.Records[code],
		"summary": BuildSummary(st),
	})
}

type actorReq struct {
	Actor string `json:"actor"`
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	st, err := s.store.Mutate(func(st *State) error {
		rec, err := RegenerateAnalysis(st, code, s.model)
		if err != nil {
			return err
		}
		AddAudit(st, "model", "analysis.generate", code, "本地 mock 模型重新生成可能原因与待核实事项")
		_ = rec
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"record": st.Records[code], "summary": BuildSummary(st)})
}

func (s *Server) handleComplete(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req actorReq
	_ = decodeBody(r, &req)
	actor := actorFrom(r, req.Actor)
	var conf *Confirmation
	st, err := s.store.Mutate(func(st *State) error {
		rec, c, err := CompleteRecord(st, code, actor)
		if err != nil {
			return err
		}
		conf = c
		AddAudit(st, actor, "record.complete", code,
			"标记完成：影响金额 ¥"+formatInt(rec.Impact)+"，已冻结上次确认结果")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"record":       st.Records[code],
		"confirmation": conf,
		"summary":      BuildSummary(st),
	})
}

func (s *Server) handleReopen(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req actorReq
	_ = decodeBody(r, &req)
	actor := actorFrom(r, req.Actor)
	st, err := s.store.Mutate(func(st *State) error {
		if _, err := ReopenRecord(st, code); err != nil {
			return err
		}
		AddAudit(st, actor, "record.reopen", code, "重新打开记录（历史确认结果保留）")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"record": st.Records[code], "summary": BuildSummary(st)})
}

// ---- 重算与依据版本变化 ----

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	var req actorReq
	_ = decodeBody(r, &req)
	actor := actorFrom(r, req.Actor)
	var rep *RecomputeReport
	st, err := s.store.Mutate(func(st *State) error {
		rep = Reconcile(st, s.model)
		AddAudit(st, actor, "variance.recompute", "",
			"手动重算：变更科目 "+itoa(len(rep.Changed))+"，过期说明 "+itoa(len(rep.StaleNotes)))
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "summary": BuildSummary(st), "records": SortedRecords(st)})
}

type budgetActivateReq struct {
	VersionID string `json:"versionId"`
	Actor     string `json:"actor"`
}

func (s *Server) handleActivateBudgetAlias(w http.ResponseWriter, r *http.Request) {
	var req budgetActivateReq
	if err := decodeBody(r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	s.activateBudget(w, r, req.VersionID, req.Actor)
}

func (s *Server) handleActivateBudget(w http.ResponseWriter, r *http.Request) {
	var req budgetActivateReq
	_ = decodeBody(r, &req)
	s.activateBudget(w, r, r.PathValue("id"), req.Actor)
}

func (s *Server) activateBudget(w http.ResponseWriter, r *http.Request, versionID, bodyActor string) {
	actor := actorFrom(r, bodyActor)
	var rep *RecomputeReport
	st, err := s.store.Mutate(func(st *State) error {
		if findBudget(st, versionID) == nil {
			return ErrNotFound
		}
		st.ActiveBudgetVersionID = versionID
		rep = Reconcile(st, s.model)
		AddAudit(st, actor, "budget.activate", versionID,
			"切换预算版本并重算差异；保留人工说明 "+itoa(len(rep.StaleNotes))+" 条并标记过期")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "summary": BuildSummary(st), "bootstrap": s.bootstrapFrom(st)})
}

func (s *Server) handleActualRefresh(w http.ResponseWriter, r *http.Request) {
	var req actorReq
	_ = decodeBody(r, &req)
	actor := actorFrom(r, req.Actor)
	var rep *RecomputeReport
	var snap *ActualSnapshot
	st, err := s.store.Mutate(func(st *State) error {
		if st.RefreshSeq >= len(st.RefreshBatches) {
			return ErrNoMoreBatches
		}
		batch := st.RefreshBatches[st.RefreshSeq]
		active := activeActual(st)
		amounts := map[string]float64{}
		if active != nil {
			for k, v := range active.Amounts {
				amounts[k] = v
			}
		}
		for code, val := range batch.Patches {
			amounts[code] = val
		}
		snap = &ActualSnapshot{
			ID:        "AS-REFRESH-" + pad2(st.RefreshSeq+1),
			Name:      batch.Name,
			Source:    "ERP 回刷",
			Note:      batch.Note,
			CreatedAt: time.Now(),
			Amounts:   amounts,
		}
		st.ActualSnapshots = append(st.ActualSnapshots, *snap)
		st.ActualStack = append(st.ActualStack, snap.ID)
		st.ActiveActualSnapshotID = snap.ID
		st.RefreshSeq++
		rep = Reconcile(st, s.model)
		AddAudit(st, actor, "actual.refresh", snap.ID,
			"实际值回刷（"+batch.Name+"）后沿科目层级重算；过期人工说明 "+itoa(len(rep.StaleNotes))+" 条")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report": rep, "snapshot": snap,
		"summary": BuildSummary(st), "bootstrap": s.bootstrapFrom(st),
	})
}

func (s *Server) handleActualRollback(w http.ResponseWriter, r *http.Request) {
	var req actorReq
	_ = decodeBody(r, &req)
	actor := actorFrom(r, req.Actor)
	var rep *RecomputeReport
	st, err := s.store.Mutate(func(st *State) error {
		if len(st.ActualStack) < 2 {
			return fmt.Errorf("%w：没有可回滚的回刷快照（请先执行 ERP 回刷）", ErrBadRequest)
		}
		popped := st.ActualStack[len(st.ActualStack)-1]
		st.ActualStack = st.ActualStack[:len(st.ActualStack)-1]
		st.ActiveActualSnapshotID = st.ActualStack[len(st.ActualStack)-1]
		rep = Reconcile(st, s.model)
		AddAudit(st, actor, "actual.rollback", popped,
			"实际值回滚至 "+actualName(st, st.ActiveActualSnapshotID)+" 并重算；人工说明保留并标记依据过期")
		return nil
	})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "summary": BuildSummary(st), "bootstrap": s.bootstrapFrom(st)})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	st, rep, err := s.store.ResetFromSeed(s.model)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "bootstrap": s.bootstrapFrom(st)})
}

// bootstrapFrom 基于已持有的状态副本构造响应（用于 Mutate 返回值）。
func (s *Server) bootstrapFrom(st *State) Bootstrap {
	return Bootstrap{
		Accounts:               st.Accounts,
		Threshold:              st.Threshold,
		BudgetVersions:         st.BudgetVersions,
		ActiveBudgetVersionID:  st.ActiveBudgetVersionID,
		ActualSnapshots:        st.ActualSnapshots,
		ActiveActualSnapshotID: st.ActiveActualSnapshotID,
		ActualStack:            st.ActualStack,
		RefreshSeq:             st.RefreshSeq,
		RefreshBatches:         st.RefreshBatches,
		Records:                SortedRecords(st),
		Summary:                BuildSummary(st),
		Model:                  s.model.Info(),
		Audits:                 st.Audits,
	}
}

func findBudget(st *State, id string) *BudgetVersion {
	for i := range st.BudgetVersions {
		if st.BudgetVersions[i].ID == id {
			return &st.BudgetVersions[i]
		}
	}
	return nil
}

func noteLen(s string) int { return len([]rune(s)) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// 业务错误哨兵，用于映射 HTTP 状态码。
var (
	ErrNoMoreBatches = errors.New("所有 ERP 回刷批次均已应用，可先回滚或重置演示数据")
	ErrBadRequest    = errors.New("请求不合法")
)

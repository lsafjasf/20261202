package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store  *FileStore
	seq    int64
	mux    *http.ServeMux
	webDir string
}

func NewServer(store *FileStore, webDir string) *Server {
	s := &Server{store: store, webDir: webDir, seq: time.Now().UnixNano()}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/cases", s.handleList)
	mux.HandleFunc("POST /api/cases", s.handleCreate)
	mux.HandleFunc("GET /api/cases/{id}", s.handleGet)
	mux.HandleFunc("POST /api/cases/{id}/reanswer", s.handleReanswer)
	mux.HandleFunc("POST /api/cases/{id}/adopt", s.handleAdopt)
	mux.HandleFunc("POST /api/cases/{id}/finalize", s.handleFinalize)
	mux.HandleFunc("GET /api/scenarios", s.handleScenarios)
	mux.Handle("GET /", http.FileServer(http.Dir(webDir)))

	s.mux = mux
	return s
}

func (s *Server) Handler() http.Handler {
	return loggingMiddleware(s.mux)
}

type createRequest struct {
	Title    string `json:"title"`
	Scenario string `json:"scenario"`
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc := pickScenario(req.Scenario)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = sc.Name
	}

	s.seq++
	now := time.Now().UTC()
	c := &Case{
		ID:        fmt.Sprintf("C-%s-%d", now.Format("20060102"), s.seq%100000),
		Title:     title,
		Prompt:    sc.Prompt,
		Scenario:  req.Scenario,
		Status:    CasePending,
		CreatedAt: now,
		UpdatedAt: now,
		Primary:   []ModelResponse{callMockModel(sc, RolePrimary, 1)},
		Backup:    []ModelResponse{callMockModel(sc, RoleBackup, 1)},
	}
	c.Comparison = compareResponses(c.LatestPrimary(), c.LatestBackup(), nil)
	c.CostTotal = roundCost(c.LatestPrimary().CostUSD + c.LatestBackup().CostUSD)

	if err := s.store.Save(c); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []Case{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type reanswerRequest struct {
	Role Role `json:"role"`
}

func (s *Server) handleReanswer(w http.ResponseWriter, r *http.Request) {
	var req reanswerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Role != RolePrimary && req.Role != RoleBackup {
		writeError(w, http.StatusBadRequest, "role 必须是 primary 或 backup")
		return
	}
	c, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	if c.Status == CaseFinalized {
		writeError(w, http.StatusConflict, "仲裁单已锁定，不能再要求重答")
		return
	}

	sc := pickScenario(c.Scenario)
	round := 1
	if req.Role == RolePrimary {
		round = len(c.Primary) + 1
		c.Primary = append(c.Primary, callMockModel(sc, RolePrimary, round))
	} else {
		round = len(c.Backup) + 1
		c.Backup = append(c.Backup, callMockModel(sc, RoleBackup, round))
	}

	c.Comparison = compareResponses(c.LatestPrimary(), c.LatestBackup(), c.Comparison)
	c.CostTotal = totalCost(c)
	c.UpdatedAt = time.Now().UTC()
	if err := s.store.Save(c); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type adoptRequest struct {
	Key     string `json:"key"`
	Adopted Role   `json:"adopted"`
}

func (s *Server) handleAdopt(w http.ResponseWriter, r *http.Request) {
	var req adoptRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Adopted != "" && req.Adopted != RolePrimary && req.Adopted != RoleBackup {
		writeError(w, http.StatusBadRequest, "adopted 必须是 primary、backup 或空字符串")
		return
	}
	c, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	if c.Status == CaseFinalized {
		writeError(w, http.StatusConflict, "仲裁单已锁定，不能再修改采纳选择")
		return
	}

	found := false
	for i := range c.Comparison {
		if c.Comparison[i].Key == req.Key {
			entry := &c.Comparison[i]
			if req.Adopted == RolePrimary && entry.Primary == nil {
				writeError(w, http.StatusBadRequest, "该主张不存在主模型结论，无法采纳")
				return
			}
			if req.Adopted == RoleBackup && entry.Backup == nil {
				writeError(w, http.StatusBadRequest, "该主张不存在备用模型结论，无法采纳")
				return
			}
			entry.Adopted = req.Adopted
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "未找到对应主张")
		return
	}
	c.UpdatedAt = time.Now().UTC()
	if err := s.store.Save(c); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type finalizeRequest struct {
	Responsible Role   `json:"responsible"`
	Arbitrator  string `json:"arbitrator"`
	Reason      string `json:"reason"`
	FinalAnswer string `json:"final_answer"`
}

func (s *Server) handleFinalize(w http.ResponseWriter, r *http.Request) {
	var req finalizeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Responsible != RolePrimary && req.Responsible != RoleBackup {
		writeError(w, http.StatusBadRequest, "responsible 必须是 primary 或 backup")
		return
	}
	c, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	if c.Status == CaseFinalized {
		writeError(w, http.StatusConflict, "仲裁单已完成裁决，请勿重复提交")
		return
	}

	c.Arbitration = Arbitration{
		Decided:     true,
		Responsible: req.Responsible,
		Arbitrator:  strings.TrimSpace(req.Arbitrator),
		Reason:      strings.TrimSpace(req.Reason),
		FinalAnswer: strings.TrimSpace(req.FinalAnswer),
		DecidedAt:   time.Now().UTC(),
	}
	c.Status = CaseFinalized
	c.UpdatedAt = c.Arbitration.DecidedAt
	if err := s.store.Save(c); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Prompt string `json:"prompt"`
	}
	out := []item{
		{ID: "temperature", Name: scenarios["temperature"].Name, Prompt: scenarios["temperature"].Prompt},
		{ID: "revenue", Name: scenarios["revenue"].Name, Prompt: scenarios["revenue"].Prompt},
		{ID: "missing", Name: scenarios["missing"].Name, Prompt: scenarios["missing"].Prompt},
	}
	writeJSON(w, http.StatusOK, out)
}

func totalCost(c *Case) float64 {
	sum := 0.0
	for _, m := range c.Primary {
		sum += m.CostUSD
	}
	for _, m := range c.Backup {
		sum += m.CostUSD
	}
	return roundCost(sum)
}

func (s *Server) writeLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, errCaseNotFound) {
		writeError(w, http.StatusNotFound, "仲裁单不存在")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体不是合法 JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		fmt.Printf("%s %s -> %d (%s)\n", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

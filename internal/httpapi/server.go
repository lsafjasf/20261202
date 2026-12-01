// Package httpapi exposes the focus review JSON API and serves the embedded
// static frontend using only the Go 1.24 standard library.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"focusreview/internal/domain"
	"focusreview/internal/scoring"
	"focusreview/internal/store"
	"focusreview/internal/weekly"
)

// Server wires the store and routes.
type Server struct {
	store *store.Store
	webFS fs.FS
	now   func() time.Time
}

// New creates an API server. webFS should contain index.html at its root.
func New(st *store.Store, webFS fs.FS) *Server {
	return &Server{store: st, webFS: webFS, now: time.Now}
}

// Handler returns the configured HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/rules", s.handleRules)
	mux.HandleFunc("POST /api/analyze", s.handleAnalyze)
	mux.HandleFunc("GET /api/sessions", s.handleListSessions)
	mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", s.handleDeleteSession)
	mux.HandleFunc("GET /api/weekly", s.handleListReviews)
	mux.HandleFunc("GET /api/weekly/{weekId}", s.handleGetWeek)
	mux.HandleFunc("PUT /api/weekly/{weekId}", s.handleSaveReview)
	mux.HandleFunc("POST /api/cross-week/report", s.handleCrossWeek)
	mux.HandleFunc("POST /api/admin/reset", s.handleReset)

	fileServer := http.FileServerFS(s.webFS)
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "接口不存在: "+r.URL.Path)
			return
		}
		fileServer.ServeHTTP(w, r)
	}))

	return logging(mux)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 解析失败: "+err.Error())
		return false
	}
	return true
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"current": scoring.Current(),
		"rules":   scoring.All(),
	})
}

// WeekView is the per-week summary used by the frontend week chips and meta.
type WeekView struct {
	WeekID             string  `json:"weekId"`
	StartDate          string  `json:"startDate"`
	EndDate            string  `json:"endDate"`
	SessionCount       int     `json:"sessionCount"`
	PlannedMin         int     `json:"plannedMin"`
	ActualMin          int     `json:"actualMin"`
	AdherencePct       float64 `json:"adherencePct"`
	InterruptionCount  int     `json:"interruptionCount"`
	HasReview          bool    `json:"hasReview"`
	ReviewID           string  `json:"reviewId,omitempty"`
	Score              int     `json:"score"`
	RuleVersion        string  `json:"ruleVersion"`
	Comparable         bool    `json:"comparable"`
	IncomparableReason string  `json:"incomparableReason,omitempty"`
}

type TaskView struct {
	TaskID   string   `json:"taskId"`
	TaskName string   `json:"taskName"`
	Versions []string `json:"versions"`
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	data := s.store.Snapshot()
	current := scoring.Current()
	weekIDs := weekly.AllWeekIDs(data.Sessions, data.Reviews)

	reviewByWeek := map[string]domain.WeeklyReview{}
	for _, rv := range data.Reviews {
		reviewByWeek[rv.WeekID] = rv
	}
	weeksView := make([]WeekView, 0, len(weekIDs))
	for _, wid := range weekIDs {
		ss := sessionsOfWeek(data.Sessions, wid)
		ruleVersion := current.Version
		if rv, ok := reviewByWeek[wid]; ok && rv.RuleVersion != "" {
			ruleVersion = rv.RuleVersion
		} else if len(ss) > 0 {
			ruleVersion = dominantRule(ss)
		}
		rule, ok := scoring.ByVersion(ruleVersion)
		if !ok {
			rule = current
			ruleVersion = current.Version
		}
		m := weekly.Aggregate(wid, ss, rule)
		wv := WeekView{
			WeekID: wid, StartDate: m.StartDate, EndDate: m.EndDate,
			SessionCount: m.SessionCount, PlannedMin: m.PlannedMin, ActualMin: m.ActualMin,
			AdherencePct: m.AdherencePct, InterruptionCount: m.InterruptionCount,
			Score: m.Score, RuleVersion: ruleVersion, Comparable: ruleVersion == current.Version,
		}
		if rv, ok := reviewByWeek[wid]; ok {
			wv.HasReview = true
			wv.ReviewID = rv.ID
			wv.Score = rv.Score
			wv.RuleVersion = rv.RuleVersion
			wv.Comparable = rv.RuleVersion == current.Version
			if !wv.Comparable {
				wv.IncomparableReason = scoring.IncomparableReason(rv.RuleVersion)
			}
		} else if !wv.Comparable {
			wv.IncomparableReason = scoring.IncomparableReason(ruleVersion)
		}
		weeksView = append(weeksView, wv)
	}

	taskMap := map[string]*TaskView{}
	var taskOrder []string
	for _, sess := range data.Sessions {
		tv, ok := taskMap[sess.TaskID]
		if !ok {
			tv = &TaskView{TaskID: sess.TaskID, TaskName: sess.TaskName, Versions: []string{}}
			taskMap[sess.TaskID] = tv
			taskOrder = append(taskOrder, sess.TaskID)
		}
		if tv.TaskName == "" {
			tv.TaskName = sess.TaskName
		}
		found := false
		for _, v := range tv.Versions {
			if v == sess.TaskVersion {
				found = true
				break
			}
		}
		if !found {
			tv.Versions = append(tv.Versions, sess.TaskVersion)
		}
	}
	tasks := make([]TaskView, 0, len(taskOrder))
	for _, id := range taskOrder {
		tv := taskMap[id]
		sortVersions(tv.Versions)
		tasks = append(tasks, *tv)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"currentRule":   current,
		"rules":         scoring.All(),
		"weeks":         weeksView,
		"tasks":         tasks,
		"reasonCatalog": analyzeCatalog(),
		"serverTime":    s.now().Format(time.RFC3339),
		"dataFile":      s.store.Path(),
	})
}

func sessionsOfWeek(all []domain.FocusSession, weekID string) []domain.FocusSession {
	out := make([]domain.FocusSession, 0)
	for _, s := range all {
		if s.WeekID == weekID {
			out = append(out, s)
		}
	}
	return out
}

func dominantRule(ss []domain.FocusSession) string {
	counts := map[string]int{}
	for _, s := range ss {
		if s.RuleVersion != "" {
			counts[s.RuleVersion]++
		}
	}
	best, bestN := "", 0
	for v, n := range counts {
		if n > bestN {
			best, bestN = v, n
		}
	}
	return best
}

func sortVersions(vs []string) {
	for i := 0; i < len(vs); i++ {
		for j := i + 1; j < len(vs); j++ {
			if versionRank(vs[j]) < versionRank(vs[i]) {
				vs[i], vs[j] = vs[j], vs[i]
			}
		}
	}
}

func versionRank(v string) int {
	v = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), "v")
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 9000 + int(r)
		}
		n = n*10 + int(r-'0')
	}
	return n
}

package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"handbook/internal/checker"
	"handbook/internal/domain"
	"handbook/internal/service"
	"handbook/internal/store"
)

type Server struct {
	service *service.Service
	assets  fs.FS
	logger  *slog.Logger
}

type metaResponse struct {
	Policy          domain.Policy    `json:"policy"`
	EmploymentTypes []domain.Option  `json:"employment_types"`
	WorkLocations   []domain.Option  `json:"work_locations"`
	Decisions       []decisionOption `json:"decisions"`
	Model           modelInfo        `json:"model"`
}

type modelInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type decisionOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func New(svc *service.Service, assets fs.FS, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{service: svc, assets: assets, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/checks", s.listChecks)
	mux.HandleFunc("POST /api/checks", s.createCheck)
	mux.HandleFunc("GET /api/checks/{id}", s.getCheck)
	mux.HandleFunc("POST /api/checks/{id}/reassess", s.reassess)
	mux.HandleFunc("POST /api/checks/{id}/confirmations", s.confirm)
	mux.HandleFunc("POST /api/checks/{id}/confirm", s.confirm)
	mux.HandleFunc("GET /api/analyses", s.listChecks)
	mux.HandleFunc("POST /api/analyses", s.createCheck)
	mux.HandleFunc("GET /api/analyses/{id}", s.getCheck)
	mux.HandleFunc("POST /api/analyses/{id}/reassess", s.reassess)
	mux.HandleFunc("POST /api/analyses/{id}/confirmations", s.confirm)
	mux.HandleFunc("POST /api/analyses/{id}/confirm", s.confirm)
	if assets != nil {
		mux.Handle("GET /", http.FileServer(http.FS(assets)))
	} else {
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}
	return withSecurityHeaders(withRequestLog(mux, logger))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, metaResponse{
		Policy:          s.service.Policy(),
		EmploymentTypes: s.service.Policy().EmploymentTypes,
		WorkLocations:   s.service.Policy().WorkLocations,
		Decisions: []decisionOption{
			{Value: domain.DecisionApplicable, Label: "确认适用"},
			{Value: domain.DecisionNotApplicable, Label: "确认不适用"},
			{Value: domain.DecisionNeedsMoreInfo, Label: "仍需补充"},
		},
		Model: modelInfo{
			Name:        checker.MockModelName,
			Description: "本地确定性 Mock 模型，不发送任何员工数据到外部服务",
		},
	})
}

func (s *Server) listChecks(w http.ResponseWriter, _ *http.Request) {
	checks := s.service.List()
	if checks == nil {
		checks = []domain.CheckSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"checks": checks})
}

func (s *Server) createCheck(w http.ResponseWriter, r *http.Request) {
	var input domain.Input
	if !decodeJSON(w, r, &input) {
		return
	}
	check, err := s.service.Create(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, check)
}

func (s *Server) getCheck(w http.ResponseWriter, r *http.Request) {
	check, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, check)
}

func (s *Server) reassess(w http.ResponseWriter, r *http.Request) {
	var input domain.Input
	if !decodeJSON(w, r, &input) {
		return
	}
	check, err := s.service.Reassess(r.Context(), r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, check)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var input service.ConfirmationInput
	if !decodeJSON(w, r, &input) {
		return
	}
	check, err := s.service.Confirm(r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, check)
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "服务暂时不可用"
	field := ""

	var validation *service.ValidationError
	switch {
	case errors.As(err, &validation):
		status = http.StatusBadRequest
		code = "validation_error"
		message = validation.Message
		field = validation.Field
	case errors.Is(err, store.ErrNotFound), errors.Is(err, service.ErrRevisionNotFound),
		errors.Is(err, service.ErrClauseNotFound):
		status = http.StatusNotFound
		code = "not_found"
		message = "未找到对应的检查记录、版本或条款"
	case errors.Is(err, service.ErrNotCurrent):
		status = http.StatusConflict
		code = "stale_revision"
		message = "只能确认当前判定版本，请刷新后重试"
	default:
		s.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}

	body := map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	}
	if field != "" {
		body["error"].(map[string]string)["field"] = field
	}
	writeJSON(w, status, body)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_json", "请求 JSON 格式无效"))
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_json", "请求只能包含一个 JSON 对象"))
		return false
	}
	return true
}

func errorBody(code, message string) map[string]any {
	return map[string]any{"error": map[string]string{"code": code, "message": message}}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func withRequestLog(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration", time.Since(start).Round(time.Millisecond).String(),
		)
	})
}

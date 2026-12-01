package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"feedbackrewrite/internal/domain"
	"feedbackrewrite/internal/service"
	"feedbackrewrite/internal/store"
)

type Server struct {
	service *service.Service
	assets  fs.FS
	logger  *slog.Logger
}

func New(svc *service.Service, assets fs.FS, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{service: svc, assets: assets, logger: logger}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/sample", s.sample)
	mux.HandleFunc("GET /api/feedbacks", s.listFeedbacks)
	mux.HandleFunc("POST /api/feedbacks", s.createFeedback)
	mux.HandleFunc("GET /api/feedbacks/{id}", s.getFeedback)
	mux.HandleFunc("PUT /api/feedbacks/{id}/facts", s.replaceFacts)
	mux.HandleFunc("POST /api/feedbacks/{id}/branches", s.addBranch)
	mux.HandleFunc("PATCH /api/feedbacks/{id}/branches/{bid}", s.updateBranch)
	mux.HandleFunc("POST /api/feedbacks/{id}/branches/{bid}/generate", s.generate)
	mux.HandleFunc("PATCH /api/feedbacks/{id}/branches/{bid}/proposal", s.editProposal)
	mux.HandleFunc("POST /api/feedbacks/{id}/branches/{bid}/confirm", s.confirm)
	mux.HandleFunc("POST /api/feedbacks/{id}/branches/{bid}/discard", s.discard)
	mux.HandleFunc("GET /api/feedbacks/{id}/impact", s.impact)
	mux.HandleFunc("GET /api/feedbacks/{id}/compare", s.compare)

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
	writeJSON(w, http.StatusOK, s.service.Catalog())
}

func (s *Server) sample(w http.ResponseWriter, r *http.Request) {
	sample, ok := s.service.Sample(r.URL.Query().Get("id"))
	if !ok {
		s.writeError(w, r, service.ErrVersionNotFound)
		return
	}
	writeJSON(w, http.StatusOK, sample)
}

func (s *Server) listFeedbacks(w http.ResponseWriter, _ *http.Request) {
	items := s.service.List()
	if items == nil {
		items = []domain.FeedbackSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"feedbacks": items})
}

func (s *Server) createFeedback(w http.ResponseWriter, r *http.Request) {
	var input service.CreateInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.Create(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, feedback)
}

func (s *Server) getFeedback(w http.ResponseWriter, r *http.Request) {
	feedback, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) replaceFacts(w http.ResponseWriter, r *http.Request) {
	var input service.ReplaceFactsInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.ReplaceFacts(r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) addBranch(w http.ResponseWriter, r *http.Request) {
	var input service.AddBranchInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.AddBranch(r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, feedback)
}

func (s *Server) updateBranch(w http.ResponseWriter, r *http.Request) {
	var input service.UpdateBranchInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.UpdateBranch(r.PathValue("id"), r.PathValue("bid"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	var input service.GenerateInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.Generate(r.Context(), r.PathValue("id"), r.PathValue("bid"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) editProposal(w http.ResponseWriter, r *http.Request) {
	var input service.EditProposalInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.EditProposal(r.PathValue("id"), r.PathValue("bid"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var input service.ConfirmInput
	if !decodeJSON(w, r, &input) {
		return
	}
	feedback, err := s.service.Confirm(r.PathValue("id"), r.PathValue("bid"), input)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, feedback)
}

func (s *Server) discard(w http.ResponseWriter, r *http.Request) {
	feedback, err := s.service.Discard(r.PathValue("id"), r.PathValue("bid"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedback)
}

func (s *Server) impact(w http.ResponseWriter, r *http.Request) {
	report, err := s.service.Impact(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	left, err := parseRef(r, "left")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_query", err.Error()))
		return
	}
	right, err := parseRef(r, "right")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_query", err.Error()))
		return
	}
	var leftRef, rightRef *service.CompareRef
	if left != nil {
		leftRef = left
	}
	if right != nil {
		rightRef = right
	}
	result, err := s.service.Compare(r.PathValue("id"), leftRef, rightRef)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// parseRef 解析 left_branch/left_version（version 为 "pending" 或版本号）。
func parseRef(r *http.Request, prefix string) (*service.CompareRef, error) {
	branchID := strings.TrimSpace(r.URL.Query().Get(prefix + "_branch"))
	if branchID == "" {
		return nil, nil
	}
	ref := &service.CompareRef{BranchID: branchID}
	version := strings.TrimSpace(r.URL.Query().Get(prefix + "_version"))
	if version == "" || version == "current" {
		return ref, nil
	}
	if strings.EqualFold(version, "pending") {
		ref.Pending = true
		return ref, nil
	}
	number, err := strconv.Atoi(version)
	if err != nil || number < 0 {
		return nil, errors.New(prefix + "_version 必须是版本号或 pending")
	}
	ref.Version = number
	return ref, nil
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "服务暂时不可用"
	field := ""

	var validation *service.ValidationError
	var violation *service.ConstraintViolation
	switch {
	case errors.As(err, &violation):
		status = http.StatusUnprocessableEntity
		code = "constraint_violation"
		message = "存在未保留的必保事实点，请修订后再确认"
	case errors.As(err, &validation):
		status = http.StatusBadRequest
		code = "validation_error"
		message = validation.Message
		field = validation.Field
	case errors.Is(err, store.ErrNotFound), errors.Is(err, service.ErrBranchNotFound),
		errors.Is(err, service.ErrProposalNotFound), errors.Is(err, service.ErrVersionNotFound):
		status = http.StatusNotFound
		code = "not_found"
		message = "未找到对应的反馈、分支或版本"
	default:
		s.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}

	body := map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	if field != "" {
		body["error"].(map[string]any)["field"] = field
	}
	if violation != nil {
		body["error"].(map[string]any)["missing"] = violation.Missing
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
	_ = json.NewEncoder(w).Encode(value)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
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

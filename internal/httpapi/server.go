package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"account-capability-control/internal/domain"
	"account-capability-control/internal/service"
)

type Server struct {
	service *service.Service
	static  http.Handler
}

func New(svc *service.Service, static http.Handler) *Server {
	return &Server{service: svc, static: static}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/capabilities", s.capabilities)
	mux.HandleFunc("GET /api/entitlements/resolve", s.resolve)
	mux.HandleFunc("POST /api/entitlements/change", s.change)
	mux.HandleFunc("POST /api/entitlements/rollback", s.rollback)
	mux.HandleFunc("POST /api/entitlements/renew", s.renew)
	mux.HandleFunc("GET /api/requests", s.requests)
	mux.HandleFunc("POST /api/requests", s.submitRequest)
	mux.HandleFunc("GET /api/tasks", s.tasks)
	mux.HandleFunc("POST /api/tasks", s.startTask)
	mux.HandleFunc("GET /api/audit", s.audit)
	if s.static != nil {
		mux.Handle("/", s.static)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}
	return recoverMiddleware(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mock":   true,
		"time":   time.Now().UTC(),
	})
}

func (s *Server) capabilities(w http.ResponseWriter, _ *http.Request) {
	caps, err := s.service.Capabilities()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "capabilities_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, caps)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	at := time.Now().UTC()
	if raw := strings.TrimSpace(r.URL.Query().Get("at")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_time", "at 必须是 RFC3339 时间")
			return
		}
		at = parsed.UTC()
	}
	writeJSON(w, http.StatusOK, s.service.Resolve(at))
}

func (s *Server) change(w http.ResponseWriter, r *http.Request) {
	var input service.ChangeInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.Change(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "change_rejected", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	var input service.ChangeInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Kind = domain.EventRollback
	result, err := s.service.Change(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "rollback_rejected", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) renew(w http.ResponseWriter, r *http.Request) {
	var input service.ChangeInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Kind = domain.EventRenewal
	result, err := s.service.Change(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "renew_rejected", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) requests(w http.ResponseWriter, _ *http.Request) {
	caps, err := s.service.Capabilities()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "requests_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"requests":    caps.Requests,
		"server_time": caps.ServerTime,
	})
}

func (s *Server) submitRequest(w http.ResponseWriter, r *http.Request) {
	var input service.RequestInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.SubmitRequest(input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "request_failed", err.Error())
		return
	}
	if !result.Allowed && result.Reason != nil {
		writeJSON(w, admissionStatus(result.Reason.Code), result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) tasks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks":       s.service.Tasks(),
		"server_time": time.Now().UTC(),
	})
}

func (s *Server) startTask(w http.ResponseWriter, r *http.Request) {
	var input service.TaskInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.StartTask(input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "task_failed", err.Error())
		return
	}
	if !result.Allowed && result.Reason != nil {
		writeJSON(w, admissionStatus(result.Reason.Code), result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) audit(w http.ResponseWriter, _ *http.Request) {
	caps, err := s.service.Capabilities()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "audit_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"permission_records": caps.PermissionRecords,
		"server_time":        caps.ServerTime,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求体不能为空")
		}
		return fmt.Errorf("解析 JSON 失败: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func admissionStatus(code string) int {
	switch code {
	case "token_quota_exceeded", "concurrency_limit_exceeded":
		return http.StatusTooManyRequests
	case "model_not_entitled", "model_not_found", "tool_not_entitled":
		return http.StatusForbidden
	case "context_limit_exceeded":
		return http.StatusUnprocessableEntity
	case "billing_period_ended":
		return http.StatusPaymentRequired
	case "no_entitlement_version":
		return http.StatusNotFound
	default:
		return http.StatusConflict
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				writeError(w, http.StatusInternalServerError, "panic", fmt.Sprint(recovered))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

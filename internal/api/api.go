package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"delegationpanel/internal/delegation"
)

type API struct {
	service *delegation.Service
}

func New(service *delegation.Service, web http.Handler) http.Handler {
	a := &API{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/bootstrap", a.bootstrap)
	mux.HandleFunc("GET /api/tasks/{id}/suggestions", a.suggestions)
	mux.HandleFunc("POST /api/tasks/{id}/delegate", a.delegate)
	mux.HandleFunc("POST /api/delegations/{id}/undo", a.undo)
	mux.HandleFunc("POST /api/members/{id}/role", a.updateRole)
	mux.HandleFunc("POST /api/members/{id}/load", a.updateLoad)
	mux.Handle("/", web)
	return securityHeaders(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) bootstrap(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.service.Bootstrap())
}

func (a *API) suggestions(w http.ResponseWriter, r *http.Request) {
	suggestion, err := a.service.Suggestion(r.PathValue("id"))
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, suggestion)
}

func (a *API) delegate(w http.ResponseWriter, r *http.Request) {
	var req delegation.DelegateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	result, err := a.service.Delegate(r.PathValue("id"), req)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) undo(w http.ResponseWriter, r *http.Request) {
	var req delegation.UndoRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	result, err := a.service.Undo(r.PathValue("id"), req)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) updateRole(w http.ResponseWriter, r *http.Request) {
	var req delegation.MemberRoleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	member, err := a.service.UpdateMemberRole(r.PathValue("id"), req)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"member":        member,
		"stateRevision": a.service.Bootstrap().StateRevision,
	})
}

func (a *API) updateLoad(w http.ResponseWriter, r *http.Request) {
	var req delegation.MemberLoadRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	member, err := a.service.UpdateMemberLoad(r.PathValue("id"), req)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"member":        member,
		"stateRevision": a.service.Bootstrap().StateRevision,
	})
}

func (a *API) writeError(w http.ResponseWriter, err error) {
	var conflict *delegation.ConflictError
	if errors.As(err, &conflict) {
		payload := map[string]any{
			"code":    conflict.Code,
			"message": conflict.Message,
		}
		if conflict.Task != nil {
			payload["task"] = conflict.Task
		}
		if conflict.Member != nil {
			payload["member"] = conflict.Member
		}
		if conflict.Suggestion != nil {
			payload["suggestion"] = conflict.Suggestion
			payload["stateRevision"] = conflict.Suggestion.StateRevision
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": payload})
		return
	}
	switch {
	case errors.Is(err, delegation.ErrTaskNotFound),
		errors.Is(err, delegation.ErrRecordNotFound),
		errors.Is(err, delegation.ErrMemberNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, delegation.ErrManagerNotFound):
		writeError(w, http.StatusBadRequest, "UNKNOWN_MANAGER", "请选择有效的操作者", nil)
	case errors.Is(err, delegation.ErrInvalidAction):
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "操作必须是 accept、reassign 或 cancel", nil)
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求体不是有效 JSON：%w", err)
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]any) {
	errObj := map[string]any{"code": code, "message": message}
	for key, value := range fields {
		errObj[key] = value
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

// Package api 用标准库 net/http 暴露去重相关接口。
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"duplicate-todos/internal/dedup"
	"duplicate-todos/internal/store"
)

type Handler struct {
	store *store.Store
	svc   *dedup.Service
}

func New(st *store.Store, svc *dedup.Service) *Handler {
	return &Handler{store: st, svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("GET /api/groups", h.listGroups)
	mux.HandleFunc("POST /api/scan", h.scan)
	mux.HandleFunc("POST /api/groups/{id}/merge", h.merge)
	mux.HandleFunc("POST /api/groups/{id}/undo", h.undo)
	mux.HandleFunc("POST /api/groups/{id}/keep", h.keep)
	mux.HandleFunc("POST /api/groups/{id}/ignore", h.ignore)
	mux.HandleFunc("POST /api/groups/{id}/reset", h.reset)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	db := h.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"tasks": db.Tasks})
}

func (h *Handler) listGroups(w http.ResponseWriter, r *http.Request) {
	db := h.store.Snapshot()
	groups := db.Groups
	if groups == nil {
		groups = []store.DuplicateGroup{}
	}
	taskMap := map[string]store.Task{}
	for _, t := range db.Tasks {
		taskMap[t.ID] = t
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"groups":  groups,
		"tasks":   taskMap,
		"records": db.MergeRecords,
	})
}

func (h *Handler) scan(w http.ResponseWriter, r *http.Request) {
	groups, err := h.svc.Scan()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (h *Handler) merge(w http.ResponseWriter, r *http.Request) {
	task, err := h.svc.Merge(r.PathValue("id"))
	if err != nil {
		writeActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mergedTask": task})
}

func (h *Handler) undo(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.UndoMerge(r.PathValue("id")); err != nil {
		writeActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) keep(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Keep(r.PathValue("id")); err != nil {
		writeActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) ignore(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Ignore(r.PathValue("id")); err != nil {
		writeActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Reset(r.PathValue("id")); err != nil {
		writeActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeActionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, dedup.ErrGroupNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, dedup.ErrAlreadyMerged), errors.Is(err, dedup.ErrNotMerged):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, dedup.ErrMergeBlocked):
		writeError(w, http.StatusUnprocessableEntity, err)
	default:
		writeError(w, http.StatusInternalServerError, err)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": strings.TrimSpace(err.Error())})
}

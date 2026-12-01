// Package server exposes the prompt configuration APIs and serves the
// vanilla HTML/JavaScript admin UI.
package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"promptlang/internal/config"
	"promptlang/internal/engine"
)

type Server struct {
	store    *config.Store
	resolver *config.Resolver
	engine   *engine.Engine
	mux      *http.ServeMux
	now      func() time.Time
}

func New(store *config.Store, resolver *config.Resolver, eng *engine.Engine) *Server {
	s := &Server{
		store:    store,
		resolver: resolver,
		engine:   eng,
		now:      time.Now,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/statuses", s.handleStatuses)
	mux.HandleFunc("GET /api/configs/{locale}", s.handleGetConfig)
	mux.HandleFunc("PUT /api/configs/{locale}", s.handlePutConfig)
	mux.HandleFunc("POST /api/preview", s.handlePreview)
	mux.HandleFunc("GET /api/changes", s.handleChanges)
	mux.Handle("GET /", http.FileServer(http.Dir("web")))
	s.mux = mux
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleStatuses(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"registry": s.store.Registry(),
		"statuses": s.resolver.Statuses(),
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	locale := r.PathValue("locale")
	cfg, ok := s.store.Config(locale)
	if !ok {
		writeError(w, http.StatusNotFound, "locale version not found: "+locale)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

type putConfigRequest struct {
	SystemPrompt    *string                 `json:"systemPrompt"`
	Template        *string                 `json:"template"`
	Terminology     *[]config.Term          `json:"terminology"`
	RegionalFormats *config.RegionalFormats `json:"regionalFormats"`
	Forbidden       *[]string               `json:"forbidden"`
	Notes           *string                 `json:"notes"`
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	locale := r.PathValue("locale")
	existing, ok := s.store.Config(locale)
	if !ok {
		writeError(w, http.StatusNotFound, "cannot edit missing version; create it first: "+locale)
		return
	}

	var req putConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	changed := []string{}
	updated := *existing
	if req.SystemPrompt != nil && *req.SystemPrompt != existing.SystemPrompt {
		updated.SystemPrompt = *req.SystemPrompt
		changed = append(changed, "systemPrompt")
	}
	if req.Template != nil && *req.Template != existing.Template {
		updated.Template = *req.Template
		changed = append(changed, "template")
	}
	if req.Terminology != nil {
		updated.Terminology = *req.Terminology
		changed = append(changed, "terminology")
	}
	if req.RegionalFormats != nil {
		updated.RegionalFormats = *req.RegionalFormats
		changed = append(changed, "regionalFormats")
	}
	if req.Forbidden != nil {
		updated.Forbidden = *req.Forbidden
		changed = append(changed, "forbidden")
	}
	if req.Notes != nil && *req.Notes != existing.Notes {
		updated.Notes = *req.Notes
		changed = append(changed, "notes")
	}
	if len(changed) == 0 {
		writeError(w, http.StatusBadRequest, "no field changes detected")
		return
	}

	updated.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.store.SaveConfig(&updated); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	affected := s.resolver.AffectedLocales(locale)
	record := config.ChangeRecord{
		ID:              "chg-" + s.now().UTC().Format("20060102T150405.000000000"),
		ChangedAt:       s.now().UTC().Format(time.RFC3339),
		ChangedLocale:   locale,
		Fields:          changed,
		NewVersion:      updated.Version,
		AffectedLocales: affected,
		Direct:          true,
	}
	if err := s.store.AppendChange(record); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config":  &updated,
		"change":  record,
		"message": "saved; affected locales marked",
	})
}

type previewRequest struct {
	Input   string   `json:"input"`
	Locales []string `json:"locales"`
}

type previewEntry struct {
	Resolution config.Resolution      `json:"resolution"`
	Config     *config.LocaleConfig   `json:"config"`
	Prompt     *engine.RenderedPrompt `json:"prompt,omitempty"`
	Mock       *engine.MockResult     `json:"mock,omitempty"`
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	input := strings.TrimSpace(req.Input)
	if input == "" {
		writeError(w, http.StatusBadRequest, "input is required")
		return
	}

	locales := req.Locales
	if len(locales) == 0 {
		locales = s.store.Registry().SupportedLocales
	}

	entries := make([]previewEntry, 0, len(locales))
	for _, locale := range locales {
		resolution := s.resolver.Resolve(locale)
		entry := previewEntry{Resolution: resolution, Config: resolution.Effective}
		if resolution.Effective != nil {
			prompt := s.engine.RenderPrompt(resolution.Effective, input, s.now())
			mock := s.engine.Generate(resolution.Effective, input, prompt)
			entry.Prompt = &prompt
			entry.Mock = &mock
		}
		entries = append(entries, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"input":   input,
		"entries": entries,
	})
}

func (s *Server) handleChanges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Changes())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

package httpapi

import (
	"net/http"

	"newsletter/internal/service"
)

func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"articles": s.svc.ListArticles()})
}

func (s *Server) getBriefing(w http.ResponseWriter, r *http.Request) {
	b := s.svc.GetBriefing()
	if b == nil {
		writeJSON(w, http.StatusOK, map[string]any{"briefing": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

type generateReq struct {
	ArticleIDs []string `json:"articleIds"`
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.Generate(req.ArticleIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) regenerate(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.Regenerate()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) updateBriefing(w http.ResponseWriter, r *http.Request) {
	var req service.BriefingUpdate
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.UpdateBriefing(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

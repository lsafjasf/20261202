package httpapi

import (
	"net/http"

	"newsletter/internal/service"
)

type renameReq struct {
	Name string `json:"name"`
}

type idOrderReq struct {
	IDs []string `json:"ids"`
}

type addRefReq struct {
	ArticleID string `json:"articleId"`
}

type moveRefReq struct {
	ToSectionID string `json:"toSectionId"`
}

func (s *Server) renameSection(w http.ResponseWriter, r *http.Request) {
	var req renameReq
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.RenameSection(r.PathValue("id"), req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) reorderSections(w http.ResponseWriter, r *http.Request) {
	var req idOrderReq
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.ReorderSections(req.IDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) removeSection(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.RemoveSection(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) addRef(w http.ResponseWriter, r *http.Request) {
	var req addRefReq
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.AddArticle(r.PathValue("id"), req.ArticleID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) reorderRefs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SectionID string   `json:"sectionId"`
		IDs       []string `json:"ids"`
	}
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.ReorderRefs(req.SectionID, req.IDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) moveRef(w http.ResponseWriter, r *http.Request) {
	var req moveRefReq
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.MoveRef(r.PathValue("id"), req.ToSectionID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) updateRef(w http.ResponseWriter, r *http.Request) {
	var req service.RefUpdate
	if !decode(w, r, &req) {
		return
	}
	b, err := s.svc.UpdateRef(r.PathValue("id"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

func (s *Server) removeRef(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.RemoveRef(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefing": b})
}

package api

import (
	"net/http"

	"triage/internal/store"
)

func (s *Server) getTeams(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.Teams())
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out := s.Store.Search(store.SearchFilter{
		Keyword: q.Get("q"),
		Status:  q.Get("status"),
		TeamID:  q.Get("team"),
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getRequest(w http.ResponseWriter, r *http.Request) {
	req, err := s.Store.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

type submitBody struct {
	Title     string `json:"title"`
	Content   string `json:"content"`
	Submitter string `json:"submitter"`
}

func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	var b submitBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.Submit(b.Title, b.Content, b.Submitter)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

type operatorBody struct {
	Operator string `json:"operator"`
}

func (s *Server) acquireLock(w http.ResponseWriter, r *http.Request) {
	var b operatorBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.AcquireLock(r.PathValue("id"), operatorOf(r, b.Operator))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) releaseLock(w http.ResponseWriter, r *http.Request) {
	var b operatorBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.ReleaseLock(r.PathValue("id"), operatorOf(r, b.Operator))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var b operatorBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.Confirm(r.PathValue("id"), operatorOf(r, b.Operator))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

type reassignBody struct {
	Operator string `json:"operator"`
	TeamID   string `json:"teamId"`
	Owner    string `json:"owner"`
	Note     string `json:"note"`
}

func (s *Server) reassign(w http.ResponseWriter, r *http.Request) {
	var b reassignBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.Reassign(r.PathValue("id"), operatorOf(r, b.Operator), b.TeamID, b.Owner, b.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

type supplementBody struct {
	Operator string `json:"operator"`
	Title    string `json:"title"`
	Content  string `json:"content"`
}

func (s *Server) supplement(w http.ResponseWriter, r *http.Request) {
	var b supplementBody
	if !decode(w, r, &b) {
		return
	}
	req, sug, err := s.Store.Supplement(r.PathValue("id"), operatorOf(r, b.Operator), b.Title, b.Content)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"request": req, "suggestion": sug})
}

type rollbackBody struct {
	Operator string `json:"operator"`
	Note     string `json:"note"`
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	var b rollbackBody
	if !decode(w, r, &b) {
		return
	}
	req, err := s.Store.Rollback(r.PathValue("id"), operatorOf(r, b.Operator), b.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

type capacityBody struct {
	Capacity int `json:"capacity"`
}

func (s *Server) setCapacity(w http.ResponseWriter, r *http.Request) {
	var b capacityBody
	if !decode(w, r, &b) {
		return
	}
	team, err := s.Store.SetCapacity(r.PathValue("id"), r.Header.Get("X-Operator"), b.Capacity)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, team)
}

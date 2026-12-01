package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store *FileStore
}

func NewServer(store *FileStore) *Server { return &Server{store: store} }

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/interviews", s.listInterviews)
	mux.HandleFunc("GET /api/interviews/{id}", s.getInterview)
	mux.HandleFunc("POST /api/interviews/{id}/feedback", s.addFeedback)
	mux.HandleFunc("POST /api/interviews/{id}/aggregate", s.rebuildAggregate)
	mux.HandleFunc("PUT /api/interviews/{id}/summary", s.saveSummary)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) listInterviews(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID         string `json:"id"`
		Candidate  string `json:"candidate"`
		Position   string `json:"position"`
		Feedbacks  int    `json:"feedbacks"`
		Reviewed   bool   `json:"reviewed"`
		HasSummary bool   `json:"hasSummary"`
	}
	data := s.store.snapshot()
	out := make([]item, 0, len(data.Interviews))
	for _, iv := range data.Interviews {
		it := item{ID: iv.ID, Candidate: iv.Candidate, Position: iv.Position,
			Feedbacks: len(activeFeedbacks(&iv)), HasSummary: iv.Summary != nil}
		if iv.Summary != nil {
			it.Reviewed = iv.Summary.Reviewed
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getInterview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data := s.store.snapshot()
	for _, iv := range data.Interviews {
		if iv.ID == id {
			writeJSON(w, http.StatusOK, iv)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "面试不存在")
}

type feedbackReq struct {
	Interviewer   string         `json:"interviewer"`
	Role          string         `json:"role"`
	RubricVersion string         `json:"rubricVersion"`
	Scores        map[string]int `json:"scores"`
	Comment       string         `json:"comment"`
	Supersedes    string         `json:"supersedes"` // 主管修改时指向被覆盖的原始意见
}

func (s *Server) addFeedback(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req feedbackReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	req.Interviewer = strings.TrimSpace(req.Interviewer)
	req.RubricVersion = strings.TrimSpace(req.RubricVersion)
	if req.Interviewer == "" || req.RubricVersion == "" || len(req.Scores) == 0 {
		writeErr(w, http.StatusBadRequest, "面试官、评分标准版本和评分为必填项")
		return
	}
	for d, sc := range req.Scores {
		if sc < 1 || sc > 5 {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("维度 %s 的评分须在 1~5 之间", d))
			return
		}
	}
	if req.Role == "" {
		req.Role = "interviewer"
	}
	newID := fmt.Sprintf("fb-%d", time.Now().UnixNano())
	err := s.store.Update(func(st *Store) error {
		iv, err := findIn(st, id)
		if err != nil {
			return err
		}
		if req.Supersedes != "" {
			found := false
			for i := range iv.Feedbacks {
				if iv.Feedbacks[i].ID == req.Supersedes {
					iv.Feedbacks[i].SupersededBy = newID // 原文保留，仅标记被新版
					found = true
				}
			}
			if !found {
				return errors.New("被覆盖的原始意见不存在")
			}
		}
		iv.Feedbacks = append(iv.Feedbacks, Feedback{
			ID: newID, InterviewID: id, Interviewer: req.Interviewer, Role: req.Role,
			RubricVersion: req.RubricVersion, Scores: req.Scores, Comment: req.Comment,
			SubmittedAt: time.Now(),
		})
		iv.Aggregate = BuildAggregate(iv)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": newID})
}

func (s *Server) rebuildAggregate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Update(func(st *Store) error {
		iv, err := findIn(st, id)
		if err != nil {
			return err
		}
		iv.Aggregate = BuildAggregate(iv)
		if iv.Summary == nil {
			iv.Summary = &Summary{
				InterviewID: id, Conclusion: DraftConclusion(iv, iv.Aggregate),
				UpdatedBy: "system", UpdatedAt: time.Now(), Version: 1,
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.getInterview(w, r)
}

type summaryReq struct {
	Conclusion string `json:"conclusion"`
	Reviewed   bool   `json:"reviewed"`
	UpdatedBy  string `json:"updatedBy"`
	Note       string `json:"note"`
}

func (s *Server) saveSummary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req summaryReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if strings.TrimSpace(req.UpdatedBy) == "" {
		req.UpdatedBy = "recruiter"
	}
	err := s.store.Update(func(st *Store) error {
		iv, err := findIn(st, id)
		if err != nil {
			return err
		}
		if iv.Summary != nil {
			iv.Versions = append(iv.Versions, SummaryVersion{ // 旧版本归档，支持回看
				Version: iv.Summary.Version, Conclusion: iv.Summary.Conclusion,
				Reviewed: iv.Summary.Reviewed, UpdatedBy: iv.Summary.UpdatedBy,
				UpdatedAt: iv.Summary.UpdatedAt, Note: req.Note,
			})
		}
		version := 1
		if iv.Summary != nil {
			version = iv.Summary.Version + 1
		}
		iv.Summary = &Summary{
			InterviewID: id, Conclusion: req.Conclusion, Reviewed: req.Reviewed,
			UpdatedBy: req.UpdatedBy, UpdatedAt: time.Now(), Version: version,
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.getInterview(w, r)
}

func findIn(st *Store, id string) (*Interview, error) {
	for i := range st.Interviews {
		if st.Interviews[i].ID == id {
			return &st.Interviews[i], nil
		}
	}
	return nil, fmt.Errorf("面试 %s 不存在", id)
}

package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

type Handlers struct {
	svc *Service
}

func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errNotFound):
		status = http.StatusNotFound
	case errors.Is(err, errConflict):
		status = http.StatusConflict
	default:
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体 JSON 解析失败: " + err.Error()})
		return false
	}
	return true
}

func (h *Handlers) ListCourses(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"courses": h.svc.store.ListCourses()})
}

type createCourseReq struct {
	Title string `json:"title"`
}

func (h *Handlers) CreateCourse(w http.ResponseWriter, r *http.Request) {
	var req createCourseReq
	if !decodeJSON(w, r, &req) {
		return
	}
	c, err := h.svc.store.CreateCourse(req.Title)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *Handlers) GetCourse(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.store.GetCourse(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	questions := h.svc.store.ListQuestions(QuestionFilter{CourseID: c.ID, IncludeInvalid: true})
	papers := h.svc.store.ListPapers(c.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"course":    c,
		"questions": questions,
		"papers":    papers,
	})
}

type chapterReq struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (h *Handlers) AddChapter(w http.ResponseWriter, r *http.Request) {
	var req chapterReq
	if !decodeJSON(w, r, &req) {
		return
	}
	ch, err := h.svc.store.AddChapter(r.PathValue("id"), req.Title, req.Content)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ch)
}

func (h *Handlers) UpdateChapter(w http.ResponseWriter, r *http.Request) {
	var req chapterReq
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.store.UpdateChapter(r.PathValue("id"), r.PathValue("chapId"), req.Title, req.Content)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handlers) ListQuestions(w http.ResponseWriter, r *http.Request) {
	f := QuestionFilter{
		CourseID:       r.PathValue("id"),
		ChapterID:      r.URL.Query().Get("chapterId"),
		IncludeInvalid: r.URL.Query().Get("includeInvalid") == "1" || r.URL.Query().Get("includeInvalid") == "true",
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": h.svc.store.ListQuestions(f)})
}

func (h *Handlers) Generate(w http.ResponseWriter, r *http.Request) {
	var req GenerateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.CourseID = r.PathValue("id")
	res, err := h.svc.Generate(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *Handlers) Regenerate(w http.ResponseWriter, r *http.Request) {
	var req GenerateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.CourseID = r.PathValue("id")
	res, err := h.svc.Regenerate(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handlers) UpdateQuestion(w http.ResponseWriter, r *http.Request) {
	var edit QuestionEdit
	if !decodeJSON(w, r, &edit) {
		return
	}
	q, err := h.svc.store.UpdateQuestion(r.PathValue("qid"), edit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (h *Handlers) DeleteQuestion(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.store.DeleteQuestion(r.PathValue("qid")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

type paperReq struct {
	Title       string   `json:"title"`
	QuestionIDs []string `json:"questionIds"`
}

func (h *Handlers) ListPapers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"papers": h.svc.store.ListPapers(r.PathValue("id"))})
}

func (h *Handlers) CreatePaper(w http.ResponseWriter, r *http.Request) {
	var req paperReq
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := h.svc.store.CreatePaper(r.PathValue("id"), req.Title, req.QuestionIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handlers) GetPaper(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.store.GetPaperDetail(r.PathValue("pid"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *Handlers) DeletePaper(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.store.DeletePaper(r.PathValue("pid")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

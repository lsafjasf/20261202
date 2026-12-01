package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"tasktpl/internal/extract"
	"tasktpl/internal/model"
	"tasktpl/internal/store"
)

const similarityThreshold = 0.45

type Handler struct {
	Store *store.Store
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tasks", h.listTasks)
	mux.HandleFunc("GET /tasks/{id}", h.getTask)
	mux.HandleFunc("POST /extract", h.extractDraft)
	mux.HandleFunc("GET /templates", h.listTemplates)
	mux.HandleFunc("GET /templates/{id}", h.getTemplate)
	mux.HandleFunc("PUT /templates/{id}", h.saveTemplate)
	mux.HandleFunc("POST /templates/{id}/similar", h.findSimilar)
	mux.HandleFunc("POST /merge", h.mergeTemplates)
	mux.HandleFunc("POST /split/{id}", h.splitTemplate)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	return true
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.Store.ListTasks())
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.Store.GetTask(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

type extractReq struct {
	TaskID string `json:"taskId"`
}

func (h *Handler) extractDraft(w http.ResponseWriter, r *http.Request) {
	var req extractReq
	if !decode(w, r, &req) {
		return
	}
	task, err := h.Store.GetTask(req.TaskID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "source task not found")
		return
	}
	if !strings.EqualFold(task.Status, "done") {
		writeErr(w, http.StatusBadRequest, "只能从已完成任务提炼模板")
		return
	}
	draft := extract.FromTask(task)
	writeJSON(w, http.StatusOK, draft)
}

func (h *Handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.Store.ListTemplates())
}

func (h *Handler) getTemplate(w http.ResponseWriter, r *http.Request) {
	tpl, err := h.Store.GetTemplate(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tpl)
}

func (h *Handler) saveTemplate(w http.ResponseWriter, r *http.Request) {
	var tpl model.Template
	if !decode(w, r, &tpl) {
		return
	}
	if tpl.ID != r.PathValue("id") {
		writeErr(w, http.StatusBadRequest, "模板 ID 与路径不一致")
		return
	}
	if len(tpl.Sources) == 0 {
		writeErr(w, http.StatusBadRequest, "模板必须保留来源任务")
		return
	}
	tpl.Status = "saved"
	if tpl.UpdatedAt == "" {
		tpl.UpdatedAt = tpl.CreatedAt
	}
	if err := h.Store.SaveTemplate(tpl); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tpl)
}

func (h *Handler) findSimilar(w http.ResponseWriter, r *http.Request) {
	var draft model.Template
	if !decode(w, r, &draft) {
		return
	}
	out := []model.SimilarTemplate{}
	for _, tpl := range h.Store.ListTemplates() {
		if tpl.ID == r.PathValue("id") || tpl.Status == "archived" || tpl.Status == "merged" {
			continue
		}
		score := extract.Similarity(draft, tpl)
		if score >= similarityThreshold {
			out = append(out, model.SimilarTemplate{
				Template: tpl, Score: score,
				StepDiffs: extract.CompareSteps(draft, tpl),
			})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type mergeReq struct {
	TemplateAID string `json:"templateAId"`
	TemplateBID string `json:"templateBId"`
}

func (h *Handler) mergeTemplates(w http.ResponseWriter, r *http.Request) {
	var req mergeReq
	if !decode(w, r, &req) {
		return
	}
	a, errA := h.Store.GetTemplate(req.TemplateAID)
	b, errB := h.Store.GetTemplate(req.TemplateBID)
	if errors.Join(errA, errB) != nil {
		writeErr(w, http.StatusNotFound, "待合并模板不存在")
		return
	}
	if a.Status == "merged" || b.Status == "merged" || a.Status == "archived" || b.Status == "archived" {
		writeErr(w, http.StatusBadRequest, "已合并或已归档的模板不能再次合并")
		return
	}
	merged := extract.Merge(a, b, h.Store.NextID("tpl"))
	a.Status, b.Status = "merged", "merged"

	templates := h.Store.ListTemplates()
	for i := range templates {
		switch templates[i].ID {
		case a.ID:
			templates[i] = a
		case b.ID:
			templates[i] = b
		}
	}
	templates = append(templates, merged)
	if err := h.Store.ReplaceTemplates(templates); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, merged)
}

func (h *Handler) splitTemplate(w http.ResponseWriter, r *http.Request) {
	merged, err := h.Store.GetTemplate(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if len(merged.MergedFrom) != 2 {
		writeErr(w, http.StatusBadRequest, "该模板不是由两个模板合并而成，无法拆分")
		return
	}
	a, errA := h.Store.GetTemplate(merged.MergedFrom[0])
	b, errB := h.Store.GetTemplate(merged.MergedFrom[1])
	if errors.Join(errA, errB) != nil {
		writeErr(w, http.StatusNotFound, "合并前的原始模板已丢失")
		return
	}
	restoredA, restoredB := extract.Split(merged, a, b)
	merged.Status = "archived"

	templates := h.Store.ListTemplates()
	for i := range templates {
		switch templates[i].ID {
		case merged.ID:
			templates[i] = merged
		case restoredA.ID:
			templates[i] = restoredA
		case restoredB.ID:
			templates[i] = restoredB
		}
	}
	if err := h.Store.ReplaceTemplates(templates); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"merged": merged, "restoredA": restoredA, "restoredB": restoredB,
	})
}

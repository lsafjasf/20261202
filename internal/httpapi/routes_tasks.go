package httpapi

import "net/http"

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.ListTasks()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SuggestionID string `json:"suggestionId"`
	}
	if !decode(w, r, &req) {
		return
	}
	task, err := h.svc.CreateTask(r.PathValue("id"), req.SuggestionID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) mergeTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if !decode(w, r, &req) {
		return
	}
	task, err := h.svc.MergeTask(r.PathValue("id"), req.Note)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

package httpapi

import (
	"net/http"

	"trainingsupervision/internal/model"
)

type submitReq struct {
	AssignmentID string `json:"assignmentId"`
	Late         bool   `json:"late"`
}

type ownerReq struct {
	Owner  string `json:"owner"`
	Reason string `json:"reason"`
}

type versionReq struct {
	Version int           `json:"version"`
	Stages  []model.Stage `json:"stages"`
}

type taskReq struct {
	StudentID string `json:"studentId"`
	Owner     string `json:"owner"`
	Title     string `json:"title"`
	Note      string `json:"note"`
}

func (h *Handler) pause(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Pause(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) resume(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Resume(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	var req submitReq
	if err := decode(r, &req); err != nil || req.AssignmentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "assignmentId 必填"})
		return
	}
	if err := h.svc.SubmitAssignment(r.PathValue("id"), req.AssignmentID, req.Late); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) changeOwner(w http.ResponseWriter, r *http.Request) {
	var req ownerReq
	if err := decode(r, &req); err != nil || req.Owner == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "owner 必填"})
		return
	}
	if err := h.svc.ChangeOwner(r.PathValue("id"), req.Owner, req.Reason); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) courseVersion(w http.ResponseWriter, r *http.Request) {
	var req versionReq
	if err := decode(r, &req); err != nil || len(req.Stages) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "version 与 stages 必填"})
		return
	}
	if err := h.svc.ReplaceCourseVersion(r.PathValue("id"), req.Version, req.Stages); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.State())
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.TasksFor(r.URL.Query().Get("studentId")))
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var req taskReq
	if err := decode(r, &req); err != nil || req.StudentID == "" || req.Title == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "studentId 与 title 必填"})
		return
	}
	task, err := h.svc.CreateTask(req.StudentID, req.Owner, req.Title, req.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) completeTask(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.CompleteTask(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.svc.TasksFor(""))
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := h.svc.ExportProgress(q.Get("q"), q.Get("status"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="training-progress.csv"`)
	_, _ = w.Write(data)
}

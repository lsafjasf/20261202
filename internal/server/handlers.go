package server

import (
	"errors"
	"net/http"

	"metriccaliber/internal/service"
	"metriccaliber/internal/store"
)

func (h *Handler) listMetrics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.db.ListMetrics())
}

func (h *Handler) getMetric(w http.ResponseWriter, r *http.Request) {
	metric, err := h.db.GetMetric(r.PathValue("id"))
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, metric)
}

func (h *Handler) listAssets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.db.ListAssets())
}

func (h *Handler) listChanges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.db.ListChanges())
}

func (h *Handler) getChange(w http.ResponseWriter, r *http.Request) {
	change, err := h.db.GetChange(r.PathValue("id"))
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, change)
}

func (h *Handler) submitChange(w http.ResponseWriter, r *http.Request) {
	var req service.SubmitRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if id := r.URL.Query().Get("metricId"); id != "" {
		req.MetricID = id
	}
	change, err := h.svc.Submit(req)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, change)
}

func (h *Handler) exclude(w http.ResponseWriter, r *http.Request) {
	var req service.ExcludeRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.ChangeID = r.PathValue("id")
	change, err := h.svc.Exclude(req)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, change)
}

func (h *Handler) confirmChange(w http.ResponseWriter, r *http.Request) {
	change, task, err := h.svc.Confirm(r.PathValue("id"))
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"change": change, "reviewTask": task})
}

func (h *Handler) republish(w http.ResponseWriter, r *http.Request) {
	asset, err := h.svc.Republish(r.PathValue("id"))
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (h *Handler) listReviewTasks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.db.ListReviewTasks())
}

func (h *Handler) completeReview(w http.ResponseWriter, r *http.Request) {
	task, err := h.svc.CompleteReviewTask(r.PathValue("id"))
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) mapError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeError(w, http.StatusBadRequest, err)
}

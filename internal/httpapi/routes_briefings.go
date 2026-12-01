package httpapi

import (
	"net/http"

	"briefgen/internal/service"
)

func (h *Handler) listBriefings(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.ListBriefings()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (h *Handler) createBriefing(w http.ResponseWriter, r *http.Request) {
	var in service.CreateBriefingInput
	if !decode(w, r, &in) {
		return
	}
	b, err := h.svc.CreateBriefing(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (h *Handler) getBriefing(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.GetBriefing(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) recomputeBriefing(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.RecomputeBriefing(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

package httpapi

import (
	"net/http"

	"briefgen/internal/service"
)

func (h *Handler) listMaterials(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.ListMaterials()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (h *Handler) createMaterial(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title   string   `json:"title"`
		Summary string   `json:"summary"`
		Tags    []string `json:"tags"`
	}
	if !decode(w, r, &in) {
		return
	}
	mat, err := h.svc.CreateMaterial(service.CreateMaterialInput{
		Title:   in.Title,
		Summary: in.Summary,
		Tags:    in.Tags,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mat)
}

type publishVersionReq struct {
	Version string `json:"version"`
	Note    string `json:"note"`
}

func (h *Handler) publishVersion(w http.ResponseWriter, r *http.Request) {
	var req publishVersionReq
	if !decode(w, r, &req) {
		return
	}
	mat, err := h.svc.PublishVersion(r.PathValue("id"), req.Version, req.Note)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mat)
}

type switchVersionReq struct {
	Version string `json:"version"`
}

func (h *Handler) switchVersion(w http.ResponseWriter, r *http.Request) {
	var req switchVersionReq
	if !decode(w, r, &req) {
		return
	}
	mat, err := h.svc.SwitchVersion(r.PathValue("id"), req.Version)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mat)
}

type statusReq struct {
	Status string `json:"status"`
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request) {
	var req statusReq
	if !decode(w, r, &req) {
		return
	}
	mat, err := h.svc.SetStatus(r.PathValue("id"), req.Status)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mat)
}

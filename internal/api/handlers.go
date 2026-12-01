// Package api 用 Go 标准库 net/http 暴露反馈转需求卡的 HTTP 接口。
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"feedback2card/internal/ai"
	"feedback2card/internal/store"
)

type Handler struct {
	store *store.Store
}

func NewHandler(st *store.Store) *Handler {
	return &Handler{store: st}
}

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/feedbacks", h.listFeedbacks)
	mux.HandleFunc("POST /api/feedbacks", h.ingestFeedback)
	mux.HandleFunc("GET /api/feedbacks/{id}", h.getFeedback)
	mux.HandleFunc("POST /api/feedbacks/{id}/analyze", h.analyzeFeedback)
	mux.HandleFunc("POST /api/feedbacks/{id}/cards", h.createCard)

	mux.HandleFunc("GET /api/cards", h.listCards)
	mux.HandleFunc("GET /api/cards/{id}", h.getCard)
	mux.HandleFunc("PUT /api/cards/{id}", h.updateCard)
	mux.HandleFunc("GET /api/cards/{id}/history", h.cardHistory)
}

func (h *Handler) listFeedbacks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.ListFeedbacks())
}

type ingestRequest struct {
	Content string `json:"content"`
	Channel string `json:"channel"`
	UserID  string `json:"user_id"`
	Excerpt string `json:"excerpt"`
}

func (h *Handler) ingestFeedback(w http.ResponseWriter, r *http.Request) {
	var req ingestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if req.Content == "" || req.Channel == "" {
		writeError(w, http.StatusBadRequest, "content 和 channel 为必填项")
		return
	}
	if req.Excerpt == "" {
		req.Excerpt = req.Content
	}
	result, err := h.store.IngestFeedback(req.Content, req.Channel, req.UserID, req.Excerpt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	status := http.StatusCreated
	if result.Deduped {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func (h *Handler) getFeedback(w http.ResponseWriter, r *http.Request) {
	fb, err := h.store.GetFeedback(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "反馈不存在")
		return
	}
	writeJSON(w, http.StatusOK, fb)
}

func (h *Handler) analyzeFeedback(w http.ResponseWriter, r *http.Request) {
	fb, err := h.store.GetFeedback(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "反馈不存在")
		return
	}
	writeJSON(w, http.StatusOK, ai.Analyze(fb))
}

func (h *Handler) createCard(w http.ResponseWriter, r *http.Request) {
	var in store.CardInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if in.ProblemDescription == "" {
		writeError(w, http.StatusBadRequest, "problem_description 为必填项")
		return
	}
	card, err := h.store.CreateCard(r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "反馈不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, card)
}

func (h *Handler) listCards(w http.ResponseWriter, r *http.Request) {
	poolOnly := r.URL.Query().Get("pool") == "true"
	writeJSON(w, http.StatusOK, h.store.ListCards(poolOnly))
}

func (h *Handler) getCard(w http.ResponseWriter, r *http.Request) {
	card, err := h.store.GetCard(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "需求卡不存在")
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (h *Handler) updateCard(w http.ResponseWriter, r *http.Request) {
	var in store.CardInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	card, err := h.store.UpdateCard(r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "需求卡不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (h *Handler) cardHistory(w http.ResponseWriter, r *http.Request) {
	card, err := h.store.GetCard(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "需求卡不存在")
		return
	}
	writeJSON(w, http.StatusOK, card.History)
}

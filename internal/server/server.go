package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"invoiceaudit/internal/store"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(st *store.Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/invoices", s.handleUpload)
	s.mux.HandleFunc("POST /api/invoices/{id}/recheck", s.handleRecheckOne)
	s.mux.HandleFunc("POST /api/invoices/{id}/reviews", s.handleReview)
	s.mux.HandleFunc("GET /api/suppliers", s.handleListSuppliers)
	s.mux.HandleFunc("POST /api/suppliers", s.handleSupplierCreate)
	s.mux.HandleFunc("PUT /api/suppliers/{id}", s.handleSupplierUpdate)
	s.mux.HandleFunc("GET /api/policies", s.handleListPolicies)
	s.mux.HandleFunc("POST /api/policies", s.handlePolicyCreate)
	s.mux.HandleFunc("POST /api/recheck-all", s.handleRecheckAll)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return false
	}
	return true
}

func isNotFound(err error) bool {
	return errors.Is(err, store.ErrNotFound)
}

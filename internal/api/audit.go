package api

import (
	"net/http"
	"strconv"

	"csvquality/internal/model"
)

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	s.readJSON(w, r, func(st *model.State) (any, error) {
		if _, err := datasetFromState(st, id); err != nil {
			return nil, err
		}
		events := make([]model.AuditEvent, 0)
		for i := len(st.Audit) - 1; i >= 0 && len(events) < limit; i-- {
			if st.Audit[i].DatasetID == id {
				events = append(events, st.Audit[i])
			}
		}
		return map[string]any{"events": events, "total": len(st.Audit)}, nil
	})
}

func (s *Server) handleModelCalls(w http.ResponseWriter, r *http.Request) {
	datasetID := r.URL.Query().Get("datasetId")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	s.readJSON(w, r, func(st *model.State) (any, error) {
		calls := make([]model.ModelCall, 0)
		for i := len(st.ModelCalls) - 1; i >= 0 && len(calls) < limit; i-- {
			if datasetID != "" && st.ModelCalls[i].DatasetID != datasetID {
				continue
			}
			calls = append(calls, st.ModelCalls[i])
		}
		return map[string]any{"calls": calls}, nil
	})
}

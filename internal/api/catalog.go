package api

import "net/http"

import "hypocheck/internal/model"

type catalogMetric struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Unit     string    `json:"unit"`
	History  []float64 `json:"history"`
	Upstream []string  `json:"upstream"`
	Computed bool      `json:"computed"`
}

func (s *Server) getCatalog(w http.ResponseWriter, r *http.Request) {
	metrics := model.Catalog()
	out := make([]catalogMetric, 0, len(metrics))
	for _, m := range metrics {
		out = append(out, catalogMetric{
			Key:      m.Key,
			Label:    m.Label,
			Unit:     m.Unit,
			History:  append([]float64{}, m.History...),
			Upstream: append([]string{}, m.Upstream...),
			Computed: m.Compute != nil,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

package server

import (
	"net/http"
	"time"

	"invoiceaudit/internal/check"
	"invoiceaudit/internal/domain"
)

type policyRequest struct {
	MinAmount       float64 `json:"minAmount"`
	MaxAmount       float64 `json:"maxAmount"`
	AllowedDateDays int     `json:"allowedDateDays"`
	Notes           string  `json:"notes"`
}

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	var policies []domain.Policy
	s.store.View(func(d *domain.StoreData) {
		policies = append([]domain.Policy(nil), d.Policies...)
	})
	writeJSON(w, http.StatusOK, policies)
}

// handlePolicyCreate publishes a new policy version. Old versions stay in the
// history (and inside review evidence); every invoice is re-checked against
// the new version because amount/date rules apply to all of them.
func (s *Server) handlePolicyCreate(w http.ResponseWriter, r *http.Request) {
	var req policyRequest
	if !decode(w, r, &req) {
		return
	}
	if req.MinAmount < 0 || req.MaxAmount <= 0 || req.MaxAmount < req.MinAmount {
		writeError(w, http.StatusBadRequest, "金额上下限无效，需满足 0 <= minAmount <= maxAmount")
		return
	}
	if req.AllowedDateDays <= 0 {
		writeError(w, http.StatusBadRequest, "allowedDateDays 必须为正整数")
		return
	}

	now := time.Now().UTC()
	var created domain.Policy
	err := s.store.Mutate(func(d *domain.StoreData) error {
		last := d.Policies[len(d.Policies)-1]
		created = domain.Policy{
			ID:              s.store.NextPolicyID(),
			Version:         last.Version + 1,
			MinAmount:       req.MinAmount,
			MaxAmount:       req.MaxAmount,
			AllowedDateDays: req.AllowedDateDays,
			Notes:           req.Notes,
			UpdatedAt:       now,
		}
		d.Policies = append(d.Policies, created)
		check.All(d, now)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

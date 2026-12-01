package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"invoiceaudit/internal/check"
	"invoiceaudit/internal/domain"
	"invoiceaudit/internal/store"
)

type supplierRequest struct {
	Name           string   `json:"name"`
	Aliases        []string `json:"aliases"`
	Status         string   `json:"status"`
	DailyLimit     float64  `json:"dailyLimit"`
	ContractExpiry string   `json:"contractExpiry"`
}

func (s *Server) handleListSuppliers(w http.ResponseWriter, r *http.Request) {
	var suppliers []domain.Supplier
	s.store.View(func(d *domain.StoreData) {
		suppliers = append([]domain.Supplier(nil), d.Suppliers...)
	})
	writeJSON(w, http.StatusOK, suppliers)
}

func (s *Server) handleSupplierCreate(w http.ResponseWriter, r *http.Request) {
	var req supplierRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "供应商名称不能为空")
		return
	}
	if req.Status == "" {
		req.Status = "active"
	}

	now := time.Now().UTC()
	var created domain.Supplier
	err := s.store.Mutate(func(d *domain.StoreData) error {
		created = domain.Supplier{
			ID:             s.store.NextSupplierID(),
			Name:           strings.TrimSpace(req.Name),
			Aliases:        cleanAliases(req.Aliases),
			Status:         req.Status,
			DailyLimit:     req.DailyLimit,
			ContractExpiry: req.ContractExpiry,
			Version:        1,
			UpdatedAt:      now,
		}
		d.Suppliers = append(d.Suppliers, created)
		// A new supplier may turn previously unknown merchants into known ones.
		check.All(d, now)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleSupplierUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req supplierRequest
	if !decode(w, r, &req) {
		return
	}
	now := time.Now().UTC()
	var updated domain.Supplier
	err := s.store.Mutate(func(d *domain.StoreData) error {
		idx := -1
		for i := range d.Suppliers {
			if d.Suppliers[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return store.ErrNotFound
		}
		sup := d.Suppliers[idx]
		sup.Name = strings.TrimSpace(firstNonEmpty(req.Name, sup.Name))
		if len(req.Aliases) > 0 {
			sup.Aliases = cleanAliases(req.Aliases)
		}
		if req.Status != "" {
			sup.Status = req.Status
		}
		if req.DailyLimit > 0 {
			sup.DailyLimit = req.DailyLimit
		}
		if req.ContractExpiry != "" {
			sup.ContractExpiry = req.ContractExpiry
		}
		sup.Version++
		sup.UpdatedAt = now
		d.Suppliers[idx] = sup
		updated = sup

		// Re-check only invoices that reference this supplier by name/alias, or
		// that already matched it. Other invoices cannot be affected.
		for i := range d.Invoices {
			inv := &d.Invoices[i]
			if inv.MatchedTo == id || nameOrAliasMatches(sup, inv.Merchant) {
				if _, err := check.One(d, inv.ID, now); err != nil {
					return err
				}
			}
		}
		// Second pass fixes cross-record rules inside the affected groups.
		check.All(d, now)
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "供应商不存在: "+id)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func cleanAliases(in []string) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		a = strings.TrimSpace(a)
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

func nameOrAliasMatches(sup domain.Supplier, merchant string) bool {
	if sup.Name == merchant {
		return true
	}
	for _, a := range sup.Aliases {
		if a == merchant {
			return true
		}
	}
	return false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

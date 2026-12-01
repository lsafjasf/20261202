package server

import (
	"errors"
	"net/http"
	"time"

	"invoiceaudit/internal/check"
	"invoiceaudit/internal/domain"
	"invoiceaudit/internal/mockmodel"
	"invoiceaudit/internal/store"
)

type uploadRequest struct {
	Text string `json:"text"`
}

type reviewRequest struct {
	Decision string `json:"decision"`
	Reviewer string `json:"reviewer"`
	Note     string `json:"note"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	var req uploadRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Text == "" {
		writeError(w, http.StatusBadRequest, "发票文本不能为空")
		return
	}

	now := time.Now().UTC()
	var created domain.Invoice
	err := s.store.Mutate(func(d *domain.StoreData) error {
		inv := domain.Invoice{
			ID:         s.store.NextInvoiceID(),
			RawText:    req.Text,
			Currency:   "CNY",
			Status:     domain.StatusPending,
			UploadedAt: now,
		}
		parsed, perr := mockmodel.Parse(req.Text)
		if perr != nil {
			inv.ParseOK = false
			inv.ParseError = perr.Error()
		} else {
			inv.ParseOK = true
			inv.Merchant = parsed.Merchant
			inv.Amount = parsed.Amount
			inv.Currency = parsed.Currency
			inv.InvoiceDate = parsed.InvoiceDate
			inv.InvoiceNo = parsed.InvoiceNo
		}
		d.Invoices = append(d.Invoices, inv)
		// Re-run all checks so duplicate/daily-total groups see the new invoice.
		check.All(d, now)
		got, err := store.FindInvoice(d, inv.ID)
		if err != nil {
			return err
		}
		created = *got
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleRecheckOne(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	var updated domain.Invoice
	err := s.store.Mutate(func(d *domain.StoreData) error {
		// Two passes: refresh this invoice, then cross-record groups that may
		// reference it (duplicates, supplier daily totals).
		if _, err := check.One(d, id, now); err != nil {
			return err
		}
		check.All(d, now)
		got, err := store.FindInvoice(d, id)
		if err != nil {
			return err
		}
		updated = *got
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRecheckAll(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	err := s.store.Mutate(func(d *domain.StoreData) error {
		check.All(d, now)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req reviewRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Decision != domain.DecisionAccept && req.Decision != domain.DecisionReject {
		writeError(w, http.StatusBadRequest, "decision 必须是 accept 或 reject")
		return
	}
	if req.Reviewer == "" {
		writeError(w, http.StatusBadRequest, "审核人不能为空")
		return
	}

	now := time.Now().UTC()
	var updated domain.Invoice
	err := s.store.Mutate(func(d *domain.StoreData) error {
		inv, err := store.FindInvoice(d, id)
		if err != nil {
			return err
		}
		openIDs := make([]string, 0)
		for _, iss := range inv.Issues {
			if iss.Status == domain.IssueOpen {
				openIDs = append(openIDs, iss.ID)
			}
		}
		review := domain.Review{
			ID:          s.store.NextReviewID(),
			Decision:    req.Decision,
			Reviewer:    req.Reviewer,
			Note:        req.Note,
			At:          now,
			PolicyVer:   inv.PolicyVer,
			SupplierVer: inv.SupplierVer,
			Evidence: domain.ReviewEvidence{
				InvoiceSnapshot: *inv,
				PolicySnapshot:  store.CurrentPolicy(d),
				Suppliers:       append([]domain.Supplier(nil), d.Suppliers...),
				OpenIssueIDs:    openIDs,
			},
		}
		inv.ReviewLog = append(inv.ReviewLog, review)
		// The new decision supersedes any needs_recheck flag; issues themselves
		// remain open/closed exactly as the reviewer saw them in the evidence.
		if req.Decision == domain.DecisionAccept {
			inv.Status = domain.StatusAccepted
		} else {
			inv.Status = domain.StatusRejected
		}
		updated = *inv
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, updated)
}

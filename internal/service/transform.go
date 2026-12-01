package service

import (
	"fmt"

	"expenseclassifier/internal/classifier"
	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

func hashOf(row *domain.Row) string {
	return classifier.InputHash(row.Merchant, row.Desc, row.Amount, row.Currency, row.Date)
}

// SplitPart is one requested piece of an expense split.
type SplitPart struct {
	Amount   float64 `json:"amount"`
	Category string  `json:"category"`
	Project  string  `json:"project"`
	Reason   string  `json:"reason"`
}

// SplitRequest splits one unlocked row into multiple child rows.
type SplitRequest struct {
	RowID string      `json:"rowId"`
	Parts []SplitPart `json:"parts"`
}

// SplitRow replaces an unlocked expense with classified children. Confirmed
// rows cannot be split because their evidence must remain intact.
func (s *Service) SplitRow(req SplitRequest) (store.State, error) {
	return s.store.Mutate(func(st *store.State) error {
		parent := store.FindRow(st, req.RowID)
		if parent == nil {
			return store.ErrNotFound
		}
		if parent.Locked() {
			return store.ErrLocked
		}
		if parent.Status != domain.StatusPending {
			return errInvalid("只有待确认行可以拆分")
		}
		if len(req.Parts) < 2 {
			return errInvalid("拆分至少需要两个部分")
		}
		var total float64
		for _, part := range req.Parts {
			if part.Amount <= 0 {
				return errInvalid("拆分金额必须为正数")
			}
			total += part.Amount
		}
		if abs(total-parent.Amount) > 0.01 {
			return errInvalid("拆分金额合计必须等于原始金额")
		}

		parent.Status = domain.StatusSplit
		parent.History = append(parent.History, parent.Suggestion)
		parent.UpdatedAt = store.Now()

		for _, part := range req.Parts {
			child := &domain.Row{
				ID:       nextRowID(st),
				Merchant: parent.Merchant,
				Desc:     parent.Desc + "（拆分）",
				Amount:   part.Amount,
				Currency: parent.Currency,
				Date:     parent.Date,
				TxnType:  domain.TxnSplit,
				Status:   domain.StatusPending,
				ParentID: parent.ID,
				Suggestion: domain.Suggestion{
					Category: part.Category,
					Project:  part.Project,
					Basis:    "人工拆分",
					Reason:   part.Reason,
					Source:   domain.SourceManual,
					Score:    1.0,
					RuleVer:  st.Rules.Version,
				},
				UpdatedAt: store.Now(),
			}
			parent.ChildIDs = append(parent.ChildIDs, child.ID)
			st.Rows = append(st.Rows, child)
		}
		return nil
	})
}

// RefundRequest reverses an expense with a negative refund row.
type RefundRequest struct {
	RowID  string  `json:"rowId"`
	Amount float64 `json:"amount"`
	Reason string  `json:"reason"`
}

// AddRefund creates a refund (negative amount) classified against current rules
// and marks the original as reversed. Confirmed originals keep their evidence;
// the reversal simply links to them.
func (s *Service) AddRefund(req RefundRequest) (store.State, error) {
	return s.store.Mutate(func(st *store.State) error {
		origin := store.FindRow(st, req.RowID)
		if origin == nil {
			return store.ErrNotFound
		}
		if req.Amount <= 0 {
			return errInvalid("退款金额必须为正数")
		}

		refund := &domain.Row{
			ID:         nextRowID(st),
			Merchant:   origin.Merchant,
			Desc:       origin.Desc + "（退款冲正）",
			Amount:     -req.Amount,
			Currency:   origin.Currency,
			Date:       store.Now()[:10],
			TxnType:    domain.TxnRefund,
			Status:     domain.StatusPending,
			RefundOfID: origin.ID,
			UpdatedAt:  store.Now(),
		}
		refund.Suggestion = s.classifier.Classify(refund.Merchant, refund.Desc, -req.Amount)
		if req.Reason != "" {
			refund.Suggestion.Basis = "退款冲正"
			refund.Suggestion.Reason = req.Reason
		}
		origin.RefundIDs = append(origin.RefundIDs, refund.ID)
		if !origin.Locked() {
			origin.Status = domain.StatusReversed
		}
		origin.UpdatedAt = store.Now()
		st.Rows = append(st.Rows, refund)
		return nil
	})
}

func nextRowID(st *store.State) string {
	id := fmt.Sprintf("row_%04d", st.NextSeq)
	st.NextSeq++
	return id
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

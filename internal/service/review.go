package service

import (
	"bytes"

	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

func bytesReader(raw []byte) *bytes.Reader { return bytes.NewReader(raw) }

// EditRequest carries a per-row manual correction.
type EditRequest struct {
	Category string `json:"category"`
	Project  string `json:"project"`
	Reason   string `json:"reason"`
}

// EditRow applies a manual correction to an unlocked row. The previous
// machine suggestion is kept in History for audit.
func (s *Service) EditRow(id string, req EditRequest) (store.State, error) {
	return s.store.Mutate(func(st *store.State) error {
		row := store.FindRow(st, id)
		if row == nil {
			return store.ErrNotFound
		}
		if row.Locked() {
			return store.ErrLocked
		}
		row.History = append(row.History, row.Suggestion)
		row.Suggestion = domain.Suggestion{
			Category: req.Category,
			Project:  req.Project,
			Basis:    "人工修改",
			Reason:   req.Reason,
			Source:   domain.SourceManual,
			Score:    1.0,
			RuleVer:  st.Rules.Version,
		}
		row.UpdatedAt = store.Now()
		return nil
	})
}

// ConfirmRequest identifies rows to lock together as one undoable batch.
type ConfirmRequest struct {
	RowIDs []string `json:"rowIds"`
	Note   string   `json:"note"`
}

// ConfirmRows locks the given pending rows and snapshots their evidence.
// Already-confirmed rows are skipped instead of failing the whole batch.
func (s *Service) ConfirmRows(req ConfirmRequest) (store.State, int, error) {
	locked := 0
	out, err := s.store.Mutate(func(st *store.State) error {
		batch := &domain.ConfirmBatch{ID: store.NewID("batch"), CreatedAt: store.Now(), Note: req.Note}
		for _, id := range req.RowIDs {
			row := store.FindRow(st, id)
			if row == nil || row.Locked() {
				continue
			}
			if row.Status != domain.StatusPending {
				continue
			}
			row.Status = domain.StatusConfirmed
			row.Evidence = &domain.Evidence{
				Snapshot:      row.Suggestion,
				InputHash:     hashOf(row),
				ConfirmedAt:   store.Now(),
				ConfirmBatch:  batch.ID,
				ManualEdit:    row.Suggestion.Source == domain.SourceManual,
				OriginalMerch: row.Merchant,
				OriginalDesc:  row.Desc,
				OriginalAmt:   row.Amount,
			}
			row.BatchIDs = append(row.BatchIDs, batch.ID)
			batch.RowIDs = append(batch.RowIDs, row.ID)
			row.UpdatedAt = store.Now()
			locked++
		}
		if len(batch.RowIDs) > 0 {
			st.Batches = append(st.Batches, batch)
		}
		return nil
	})
	if err != nil {
		return out, 0, err
	}
	return out, locked, nil
}

// UndoBatch releases every still-intact row from a confirmed batch. Rows that
// have since been split or reversed are skipped; the batch is marked undone.
func (s *Service) UndoBatch(batchID string) (store.State, int, error) {
	restored := 0
	out, err := s.store.Mutate(func(st *store.State) error {
		var batch *domain.ConfirmBatch
		for _, b := range st.Batches {
			if b.ID == batchID {
				batch = b
			}
		}
		if batch == nil {
			return store.ErrNotFound
		}
		for _, id := range batch.RowIDs {
			row := store.FindRow(st, id)
			if row == nil || row.Status != domain.StatusConfirmed {
				continue
			}
			if row.Evidence == nil || row.Evidence.ConfirmBatch != batchID {
				continue
			}
			row.Suggestion = row.Evidence.Snapshot
			row.Evidence = nil
			row.Status = domain.StatusPending
			row.UpdatedAt = store.Now()
			restored++
		}
		batch.Undone = true
		return nil
	})
	if err != nil {
		return out, 0, err
	}
	return out, restored, nil
}

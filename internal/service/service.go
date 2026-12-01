package service

import (
	"fmt"

	"expenseclassifier/internal/classifier"
	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

// Service holds all business rules on top of the JSON store.
type Service struct {
	store      *store.Store
	classifier *classifier.Classifier
}

func New(st *store.Store) *Service {
	snap := st.Snapshot()
	return &Service{store: st, classifier: classifier.New(snap.Rules)}
}

// State returns a deep-copied snapshot for read/serialization.
func (s *Service) State() store.State {
	return s.store.Snapshot()
}

// Import parses records and classifies every new row. Existing inputs with the
// same hash are skipped so re-imports do not create duplicate work.
func (s *Service) Import(filename string, raw []byte) (store.State, []string, error) {
	records, err := classifier.ParseCSV(bytesReader(raw))
	if err != nil {
		return store.State{}, nil, err
	}
	var skipped []string
	_, err = s.store.Mutate(func(st *store.State) error {
		s.classifier = classifier.New(st.Rules)
		meta := store.ImportMeta{ID: store.NewID("imp"), Filename: filename, At: store.Now()}
		for _, rec := range records {
			hash := classifier.InputHash(rec.Merchant, rec.Desc, rec.Amount, rec.Currency, rec.Date)
			if exists(st, hash) {
				skipped = append(skipped, fmt.Sprintf("第 %d 行已存在，跳过", rec.Line))
				continue
			}
			row := newRow(st, rec)
			row.Suggestion = s.classifier.Classify(rec.Merchant, rec.Desc, rec.Amount)
			row.Status = domain.StatusPending
			st.Rows = append(st.Rows, row)
			meta.RowIDs = append(meta.RowIDs, row.ID)
		}
		if len(meta.RowIDs) > 0 {
			st.Imports = append(st.Imports, meta)
		}
		return nil
	})
	return s.store.Snapshot(), skipped, err
}

func newRow(st *store.State, rec classifier.RawRecord) *domain.Row {
	return &domain.Row{
		ID:        nextRowID(st),
		Merchant:  rec.Merchant,
		Desc:      rec.Desc,
		Amount:    rec.Amount,
		Currency:  rec.Currency,
		Date:      rec.Date,
		TxnType:   domain.TxnExpense,
		Status:    domain.StatusPending,
		UpdatedAt: store.Now(),
	}
}

func exists(st *store.State, hash string) bool {
	for _, row := range st.Rows {
		if row.Evidence != nil && row.Evidence.InputHash == hash {
			return true
		}
		if classifier.InputHash(row.Merchant, row.Desc, row.Amount, row.Currency, row.Date) == hash {
			return true
		}
	}
	return false
}

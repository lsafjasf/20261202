package service

import (
	"strconv"
	"strings"

	"expenseclassifier/internal/classifier"
	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

// RecomputeResult summarizes a rule-version-driven recalculation.
type RecomputeResult struct {
	RuleVersion   string `json:"ruleVersion"`
	Recomputed    int    `json:"recomputed"`
	SkippedLock   int    `json:"skippedLocked"`
	SkippedManual int    `json:"skippedManual"`
}

// Recompute re-runs the classifier on every unlocked pending/split/reversed
// row. Confirmed rows are never touched: their evidence snapshot stays intact.
func (s *Service) Recompute() (RecomputeResult, store.State, error) {
	res := RecomputeResult{}
	out, err := s.store.Mutate(func(st *store.State) error {
		s.classifier = classifier.New(st.Rules)
		res.RuleVersion = st.Rules.Version
		for _, row := range st.Rows {
			if row.Locked() {
				res.SkippedLock++
				continue
			}
			if row.Status == domain.StatusSplit ||
				row.Suggestion.Source == domain.SourceManual {
				res.SkippedManual++
				continue
			}
			row.History = append(row.History, row.Suggestion)
			row.Suggestion = s.classifier.Classify(row.Merchant, row.Desc, row.Amount)
			row.UpdatedAt = store.Now()
			res.Recomputed++
		}
		return nil
	})
	return res, out, err
}

// UpdateRules installs a new rule set, bumps its version and recomputes only
// unlocked rows. Manual edits on pending rows are preserved in History.
func (s *Service) UpdateRules(rules domain.RuleSet) (RecomputeResult, store.State, error) {
	_, err := s.store.Mutate(func(st *store.State) error {
		rules.Version = bumpVersion(st.Rules.Version)
		rules.UpdatedAt = store.Now()
		st.Rules = rules
		return nil
	})
	if err != nil {
		return RecomputeResult{}, store.State{}, err
	}
	return s.Recompute()
}

func bumpVersion(current string) string {
	if strings.HasPrefix(current, "v") {
		if n, err := strconv.Atoi(strings.TrimPrefix(current, "v")); err == nil {
			return "v" + strconv.Itoa(n+1)
		}
	}
	return "v2"
}

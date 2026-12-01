package check

import (
	"fmt"
	"time"

	"invoiceaudit/internal/domain"
)

func currentPolicy(data *domain.StoreData) domain.Policy {
	return data.Policies[len(data.Policies)-1]
}

// One re-runs every rule for one invoice, reconciles its issues, and updates
// its lifecycle status. Review history is never touched.
func One(data *domain.StoreData, invoiceID string, now time.Time) (*domain.Invoice, error) {
	inv, err := findInvoice(data, invoiceID)
	if err != nil {
		return nil, err
	}
	runChecks(data, inv, now)
	return inv, nil
}

// All re-runs checks for every invoice in two passes. The first pass refreshes
// per-invoice rules; the second recomputes cross-record rules (duplicates,
// supplier daily totals) so affected groups converge together.
func All(data *domain.StoreData, now time.Time) {
	for i := range data.Invoices {
		runChecks(data, &data.Invoices[i], now)
	}
	for i := range data.Invoices {
		inv := &data.Invoices[i]
		inv.Issues = reconcile(inv, evaluate(data, inv, now), data, now)
		updateStatus(inv)
	}
}

func runChecks(data *domain.StoreData, inv *domain.Invoice, now time.Time) {
	policy := currentPolicy(data)
	inv.PolicyVer = policy.Version
	if sup := matchSupplier(data.Suppliers, inv.Merchant); sup != nil {
		inv.SupplierVer = sup.Version
		inv.MatchedTo = sup.ID
	} else {
		inv.SupplierVer = 0
		inv.MatchedTo = ""
	}
	inv.Issues = reconcile(inv, evaluate(data, inv, now), data, now)
	inv.LastCheckAt = now
	updateStatus(inv)
}

// reconcile keeps the audit trail: resolved historical issues stay on record,
// unchanged open issues keep their identity, and genuinely new problems get new
// IDs. The duplicate rule additionally keys on the related invoice set because
// its membership can change.
func reconcile(inv *domain.Invoice, descs []descriptor, data *domain.StoreData, now time.Time) []domain.Issue {
	policy := currentPolicy(data)
	supVer := 0
	if sup := matchSupplier(data.Suppliers, inv.Merchant); sup != nil {
		supVer = sup.Version
	}

	openByCode := map[string]*domain.Issue{}
	for i := range inv.Issues {
		if inv.Issues[i].Status == domain.IssueOpen {
			openByCode[inv.Issues[i].Code] = &inv.Issues[i]
		}
	}

	carriedIDs := map[string]bool{}
	var fresh []domain.Issue
	for _, desc := range descs {
		if existing, ok := openByCode[desc.code]; ok && issueMatches(existing, desc) {
			existing.PolicyVer = policy.Version
			existing.SupplierVer = supVer
			carriedIDs[existing.ID] = true
			fresh = append(fresh, *existing)
			continue
		}
		data.Counters.Issue++
		fresh = append(fresh, domain.Issue{
			ID:          fmt.Sprintf("ISS-%04d", data.Counters.Issue),
			Code:        desc.code,
			Field:       desc.field,
			Message:     desc.message,
			Status:      domain.IssueOpen,
			RelatedIDs:  desc.relatedIDs,
			PolicyVer:   policy.Version,
			SupplierVer: supVer,
			OpenedAt:    now,
		})
	}

	var result []domain.Issue
	for _, iss := range inv.Issues {
		if iss.Status == domain.IssueResolved {
			result = append(result, iss)
			continue
		}
		if carriedIDs[iss.ID] {
			continue
		}
		iss.Status = domain.IssueResolved
		iss.ResolvedAt = now
		if descForCode(descs, iss.Code) != nil {
			iss.ResolveReason = "重新检查：问题内容或关联记录已变化，旧问题关闭并以新问题替代"
		} else {
			iss.ResolveReason = "重新检查：触发该问题的条件已消除"
		}
		result = append(result, iss)
	}
	return append(result, fresh...)
}

func issueMatches(iss *domain.Issue, desc descriptor) bool {
	if iss.Code != desc.code {
		return false
	}
	if desc.code == domain.CheckDuplicate {
		return joinIDs(iss.RelatedIDs) == joinIDs(desc.relatedIDs)
	}
	return iss.Field == desc.field
}

func updateStatus(inv *domain.Invoice) {
	hasOpen := false
	for _, iss := range inv.Issues {
		if iss.Status == domain.IssueOpen {
			hasOpen = true
			break
		}
	}
	switch {
	case len(inv.ReviewLog) == 0:
		inv.Status = domain.StatusPending
	case hasOpen:
		// A human decision exists but a later check found new problems.
		inv.Status = domain.StatusNeedsRecheck
	default:
		// No open issues: keep the most recent human decision.
		last := inv.ReviewLog[len(inv.ReviewLog)-1].Decision
		if last == domain.DecisionAccept {
			inv.Status = domain.StatusAccepted
		} else {
			inv.Status = domain.StatusRejected
		}
	}
}

func findInvoice(data *domain.StoreData, id string) (*domain.Invoice, error) {
	for i := range data.Invoices {
		if data.Invoices[i].ID == id {
			return &data.Invoices[i], nil
		}
	}
	return nil, fmt.Errorf("invoice %s not found", id)
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

func descForCode(descs []descriptor, code string) *descriptor {
	for i := range descs {
		if descs[i].code == code {
			return &descs[i]
		}
	}
	return nil
}

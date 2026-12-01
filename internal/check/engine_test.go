package check

import (
	"testing"
	"time"

	"invoiceaudit/internal/domain"
)

func fixedClock() time.Time {
	return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
}

func baseData() *domain.StoreData {
	now := fixedClock()
	return &domain.StoreData{
		Suppliers: []domain.Supplier{
			{ID: "S001", Name: "云岭科技", Aliases: []string{"云岭"}, Status: "active", DailyLimit: 5000, ContractExpiry: "2027-12-31", Version: 1, UpdatedAt: now},
			{ID: "S003", Name: "星河差旅", Status: "suspended", DailyLimit: 8000, Version: 1, UpdatedAt: now},
		},
		Policies: []domain.Policy{
			{ID: "P001", Version: 1, MinAmount: 1, MaxAmount: 10000, AllowedDateDays: 90, UpdatedAt: now},
		},
		Invoices: []domain.Invoice{
			{ID: "INV-0001", ParseOK: true, Merchant: "云岭科技", Amount: 3200, Currency: "CNY", InvoiceDate: "2026-11-20", InvoiceNo: "A-1", Status: domain.StatusPending, UploadedAt: now},
			{ID: "INV-0002", ParseOK: true, Merchant: "星河差旅", Amount: 500, Currency: "CNY", InvoiceDate: "2026-11-21", InvoiceNo: "B-1", Status: domain.StatusPending, UploadedAt: now},
			{ID: "INV-0003", ParseOK: true, Merchant: "未知商户", Amount: 500, Currency: "CNY", InvoiceDate: "2026-11-22", InvoiceNo: "C-1", Status: domain.StatusPending, UploadedAt: now},
			{ID: "INV-0004", ParseOK: true, Merchant: "云岭科技", Amount: 3200, Currency: "CNY", InvoiceDate: "2026-11-20", InvoiceNo: "A-2", Status: domain.StatusPending, UploadedAt: now},
		},
	}
}

func openCodes(inv *domain.Invoice) map[string]bool {
	out := map[string]bool{}
	for _, iss := range inv.Issues {
		if iss.Status == domain.IssueOpen {
			out[iss.Code] = true
		}
	}
	return out
}

func TestInitialChecks(t *testing.T) {
	data := baseData()
	All(data, fixedClock())

	inv1 := data.Invoices[0]
	if codes := openCodes(&inv1); !codes[domain.CheckDuplicate] {
		t.Errorf("INV-0001 should be flagged duplicate, got %v", codes)
	}
	inv4 := data.Invoices[3]
	if codes := openCodes(&inv4); !codes[domain.CheckDuplicate] {
		t.Errorf("INV-0004 should be flagged duplicate")
	}
	inv2 := data.Invoices[1]
	if codes := openCodes(&inv2); !codes[domain.CheckMerchantStatus] {
		t.Errorf("suspended supplier should trigger merchant_status, got %v", codes)
	}
	inv3 := data.Invoices[2]
	if codes := openCodes(&inv3); !codes[domain.CheckMerchantKnown] {
		t.Errorf("unknown merchant should trigger merchant_known, got %v", codes)
	}
}

func TestAmountAndDateRules(t *testing.T) {
	data := baseData()
	data.Invoices = append(data.Invoices,
		domain.Invoice{ID: "INV-0005", ParseOK: true, Merchant: "云岭科技", Amount: 20000, InvoiceDate: "2026-11-01", InvoiceNo: "D-1", Status: domain.StatusPending},
		domain.Invoice{ID: "INV-0006", ParseOK: true, Merchant: "云岭科技", Amount: 100, InvoiceDate: "2025-01-01", InvoiceNo: "D-2", Status: domain.StatusPending},
	)
	All(data, fixedClock())
	if !openCodes(findMust(t, data, "INV-0005"))[domain.CheckPolicyAmount] {
		t.Error("over-limit amount should trigger policy_amount_limit")
	}
	if !openCodes(findMust(t, data, "INV-0006"))[domain.CheckDateRange] {
		t.Error("old invoice date should trigger date_range")
	}
}

func TestPolicyVersionRecheckOpensIssueAndKeepsHistory(t *testing.T) {
	data := baseData()
	now := fixedClock()
	// Drop the duplicate partner so this case isolates policy-driven re-checks.
	data.Invoices = data.Invoices[:3]
	All(data, now)

	inv := findMust(t, data, "INV-0001")
	inv.ReviewLog = []domain.Review{{
		ID: "REV-0001", Decision: domain.DecisionAccept, Reviewer: "张三", Note: "首次通过",
		At: now, PolicyVer: 1, SupplierVer: 1,
		Evidence: domain.ReviewEvidence{InvoiceSnapshot: *inv, PolicySnapshot: data.Policies[0]},
	}}
	inv.Status = domain.StatusAccepted

	// Publish a stricter policy: 3200 now exceeds the max amount.
	data.Policies = append(data.Policies, domain.Policy{
		ID: "P002", Version: 2, MinAmount: 1, MaxAmount: 1000, AllowedDateDays: 90, UpdatedAt: now,
	})
	All(data, now)

	inv = findMust(t, data, "INV-0001")
	if inv.Status != domain.StatusNeedsRecheck {
		t.Fatalf("status = %q, want needs_recheck", inv.Status)
	}
	if !openCodes(inv)[domain.CheckPolicyAmount] {
		t.Error("new policy version should open policy_amount_limit issue")
	}
	if len(inv.ReviewLog) != 1 || inv.ReviewLog[0].Note != "首次通过" {
		t.Fatal("historical review conclusion must remain untouched")
	}
	if inv.ReviewLog[0].Evidence.PolicySnapshot.Version != 1 {
		t.Error("evidence snapshot must keep the old policy version")
	}

	// Relax the policy again: the new issue resolves and the original decision surfaces.
	data.Policies = append(data.Policies, domain.Policy{
		ID: "P003", Version: 3, MinAmount: 1, MaxAmount: 10000, AllowedDateDays: 90, UpdatedAt: now,
	})
	All(data, now)
	inv = findMust(t, data, "INV-0001")
	if openCodes(inv)[domain.CheckPolicyAmount] {
		t.Error("policy_amount_limit issue should be resolved after policy relaxes")
	}
	if inv.Status != domain.StatusAccepted {
		t.Errorf("status = %q, want restored accepted", inv.Status)
	}
	var resolvedCount int
	for _, iss := range inv.Issues {
		if iss.Code == domain.CheckPolicyAmount && iss.Status == domain.IssueResolved {
			resolvedCount++
			if iss.ResolveReason == "" {
				t.Error("resolved issue must record a reason")
			}
		}
	}
	if resolvedCount == 0 {
		t.Error("resolved historical issue must remain on record")
	}
}

func TestSupplierUpdateRechecksAffectedInvoice(t *testing.T) {
	data := baseData()
	now := fixedClock()
	All(data, now)

	// Unknown merchant has merchant_known open; registering the supplier fixes it.
	inv3 := findMust(t, data, "INV-0003")
	if !openCodes(inv3)[domain.CheckMerchantKnown] {
		t.Fatal("expected merchant_known issue")
	}
	data.Suppliers = append(data.Suppliers, domain.Supplier{
		ID: "S009", Name: "未知商户", Status: "active", DailyLimit: 100, Version: 1, UpdatedAt: now,
	})
	All(data, now)
	inv3 = findMust(t, data, "INV-0003")
	if openCodes(inv3)[domain.CheckMerchantKnown] {
		t.Error("merchant_known should resolve after supplier registration")
	}
	if !openCodes(inv3)[domain.CheckSupplierAmount] {
		t.Error("new supplier daily limit (100) should flag the 500 invoice")
	}

	// Suspend a previously active supplier: matched invoices get merchant_status.
	for i := range data.Suppliers {
		if data.Suppliers[i].ID == "S001" {
			data.Suppliers[i].Status = "suspended"
			data.Suppliers[i].Version = 2
		}
	}
	All(data, now)
	inv1 := findMust(t, data, "INV-0001")
	if !openCodes(inv1)[domain.CheckMerchantStatus] {
		t.Error("suspended supplier should open merchant_status on matched invoice")
	}
	if inv1.SupplierVer != 2 {
		t.Errorf("supplier version = %d, want 2", inv1.SupplierVer)
	}
}

func TestDuplicateMembershipChangeReconciles(t *testing.T) {
	data := baseData()
	now := fixedClock()
	All(data, now)
	inv1 := findMust(t, data, "INV-0001")
	firstDupID := ""
	for _, iss := range inv1.Issues {
		if iss.Code == domain.CheckDuplicate {
			firstDupID = iss.ID
		}
	}
	if firstDupID == "" {
		t.Fatal("expected duplicate issue")
	}

	// Remove the partner invoice: duplicate condition disappears, issue resolves.
	data.Invoices = data.Invoices[:3]
	All(data, now)
	inv1 = findMust(t, data, "INV-0001")
	for _, iss := range inv1.Issues {
		if iss.ID == firstDupID && iss.Status != domain.IssueResolved {
			t.Fatal("old duplicate issue must be resolved, not deleted")
		}
	}
	if openCodes(inv1)[domain.CheckDuplicate] {
		t.Error("duplicate issue should close when partner is gone")
	}
}

func findMust(t *testing.T, data *domain.StoreData, id string) *domain.Invoice {
	t.Helper()
	inv, err := findInvoice(data, id)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

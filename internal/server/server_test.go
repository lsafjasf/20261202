package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"invoiceaudit/internal/domain"
	"invoiceaudit/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st).Handler())
	t.Cleanup(srv.Close)
	return srv, st
}

func postJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	res, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestUploadReviewAndRecheckFlow(t *testing.T) {
	srv, _ := newTestServer(t)

	status, body := postJSON(t, srv.URL+"/api/invoices", map[string]string{
		"text": "商户: 云岭科技\n发票号: E2E-1\n金额: ￥3,200.00\n开票日期: 2026-11-20",
	})
	if status != http.StatusCreated {
		t.Fatalf("upload status = %d body=%v", status, body)
	}
	invID := body["id"].(string)

	// A reviewer accepts the invoice.
	status, body = postJSON(t, srv.URL+"/api/invoices/"+invID+"/reviews", map[string]string{
		"decision": "accept", "reviewer": "李四", "note": "材料齐全",
	})
	if status != http.StatusCreated {
		t.Fatalf("review status = %d body=%v", status, body)
	}
	if body["status"] != domain.StatusAccepted {
		t.Fatalf("status = %v", body["status"])
	}

	// Publish a stricter policy so the invoice requires re-confirmation.
	status, body = postJSON(t, srv.URL+"/api/policies", map[string]any{
		"minAmount": 1, "maxAmount": 100, "allowedDateDays": 90, "notes": "收紧",
	})
	if status != http.StatusCreated {
		t.Fatalf("policy status = %d body=%v", status, body)
	}

	res, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var snap domain.StoreData
	if err := json.NewDecoder(res.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	var inv domain.Invoice
	for _, candidate := range snap.Invoices {
		if candidate.ID == invID {
			inv = candidate
		}
	}
	if inv.Status != domain.StatusNeedsRecheck {
		t.Fatalf("status = %q, want needs_recheck", inv.Status)
	}
	if len(inv.ReviewLog) != 1 {
		t.Fatal("first review must remain in history")
	}
	evidence := inv.ReviewLog[0].Evidence
	if evidence.PolicySnapshot.Version != 1 {
		t.Error("evidence must snapshot the policy version used at review time")
	}
	if len(evidence.Suppliers) == 0 {
		t.Error("evidence must include supplier snapshot")
	}

	// Reject after recheck: history now has two entries; the first is immutable.
	status, _ = postJSON(t, srv.URL+"/api/invoices/"+invID+"/reviews", map[string]string{
		"decision": "reject", "reviewer": "王五", "note": "超出新限额",
	})
	if status != http.StatusCreated {
		t.Fatalf("second review failed with %d", status)
	}
	res2, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	var snap2 domain.StoreData
	_ = json.NewDecoder(res2.Body).Decode(&snap2)
	for _, candidate := range snap2.Invoices {
		if candidate.ID == invID {
			inv = candidate
		}
	}
	if inv.Status != domain.StatusRejected || len(inv.ReviewLog) != 2 {
		t.Fatalf("status=%q reviews=%d", inv.Status, len(inv.ReviewLog))
	}
	if inv.ReviewLog[0].Decision != "accept" || inv.ReviewLog[0].Reviewer != "李四" {
		t.Error("first review conclusion must not be overwritten")
	}
}

func TestUploadUnparseableInvoice(t *testing.T) {
	srv, _ := newTestServer(t)
	status, body := postJSON(t, srv.URL+"/api/invoices", map[string]string{"text": "没有任何有效字段"})
	if status != http.StatusCreated {
		t.Fatalf("status = %d", status)
	}
	if body["parseOk"] != false {
		t.Fatalf("parseOk = %v, want false", body["parseOk"])
	}
	issues := body["issues"].([]any)
	if len(issues) != 1 {
		t.Fatalf("issues = %v", issues)
	}
	issue := issues[0].(map[string]any)
	if issue["code"] != domain.CheckParse {
		t.Fatalf("issue code = %v", issue["code"])
	}
}

func TestSupplierUpdateTriggersRecheck(t *testing.T) {
	srv, _ := newTestServer(t)
	postJSON(t, srv.URL+"/api/invoices", map[string]string{
		"text": "商户: 北辰办公\n发票号: SUP-1\n金额: ￥100.00\n开票日期: 2026-11-20",
	})

	// Lower the daily limit below the invoice amount.
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/suppliers/S002",
		bytes.NewReader([]byte(`{"dailyLimit":50}`)))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("supplier update status = %d", res.StatusCode)
	}

	resp, err := http.Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var snap domain.StoreData
	_ = json.NewDecoder(resp.Body).Decode(&snap)
	found := false
	for _, inv := range snap.Invoices {
		for _, iss := range inv.Issues {
			if iss.Code == domain.CheckSupplierAmount && iss.Status == domain.IssueOpen {
				found = true
			}
		}
	}
	if !found {
		t.Error("supplier limit update should open supplier_amount_limit issue")
	}
}

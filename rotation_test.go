package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestEnv(t *testing.T) (*Store, *MockGateway) {
	t.Helper()
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.tenants["alpha"] = &Tenant{
		ID: "alpha", Name: "Alpha", Regions: []string{"cn-east", "cn-north"},
		Models: []string{"mock-small"},
		Keys:   []KeyVersion{{Version: 1, Secret: "sk-alpha-v1-x", Status: KeyActive}},
	}
	s.tenants["beta"] = &Tenant{
		ID: "beta", Name: "Beta", Regions: []string{"cn-east", "eu-west"},
		Models: []string{"mock-small"},
		Keys:   []KeyVersion{{Version: 1, Secret: "sk-beta-v1-x", Status: KeyActive}},
	}
	s.mu.Unlock()
	return s, NewMockGateway(nil)
}

func TestRotationSwitchesNewRequestsAndDrainsOld(t *testing.T) {
	s, gw := newTestEnv(t)
	// Simulate an in-flight request on v1.
	s.mu.Lock()
	s.tenants["alpha"].Keys[0].InFlight = 1
	s.mu.Unlock()

	res := rotateTenant(s, gw, "alpha", "ops")
	if !res.OK || res.NewVersion != 2 {
		t.Fatalf("rotation failed: %+v", res)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v1 := s.tenants["alpha"].keyByVersion(1)
	v2 := s.tenants["alpha"].keyByVersion(2)
	if v1.Status != KeyRetiring || v1.InFlight != 1 {
		t.Fatalf("v1 should be retiring with in-flight=1, got %+v", v1)
	}
	if v2.Status != KeyActive {
		t.Fatalf("v2 should be active, got %s", v2.Status)
	}
}

func TestRotationFailureRollsBackOnlyThatTenant(t *testing.T) {
	s, gw := newTestEnv(t)
	gw.SetRegionDown("eu-west", true) // breaks beta only

	results := rotateBatch(s, gw, []string{"alpha", "beta"}, "ops")
	var alphaRes, betaRes RotationResult
	for _, r := range results {
		if r.TenantID == "alpha" {
			alphaRes = r
		} else {
			betaRes = r
		}
	}
	if !alphaRes.OK {
		t.Fatalf("alpha should rotate cleanly: %+v", alphaRes)
	}
	if betaRes.OK || !betaRes.RolledBack {
		t.Fatalf("beta should fail and roll back: %+v", betaRes)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// alpha unaffected by beta's failure; beta still on v1 active.
	if k := s.tenants["alpha"].activeKey(); k.Version != 2 {
		t.Fatalf("alpha active should be v2, got v%d", k.Version)
	}
	b := s.tenants["beta"]
	if k := b.activeKey(); k.Version != 1 {
		t.Fatalf("beta active should stay v1, got v%d", k.Version)
	}
	if k := b.keyByVersion(2); k.Status != KeyRevoked {
		t.Fatalf("beta candidate v2 should be revoked, got %s", k.Status)
	}
	// Failure must be auditable.
	found := false
	for _, ev := range s.audit {
		if ev.TenantID == "beta" && ev.Action == "rotate_failed" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing rotate_failed audit event for beta")
	}
}

func TestRollbackIsRecoveryOnly(t *testing.T) {
	s, gw := newTestEnv(t)
	if r := rotateTenant(s, gw, "alpha", "ops"); !r.OK {
		t.Fatalf("rotate: %+v", r)
	}
	s.mu.Lock()
	s.appendLog(CallLog{ID: "call-1", TenantID: "alpha", KeyVersion: 1, Status: "ok"})
	logCount := len(s.logs)
	s.mu.Unlock()

	res := rollbackTenant(s, "alpha", "ops")
	if !res.OK || res.NewVersion != 1 {
		t.Fatalf("rollback should recover v1: %+v", res)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.tenants["alpha"].activeKey(); k.Version != 1 {
		t.Fatalf("v1 should be active again, got v%d", k.Version)
	}
	if k := s.tenants["alpha"].keyByVersion(2); k.Status != KeyRevoked {
		t.Fatalf("v2 should be revoked after rollback, got %s", k.Status)
	}
	if len(s.logs) != logCount {
		t.Fatal("rollback must not re-open or alter historical requests")
	}
}

func TestTenantIsolationAndMasking(t *testing.T) {
	s, gw := newTestEnv(t)
	srv := &Server{store: s, gw: gw, opsToken: "tok"}
	mux := srv.routes()

	// Tenant beta cannot read anything with alpha's key except its own data.
	req := httptest.NewRequest("GET", "/tenant/config", nil)
	req.Header.Set("X-API-Key", "sk-alpha-v1-x")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("tenant config: %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "beta") || strings.Contains(body, "sk-alpha-v1-x") {
		t.Fatal("tenant view leaks other tenants or raw secrets")
	}
	if !strings.Contains(body, "sha256:") {
		t.Fatal("tenant view should show masked fingerprint")
	}

	// Ops view must never contain raw secrets either.
	req = httptest.NewRequest("GET", "/ops/tenants", nil)
	req.Header.Set("X-Ops-Token", "tok")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ops tenants: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "sk-") {
		t.Fatal("ops view leaks raw key material")
	}

	// A tenant cannot call ops endpoints.
	req = httptest.NewRequest("GET", "/ops/tenants", nil)
	req.Header.Set("X-API-Key", "sk-alpha-v1-x")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tenant must not access ops API, got %d", rec.Code)
	}
}

func TestChatWhitelistAndKeyVersionLease(t *testing.T) {
	s, gw := newTestEnv(t)
	srv := &Server{store: s, gw: gw, opsToken: "tok"}
	mux := srv.routes()

	// Model outside the whitelist is rejected.
	req := httptest.NewRequest("POST", "/v1/chat",
		strings.NewReader(`{"model":"mock-huge","prompt":"hi"}`))
	req.Header.Set("X-API-Key", "sk-alpha-v1-x")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("whitelist should reject, got %d", rec.Code)
	}

	// Allowed model succeeds and is logged with the key version.
	req = httptest.NewRequest("POST", "/v1/chat",
		strings.NewReader(`{"model":"mock-small","prompt":"hi","region":"cn-east"}`))
	req.Header.Set("X-API-Key", "sk-alpha-v1-x")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chat: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["keyVersion"].(float64) != 1 {
		t.Fatalf("expected keyVersion 1, got %v", out["keyVersion"])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.logsFor("alpha")) != 1 || s.tenants["alpha"].Keys[0].InFlight != 0 {
		t.Fatal("call should be logged and lease released")
	}
}

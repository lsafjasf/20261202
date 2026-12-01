package cache

import (
	"path/filepath"
	"strings"
	"testing"

	"semanticcache/internal/knowledge"
	"semanticcache/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	know, err := knowledge.Load(filepath.Join("..", "..", "data", "knowledge.json"))
	if err != nil {
		t.Fatalf("load knowledge: %v", err)
	}
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return New(st, know)
}

func baseReq() store.QueryRequest {
	return store.QueryRequest{
		TenantID: "tenant-a", UserID: "u-alice", Question: "年假怎么申请？",
		ModelVersion: "mock-1.0", IndexID: "kb-main",
		PermScopes: []string{"public", "internal"},
	}
}

func TestMissThenSemanticHitKeepsCitations(t *testing.T) {
	svc := newTestService(t)

	first, err := svc.Answer(baseReq())
	if err != nil {
		t.Fatalf("first answer: %v", err)
	}
	if first.FromCache || len(first.Citations) == 0 {
		t.Fatalf("expected fresh answer with citations, got cache=%v cites=%d", first.FromCache, len(first.Citations))
	}

	req := baseReq()
	req.Question = "请问一下，年假要如何申请呢？" // 同义不同表述
	second, err := svc.Answer(req)
	if err != nil {
		t.Fatalf("second answer: %v", err)
	}
	if !second.FromCache {
		t.Fatalf("expected semantic cache hit, miss reasons: %v", second.MissReasons)
	}
	if second.CacheID != first.CacheID {
		t.Fatalf("expected reuse of %s, got %s", first.CacheID, second.CacheID)
	}
	if len(second.Citations) != len(first.Citations) || second.Citations[0].DocID != first.Citations[0].DocID {
		t.Fatalf("citations must be preserved on cache hit")
	}
}

func TestModelVersionChangeInvalidates(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Answer(baseReq()); err != nil {
		t.Fatal(err)
	}
	req := baseReq()
	req.ModelVersion = "mock-1.1"
	resp, err := svc.Answer(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FromCache {
		t.Fatal("model version change must invalidate cache")
	}
	found := false
	for _, reason := range resp.MissReasons {
		found = found || contains(reason, "模型版本")
	}
	if !found {
		t.Fatalf("expected model-version miss reason, got %v", resp.MissReasons)
	}
}

func TestIndexVersionChangeInvalidates(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Answer(baseReq()); err != nil {
		t.Fatal(err)
	}
	meta := svc.know.File().Indexes["kb-main"]
	meta.Version = "v4"
	svc.know.File().Indexes["kb-main"] = meta

	resp, err := svc.Answer(baseReq())
	if err != nil {
		t.Fatal(err)
	}
	if resp.FromCache {
		t.Fatal("index version change must invalidate cache")
	}
	found := false
	for _, reason := range resp.MissReasons {
		found = found || contains(reason, "索引")
	}
	if !found {
		t.Fatalf("expected index-version miss reason, got %v", resp.MissReasons)
	}
}

func TestTenantHardIsolation(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Answer(baseReq()); err != nil {
		t.Fatal(err)
	}
	req := baseReq()
	req.TenantID = "tenant-b"
	req.UserID = "u-carol"
	resp, err := svc.Answer(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FromCache {
		t.Fatal("another tenant's answer must never be reused")
	}
	found := false
	for _, reason := range resp.MissReasons {
		found = found || contains(reason, "硬隔离")
	}
	if !found {
		t.Fatalf("expected tenant isolation reason, got %v", resp.MissReasons)
	}
}

func TestPermissionSubsetAndScopeRetrieval(t *testing.T) {
	svc := newTestService(t)
	aliceReq := baseReq()
	aliceReq.Question = "费用报销如何提交？"
	aliceResp, err := svc.Answer(aliceReq)
	if err != nil {
		t.Fatal(err)
	}
	if len(aliceResp.Citations) == 0 || !hasScope(aliceResp.Citations[0].Scopes, "internal") {
		t.Fatalf("expected internal-scoped citation, got %+v", aliceResp.Citations)
	}
	// Bob 仅有 public 权限：Alice 写入的 internal 引用缓存不得越权复用。
	req := aliceReq
	req.UserID = "u-bob"
	req.PermScopes = []string{"public"}
	resp, err := svc.Answer(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FromCache {
		t.Fatal("cache requiring internal scope must not be served to public-only user")
	}
	for _, c := range resp.Citations {
		for _, sc := range c.Scopes {
			if sc == "internal" || sc == "confidential" || sc == "hr" {
				t.Fatalf("retrieved citation leaks scope %s", sc)
			}
		}
	}
	found := false
	for _, reason := range resp.MissReasons {
		found = found || strings.Contains(reason, "权限范围")
	}
	if !found {
		t.Fatalf("expected permission miss reason, got %v", resp.MissReasons)
	}
}

func TestRegenerateBypassesCache(t *testing.T) {
	svc := newTestService(t)
	first, _ := svc.Answer(baseReq())
	req := baseReq()
	req.Regenerate = true
	second, err := svc.Answer(req)
	if err != nil {
		t.Fatal(err)
	}
	if second.FromCache || second.CacheID == first.CacheID {
		t.Fatal("regenerate must bypass cache and create a new entry")
	}
	if len(second.Citations) == 0 {
		t.Fatal("regenerated answer must retain citations")
	}
}

func TestLayeredInvalidationOnlyAffectsMatchingScope(t *testing.T) {
	svc := newTestService(t)
	// public 缓存（Bob）
	bob := baseReq()
	bob.UserID = "u-bob"
	bob.PermScopes = []string{"public"}
	pubResp, err := svc.Answer(bob)
	if err != nil {
		t.Fatal(err)
	}
	// internal 缓存（Alice）
	alice := baseReq()
	alice.Question = "费用报销如何提交？"
	aliceResp, err := svc.Answer(alice)
	if err != nil {
		t.Fatal(err)
	}
	if !hasScope(aliceResp.PermScopes, "internal") {
		t.Fatalf("expected internal cache scope, got %v", aliceResp.PermScopes)
	}

	result, err := svc.Invalidate(store.InvalidateRequest{
		TenantID: "tenant-a", PermScopes: []string{"internal"}, Reason: "internal 权限收紧",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 || result.Kept != 1 {
		t.Fatalf("expected 1 removed and 1 kept, got removed=%d kept=%d", result.Removed, result.Kept)
	}
	if _, ok := svc.store.GetEntry(aliceResp.CacheID); ok {
		t.Fatal("internal cache should have been evicted")
	}
	if _, ok := svc.store.GetEntry(pubResp.CacheID); !ok {
		t.Fatal("public-only cache must survive layered invalidation")
	}
}

func TestInvalidationDoesNotCrossTenants(t *testing.T) {
	svc := newTestService(t)
	aResp, _ := svc.Answer(baseReq())
	bReq := baseReq()
	bReq.TenantID = "tenant-b"
	bReq.UserID = "u-carol"
	bResp, err := svc.Answer(bReq)
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.Invalidate(store.InvalidateRequest{
		TenantID: "tenant-a", IndexID: "kb-main", Reason: "租户 A 索引重建",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 {
		t.Fatalf("only tenant-a entry should be removed, got removed=%d", result.Removed)
	}
	if _, ok := svc.store.GetEntry(aResp.CacheID); ok {
		t.Fatal("tenant-a entry should be evicted")
	}
	if _, ok := svc.store.GetEntry(bResp.CacheID); !ok {
		t.Fatal("tenant-b entry must be untouched")
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

func hasScope(scopes []string, want string) bool {
	for _, sc := range scopes {
		if sc == want {
			return true
		}
	}
	return false
}

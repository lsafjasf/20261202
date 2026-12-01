package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gapanalysis/internal/api"
	"gapanalysis/internal/store"
)

type client struct {
	t    *testing.T
	srv  *httptest.Server
	http *http.Client
}

func newClient(t *testing.T) *client {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := api.New(st)
	if _, err := srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &client{t: t, srv: ts, http: ts.Client()}
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.srv.URL+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return resp.StatusCode, data
}

func TestBootstrapAndStaticFrontend(t *testing.T) {
	c := newClient(t)
	status, boot := c.do("GET", "/api/bootstrap", nil)
	if status != 200 {
		t.Fatalf("bootstrap status=%d", status)
	}
	latest, ok := boot["latest"].(map[string]any)
	if !ok || latest["id"] != "rpt-0001" {
		t.Fatalf("expected seeded rpt-0001, got %v", boot["latest"])
	}

	resp, err := c.http.Get(c.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	idx, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(idx), "内容主题缺口分析工作台") {
		t.Fatalf("index.html not served correctly: %d", resp.StatusCode)
	}
	for _, asset := range []string{"/app.js", "/styles.css"} {
		r, err := c.http.Get(c.srv.URL + asset)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("%s status=%d", asset, r.StatusCode)
		}
	}
}

func TestImportRetainsSnapshots(t *testing.T) {
	c := newClient(t)
	status, res := c.do("POST", "/api/articles/import", map[string]any{
		"source": "test",
		"text":   "客户成功体系搭建：续约率与续费流程实践",
	})
	if status != 200 {
		t.Fatalf("import status=%d body=%v", status, res)
	}
	rep := res["report"].(map[string]any)
	if int(rep["seq"].(float64)) != 2 {
		t.Fatalf("expected report seq 2, got %v", rep["seq"])
	}
	status, old := c.do("GET", "/api/reports/rpt-0001", nil)
	if status != 200 || old["trigger"] != "demo.load" {
		t.Fatalf("old snapshot not retained: status=%d", status)
	}
	status, missing := c.do("GET", "/api/reports/rpt-9999", nil)
	if status != 404 || missing["error"] == nil {
		t.Fatalf("expected 404 for missing snapshot, got %d %v", status, missing)
	}
}

func TestMergeUndoAndSplitTraceability(t *testing.T) {
	c := newClient(t)

	status, merged := c.do("POST", "/api/topics/merge", map[string]any{
		"sourceIds": []string{"t-lc-p", "t-lc-m"},
		"reason":    "跨部门生命周期主题合并",
	})
	if status != 200 {
		t.Fatalf("merge status=%d %v", status, merged)
	}
	op := merged["op"].(map[string]any)
	sources := op["sources"].([]any)
	if len(sources) != 2 {
		t.Fatalf("merge sources not preserved: %v", op["sources"])
	}
	depts := map[string]bool{}
	for _, s := range sources {
		depts[s.(map[string]any)["department"].(string)] = true
	}
	if !depts["产品部"] || !depts["市场部"] {
		t.Fatalf("cross-department sources lost: %v", depts)
	}
	mergeID := op["id"].(string)

	status, undone := c.do("POST", "/api/merge-ops/"+mergeID+"/undo", map[string]any{})
	if status != 200 {
		t.Fatalf("merge undo status=%d %v", status, undone)
	}
	if !undone["op"].(map[string]any)["undone"].(bool) {
		t.Fatal("merge op should be flagged undone")
	}

	status, split := c.do("POST", "/api/topics/t-brand/split", map[string]any{
		"children": []map[string]any{
			{"name": "品牌升级", "keywords": []string{"品牌", "升级"}},
			{"name": "公关口碑", "keywords": []string{"公关", "口碑"}},
		},
		"reason": "split test",
	})
	if status != 200 {
		t.Fatalf("split status=%d %v", status, split)
	}
	sop := split["op"].(map[string]any)
	assignments := sop["assignments"].([]any)
	if len(assignments) == 0 {
		t.Fatal("split assignments missing")
	}
	for _, a := range assignments {
		am := a.(map[string]any)
		if am["reason"] == "" {
			t.Fatal("assignment without basis")
		}
	}
	splitID := sop["id"].(string)
	status, su := c.do("POST", "/api/split-ops/"+splitID+"/undo", map[string]any{})
	if status != 200 || !su["op"].(map[string]any)["undone"].(bool) {
		t.Fatalf("split undo failed: %d %v", status, su)
	}

	status, boot := c.do("GET", "/api/bootstrap", nil)
	if status != 200 {
		t.Fatal(boot)
	}
	state := boot["state"].(map[string]any)
	topics := state["topics"].([]any)
	statusByName := map[string]string{}
	for _, tn := range topics {
		tm := tn.(map[string]any)
		statusByName[tm["id"].(string)] = tm["status"].(string)
	}
	if statusByName["t-lc-p"] != "active" || statusByName["t-lc-m"] != "active" {
		t.Fatalf("sources not restored after undo: %v", statusByName)
	}
	if statusByName["t-brand"] != "active" {
		t.Fatalf("parent not restored after split undo: %v", statusByName)
	}
}

func TestScopeDecisionsRequireBasis(t *testing.T) {
	c := newClient(t)
	status, _ := c.do("POST", "/api/articles/art-0006/decision", map[string]any{
		"excluded": true, "reason": "",
	})
	if status != 400 {
		t.Fatalf("exclusion without reason should be 400, got %d", status)
	}
	status, res := c.do("POST", "/api/articles/art-0006/decision", map[string]any{
		"excluded": true, "reason": "重复草稿",
	})
	if status != 200 {
		t.Fatalf("exclusion failed: %d %v", status, res)
	}
	report := res["report"].(map[string]any)
	for _, tp := range report["topics"].([]any) {
		tr := tp.(map[string]any)
		if tr["topicId"] == "t-req" {
			if int(tr["count"].(float64)) != 1 {
				t.Fatalf("t-req count after exclusion=%v want 1", tr["count"])
			}
		}
	}

	status, na := c.do("POST", "/api/topics/t-oversea/not-applicable", map[string]any{"reason": "不适用"})
	if status != 200 {
		t.Fatalf("NA failed: %d %v", status, na)
	}
	status, bad := c.do("POST", "/api/topics/merge", map[string]any{"sourceIds": []string{"t-growth"}})
	if status != 400 || bad["error"] == nil {
		t.Fatalf("invalid merge should 400 with error: %d %v", status, bad)
	}
}

func TestResetClearsWorkspace(t *testing.T) {
	c := newClient(t)
	if status, _ := c.do("POST", "/api/reset", map[string]any{}); status != 200 {
		t.Fatal("reset failed")
	}
	status, boot := c.do("GET", "/api/bootstrap", nil)
	if status != 200 {
		t.Fatal(boot)
	}
	state := boot["state"].(map[string]any)
	if len(state["articles"].([]any)) != 0 || len(state["topics"].([]any)) != 0 {
		t.Fatal("reset did not clear state")
	}
	if boot["latest"] != nil {
		t.Fatal("latest report should be null after reset")
	}
	status, reports := c.do("GET", "/api/reports", nil)
	if status != 200 || len(reports["reports"].([]any)) != 0 {
		t.Fatalf("report index should be empty after reset: %d %v", status, reports)
	}
}

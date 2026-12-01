package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"csvquality/internal/api"
	"csvquality/internal/mock"
	"csvquality/internal/seed"
	"csvquality/internal/store"
	"csvquality/web"
)

type testServer struct {
	t   *testing.T
	srv *httptest.Server
	dir string
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.Replace(seed.BuildDemo()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	handler := api.New(st, mock.New(), web.Files()).Handler()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &testServer{t: t, srv: srv, dir: dir}
}

func (ts *testServer) do(method, path string, body any) (int, map[string]any, string) {
	ts.t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			ts.t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ts.srv.URL+path, reader)
	if err != nil {
		ts.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		ts.t.Fatalf("request %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp.StatusCode, decoded, string(raw)
}

func (ts *testServer) getRaw(path string) (int, string, http.Header) {
	ts.t.Helper()
	resp, err := http.Get(ts.srv.URL + path)
	if err != nil {
		ts.t.Fatalf("get %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), resp.Header
}

func TestHealthAndEmbeddedFrontend(t *testing.T) {
	ts := newTestServer(t)
	status, body, _ := ts.do("GET", "/api/health", nil)
	if status != 200 || body["ok"] != true {
		t.Fatalf("health status=%d body=%v", status, body)
	}
	if body["model"] != mock.ModelName {
		t.Fatalf("unexpected model %v", body["model"])
	}
	status, html, _ := ts.getRaw("/")
	if status != 200 || !strings.Contains(html, "CSV 数据质量检查台") {
		t.Fatalf("index not served: status=%d", status)
	}
	for _, asset := range []string{"/app.js", "/styles.css", "/sample.csv"} {
		status, content, _ := ts.getRaw(asset)
		if status != 200 || len(content) < 50 {
			t.Errorf("asset %s status=%d len=%d", asset, status, len(content))
		}
	}
}

func TestIssueListFiltersIgnoreAuditAndExport(t *testing.T) {
	ts := newTestServer(t)

	status, body, _ := ts.do("GET", "/api/datasets/ds_demo/issues?kind=duplicate&pageSize=50", nil)
	if status != 200 {
		t.Fatalf("list issues: %d %v", status, body)
	}
	total := int(body["total"].(float64))
	if total != 4 {
		t.Fatalf("expected 4 duplicate issues in demo, got %d", total)
	}
	items := body["items"].([]any)
	key := items[0].(map[string]any)["key"].(string)

	// Ignore requires a reason.
	status, errBody, _ := ts.do("POST", fmt.Sprintf("/api/datasets/ds_demo/issues/%s/ignore", key),
		map[string]string{"reason": ""})
	if status != 400 || errBody["error"] == nil {
		t.Fatalf("empty reason should be 400, got %d %v", status, errBody)
	}

	reason := "API 测试忽略理由-审计保留"
	status, body, _ = ts.do("POST", fmt.Sprintf("/api/datasets/ds_demo/issues/%s/ignore", key),
		map[string]string{"reason": reason, "actor": "go-test"})
	if status != 200 {
		t.Fatalf("ignore: %d %v", status, body)
	}
	issue := body["issue"].(map[string]any)
	if issue["state"] != "ignored" {
		t.Fatalf("state=%v", issue["state"])
	}
	ignored := issue["ignored"].(map[string]any)
	if ignored["reason"] != reason || ignored["actor"] != "go-test" {
		t.Fatalf("ignore info wrong: %v", ignored)
	}

	status, body, _ = ts.do("GET", "/api/datasets/ds_demo/issues?state=ignored&pageSize=50", nil)
	if status != 200 {
		t.Fatalf("list ignored: %d", status)
	}
	found := false
	for _, it := range body["items"].([]any) {
		if it.(map[string]any)["key"] == key {
			found = true
		}
	}
	if !found {
		t.Fatal("ignored issue not returned by state=ignored filter")
	}

	status, body, _ = ts.do("GET", "/api/datasets/ds_demo/audit?limit=50", nil)
	if status != 200 {
		t.Fatalf("audit: %d", status)
	}
	hasIgnoreEvent := false
	for _, ev := range body["events"].([]any) {
		e := ev.(map[string]any)
		if e["action"] == "issue_ignore" && e["reason"] == reason {
			hasIgnoreEvent = true
		}
	}
	if !hasIgnoreEvent {
		t.Fatal("audit log missing ignore event with reason")
	}

	status, csv, headers := ts.getRaw("/api/datasets/ds_demo/export?format=csv")
	if status != 200 {
		t.Fatalf("export csv status=%d", status)
	}
	if !strings.HasPrefix(csv, "\ufeff") || !strings.Contains(csv, reason) {
		t.Fatal("CSV export missing BOM or ignore reason")
	}
	if !strings.Contains(headers.Get("Content-Disposition"), ".csv") {
		t.Fatalf("missing filename disposition: %v", headers.Get("Content-Disposition"))
	}
	status, jsonRaw, _ := ts.getRaw("/api/datasets/ds_demo/export?format=json")
	if status != 200 || !strings.Contains(jsonRaw, `"count": 44`) {
		t.Fatalf("json export wrong status=%d len=%d", status, len(jsonRaw))
	}

	// Audit trail is also persisted as append-only JSONL on disk.
	if _, err := os.Stat(filepath.Join(ts.dir, "audit.jsonl")); err != nil {
		t.Fatalf("audit.jsonl not persisted: %v", err)
	}
}

func TestRuleVersionBumpIsIncrementalOverHTTP(t *testing.T) {
	ts := newTestServer(t)
	status, body, _ := ts.do("GET", "/api/datasets/ds_demo", nil)
	if status != 200 {
		t.Fatalf("detail: %d", status)
	}
	rules := body["rules"].([]any)
	var levelRule map[string]any
	for _, r := range rules {
		rm := r.(map[string]any)
		if rm["id"] == "rule_custom_member_level" {
			levelRule = rm
		}
	}
	if levelRule == nil {
		t.Fatal("seed custom level rule missing")
	}
	ruleID := levelRule["id"].(string)

	status, body, _ = ts.do("PUT", "/api/datasets/ds_demo/rules/"+ruleID,
		map[string]any{"name": "会员等级规则-编辑", "actor": "go-test"})
	if status != 200 {
		t.Fatalf("update rule: %d %v", status, body)
	}
	run := body["run"].(map[string]any)
	if int(run["reranRules"].(float64)) != 1 || int(run["reusedRules"].(float64)) != 9 {
		t.Fatalf("expected 1 reran / 9 reused, got %v", run)
	}
	updated := body["rule"].(map[string]any)
	if int(updated["version"].(float64)) != 2 {
		t.Fatalf("rule version should bump to 2, got %v", updated["version"])
	}

	// Invalid regex must be rejected.
	status, errBody, _ := ts.do("PUT", "/api/datasets/ds_demo/rules/"+ruleID,
		map[string]any{"config": map[string]any{"formatType": "regex", "pattern": "["}})
	if status != 400 || errBody["error"] == nil {
		t.Fatalf("invalid regex should 400, got %d %v", status, errBody)
	}

	// Plan endpoint reports everything reused after the run.
	status, planBody, _ := ts.do("GET", "/api/datasets/ds_demo/run-plan", nil)
	if status != 200 {
		t.Fatalf("plan: %d", status)
	}
	for _, p := range planBody["plan"].([]any) {
		pm := p.(map[string]any)
		if pm["ruleId"] == ruleID && pm["willRun"].(bool) {
			t.Fatal("edited rule should be clean after its run")
		}
	}
}

func TestTypeMigrationAndRenameReimportPreserveIgnores(t *testing.T) {
	ts := newTestServer(t)

	// Ignore the planted level-D format issue first.
	_, issuesBody, _ := ts.do("GET", "/api/datasets/ds_demo/issues?kind=format&pageSize=100", nil)
	var dKey string
	for _, it := range issuesBody["items"].([]any) {
		im := it.(map[string]any)
		if im["fieldName"] == "会员等级" && im["value"] == "D" {
			dKey = im["key"].(string)
		}
	}
	if dKey == "" {
		t.Fatal("level D issue not found in seed")
	}
	reason := "重命名/迁移后必须保留的理由"
	if status, body, _ := ts.do("POST", "/api/datasets/ds_demo/issues/"+dKey+"/ignore",
		map[string]string{"reason": reason}); status != 200 {
		t.Fatalf("ignore D: %d %v", status, body)
	}

	// Type migration age integer -> number via mapping commit.
	status, detail, _ := ts.do("GET", "/api/datasets/ds_demo", nil)
	if status != 200 {
		t.Fatalf("detail: %d", status)
	}
	var ageID string
	for _, f := range detail["fields"].([]any) {
		fm := f.(map[string]any)
		if fm["name"] == "年龄" {
			ageID = fm["id"].(string)
		}
	}
	entries := []map[string]any{}
	for _, e := range detail["mapping"].(map[string]any)["entries"].([]any) {
		em := e.(map[string]any)
		entries = append(entries, map[string]any{
			"columnIndex": int(em["columnIndex"].(float64)),
			"fieldId":     em["fieldId"],
		})
	}
	status, mapBody, _ := ts.do("PUT", "/api/datasets/ds_demo/mapping", map[string]any{
		"entries": entries, "types": map[string]string{ageID: "number"}, "actor": "go-test",
	})
	if status != 200 {
		t.Fatalf("mapping commit: %d %v", status, mapBody)
	}
	run := mapBody["run"].(map[string]any)
	if int(run["reranRules"].(float64)) != 2 {
		t.Fatalf("type migration should rerun exactly 2 age rules, got %v", run["rules"])
	}

	// Re-upload the sample with renamed headers; positional auto-matching
	// must rebind columns to the same stable field IDs.
	renamed := renameSampleHeaders(t)
	status, reimp, _ := ts.do("POST", "/api/datasets/ds_demo/reimport",
		map[string]string{"name": "renamed.csv", "csv": renamed})
	if status != 200 {
		t.Fatalf("reimport: %d %v", status, reimp)
	}
	reRun := reimp["run"].(map[string]any)
	if int(reRun["reranRules"].(float64)) != 0 || int(reRun["reusedRules"].(float64)) != 10 {
		t.Fatalf("rename-only reimport should reuse 10 rules, got reran=%v reused=%v",
			reRun["reranRules"], reRun["reusedRules"])
	}
	d2 := reimp["dataset"].(map[string]any)
	mappingEntries := d2["mapping"].(map[string]any)["entries"].([]any)
	nameCol := mappingEntries[1].(map[string]any)
	levelCol := mappingEntries[7].(map[string]any)
	if nameCol["columnName"] != "客户姓名_新列名" || nameCol["fieldId"] == "" {
		t.Fatalf("name column not rebound: %v", nameCol)
	}
	if levelCol["columnName"] != "会员等级_改名" || levelCol["fieldId"] == "" {
		t.Fatalf("level column not rebound: %v", levelCol)
	}
	if len(d2["fields"].([]any)) != 9 {
		t.Fatalf("stable field registry should keep 9 fields, got %d", len(d2["fields"].([]any)))
	}

	// Ignore reason and stable key survive.
	_, ignoredBody, _ := ts.do("GET", "/api/datasets/ds_demo/issues?state=ignored&pageSize=100", nil)
	var preserved bool
	for _, it := range ignoredBody["items"].([]any) {
		im := it.(map[string]any)
		if im["key"] == dKey {
			ig := im["ignored"].(map[string]any)
			preserved = ig["reason"] == reason
		}
	}
	if !preserved {
		t.Fatal("ignore reason/key did not survive type migration + rename reimport")
	}
}

func TestMockEndpointsAreLocalAndLogged(t *testing.T) {
	ts := newTestServer(t)
	_, issuesBody, _ := ts.do("GET", "/api/datasets/ds_demo/issues?pageSize=1", nil)
	key := issuesBody["items"].([]any)[0].(map[string]any)["key"].(string)
	status, body, _ := ts.do("POST", "/api/mock/insight", map[string]any{
		"datasetId": "ds_demo", "issueKey": key,
	})
	if status != 200 {
		t.Fatalf("insight: %d %v", status, body)
	}
	insight := body["insight"].(map[string]any)
	if insight["model"] != mock.ModelName || !strings.Contains(insight["text"].(string), "本地 Mock") {
		t.Fatalf("unexpected insight: %v", insight)
	}
	status, summary, _ := ts.do("POST", "/api/mock/summary", map[string]string{"datasetId": "ds_demo"})
	if status != 200 || !strings.Contains(summary["summary"].(map[string]any)["text"].(string), "质检摘要") {
		t.Fatalf("summary failed: %d %v", status, summary)
	}
	status, calls, _ := ts.do("GET", "/api/model-calls?datasetId=ds_demo", nil)
	if status != 200 || len(calls["calls"].([]any)) < 3 {
		t.Fatalf("model calls should include seed + 2 new calls: %d %v", status, calls)
	}
}

func TestCreateDatasetFromJSONAndRun(t *testing.T) {
	ts := newTestServer(t)
	csvText := "id,note,score\n1,ok,10\n2,,200\n1,ok,10\n"
	status, body, _ := ts.do("POST", "/api/datasets", map[string]string{
		"name": "tiny.csv", "csv": csvText,
	})
	if status != 200 {
		t.Fatalf("create: %d %v", status, body)
	}
	id := body["id"].(string)
	if body["counts"].(map[string]any)["total"].(float64) < 1 {
		t.Fatalf("expected findings after auto run: %v", body["counts"])
	}
	_, issues, _ := ts.do("GET", "/api/datasets/"+id+"/issues?pageSize=50", nil)
	kinds := map[string]bool{}
	for _, it := range issues["items"].([]any) {
		kinds[it.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["missing"] || !kinds["duplicate"] {
		t.Fatalf("tiny csv should produce missing+duplicate, got %v", kinds)
	}

	// Bad CSV -> 400.
	status, bad, _ := ts.do("POST", "/api/datasets", map[string]string{"name": "x.csv", "csv": ""})
	if status != 400 || bad["error"] == nil {
		t.Fatalf("empty csv should 400: %d %v", status, bad)
	}
}

func renameSampleHeaders(t *testing.T) string {
	t.Helper()
	text := web.SampleCSV()
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	header := strings.Split(lines[0], ",")
	header[1] = "客户姓名_新列名"
	header[7] = "会员等级_改名"
	lines[0] = strings.Join(header, ",")
	return strings.Join(lines, "\n") + "\n"
}

func TestMappingCreateFieldFieldUpdateAndBulkIgnore(t *testing.T) {
	ts := newTestServer(t)
	_, detail, _ := ts.do("GET", "/api/datasets/ds_demo", nil)
	entries := []map[string]any{}
	for _, e := range detail["mapping"].(map[string]any)["entries"].([]any) {
		em := e.(map[string]any)
		idx := int(em["columnIndex"].(float64))
		if idx == 8 {
			// Rebind the 备注 column to a brand-new stable field.
			entries = append(entries, map[string]any{
				"columnIndex": idx, "fieldId": "", "createName": "自定义备注", "type": "string",
			})
			continue
		}
		entries = append(entries, map[string]any{
			"columnIndex": idx, "fieldId": em["fieldId"],
		})
	}
	status, body, _ := ts.do("PUT", "/api/datasets/ds_demo/mapping", map[string]any{
		"entries": entries, "actor": "go-test",
	})
	if status != 200 {
		t.Fatalf("mapping with new field: %d %v", status, body)
	}
	newID := ""
	for _, f := range body["dataset"].(map[string]any)["fields"].([]any) {
		fm := f.(map[string]any)
		if fm["name"] == "自定义备注" {
			newID = fm["id"].(string)
		}
	}
	if newID == "" {
		t.Fatal("created field not present in detail")
	}
	if len(body["dataset"].(map[string]any)["fields"].([]any)) != 10 {
		t.Fatal("expected 10 fields after create")
	}

	// Rename + type migrate the new field via the dedicated endpoint.
	status, body, _ = ts.do("PUT", "/api/datasets/ds_demo/fields/"+newID,
		map[string]string{"name": "自定义备注改名", "type": "number"})
	if status != 200 {
		t.Fatalf("field update: %d %v", status, body)
	}
	field := body["field"].(map[string]any)
	if field["name"] != "自定义备注改名" || field["type"] != "number" {
		t.Fatalf("field not updated: %v", field)
	}

	// Bulk ignore two active issues with one reason.
	_, issuesBody, _ := ts.do("GET", "/api/datasets/ds_demo/issues?state=active&pageSize=2", nil)
	keys := []string{}
	for _, it := range issuesBody["items"].([]any) {
		keys = append(keys, it.(map[string]any)["key"].(string))
	}
	if len(keys) != 2 {
		t.Fatalf("need 2 issues for bulk test, got %d", len(keys))
	}
	status, bulk, _ := ts.do("POST", "/api/datasets/ds_demo/issues/ignore-bulk",
		map[string]any{"keys": keys, "reason": "批量测试理由", "actor": "go-test"})
	if status != 200 || int(bulk["ignored"].(float64)) != 2 {
		t.Fatalf("bulk ignore: %d %v", status, bulk)
	}
	status, auditBody, _ := ts.do("GET", "/api/datasets/ds_demo/audit?limit=20", nil)
	if status != 200 {
		t.Fatalf("audit: %d", status)
	}
	sawBulk, sawFieldEvent := false, false
	for _, ev := range auditBody["events"].([]any) {
		e := ev.(map[string]any)
		if e["action"] == "issue_ignore_bulk" && e["reason"] == "批量测试理由" {
			sawBulk = true
		}
		if e["action"] == "field_update" {
			sawFieldEvent = true
		}
	}
	if !sawBulk || !sawFieldEvent {
		t.Fatalf("missing audit events: bulk=%v field=%v", sawBulk, sawFieldEvent)
	}
}

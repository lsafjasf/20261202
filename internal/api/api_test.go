package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"anomalyexplainer/internal/api"
	"anomalyexplainer/internal/mock"
	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/seed"
	"anomalyexplainer/internal/store"
	"anomalyexplainer/web"
)

const (
	testAnomaly = "an_20261201_evening"
	causeDeploy = "cause-evt_deploy_paygw_v283"
	causeWxpay  = "cause-evt_incident_wxpay_2012"
	eventWxpay  = "evt_incident_wxpay_2012"
)

type env struct {
	t      *testing.T
	base   string
	client *http.Client
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if !st.HasState() {
		raw := seed.BuildRaw()
		mm := mock.New()
		calls := mm.AnalyzeAll(raw)
		if err := st.Replace(raw); err != nil {
			t.Fatalf("seed replace: %v", err)
		}
		for i, c := range calls {
			_ = st.AppendCall(model.ModelCall{
				ID:        "mc-test-" + string(rune('a'+i)),
				At:        store.Now(),
				Model:     mm.Name(),
				Op:        c.Op,
				Prompt:    c.Prompt,
				Output:    c.Output,
				TokensIn:  c.TokensIn,
				TokensOut: c.TokensOut,
				LatencyMS: c.LatencyMS,
			})
		}
	}
	srv := api.New(st, mock.New(), web.Files)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &env{t: t, base: ts.URL, client: ts.Client()}
}

func (e *env) do(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.base+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var payload map[string]any
	_ = json.Unmarshal(raw, &payload)
	return resp.StatusCode, payload
}

func (e *env) get(path string) (int, map[string]any) {
	code, payload := e.do(http.MethodGet, path, nil)
	return code, payload
}

func anomaly(t *testing.T, payload map[string]any, id string) map[string]any {
	t.Helper()
	a, ok := payload["anomaly"].(map[string]any)
	if !ok {
		a = payload // GET /api/anomalies/{id} returns the anomaly directly
	}
	if a["id"] != id {
		t.Fatalf("unexpected anomaly id %v", a["id"])
	}
	return a
}

func cause(t *testing.T, a map[string]any, id string) map[string]any {
	t.Helper()
	causes, ok := a["causes"].([]any)
	if !ok {
		t.Fatalf("causes not a list: %T", a["causes"])
	}
	for _, item := range causes {
		c := item.(map[string]any)
		if c["id"] == id {
			return c
		}
	}
	t.Fatalf("cause %s not found", id)
	return nil
}

func TestHealthStateAndEmbeddedAssets(t *testing.T) {
	e := newEnv(t)

	code, h := e.get("/api/health")
	if code != 200 || h["ok"] != true || h["model"] != model.ModelName {
		t.Fatalf("health = %d %v", code, h)
	}
	code, st := e.get("/api/state")
	if code != 200 {
		t.Fatalf("state status %d", code)
	}
	if anomalies := st["anomalies"].([]any); len(anomalies) != 2 {
		t.Fatalf("expected 2 anomalies, got %d", len(anomalies))
	}
	if events := st["events"].([]any); len(events) != 6 {
		t.Fatalf("expected 6 events, got %d", len(events))
	}

	for path, marker := range map[string]string{
		"/":           "指标异常解释工作台",
		"/app.js":     "renderChart",
		"/styles.css": "--brand",
	} {
		req, _ := http.NewRequest(http.MethodGet, e.base+path, nil)
		resp, err := e.client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s status %d", path, resp.StatusCode)
		}
		if !bytes.Contains(raw, []byte(marker)) {
			t.Fatalf("GET %s missing marker %q", path, marker)
		}
	}

	code, calls := e.get("/api/model-calls")
	if code != 200 || len(calls["calls"].([]any)) == 0 {
		t.Fatalf("model calls = %d %v", code, calls)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	e := newEnv(t)

	if code, _ := e.do(http.MethodPost,
		"/api/anomalies/"+testAnomaly+"/causes/"+causeDeploy+"/decision",
		map[string]any{"decision": "maybe"}); code != 400 {
		t.Fatalf("bad decision status = %d", code)
	}
	if code, _ := e.do(http.MethodPost,
		"/api/anomalies/"+testAnomaly+"/notes",
		map[string]any{"text": "   "}); code != 400 {
		t.Fatalf("empty note status = %d", code)
	}
	if code, _ := e.get("/api/anomalies/missing"); code != 404 {
		t.Fatalf("missing anomaly status = %d", code)
	}
	if code, _ := e.do(http.MethodPost,
		"/api/anomalies/"+testAnomaly+"/causes/nope/decision",
		map[string]any{"decision": "confirmed"}); code != 404 {
		t.Fatalf("missing cause status = %d", code)
	}
	if code, _ := e.do(http.MethodPost, "/api/events/nope/withdraw",
		map[string]any{"reason": "x"}); code != 404 {
		t.Fatalf("missing event status = %d", code)
	}
}

func TestBackfillPreservesHumanConclusions(t *testing.T) {
	e := newEnv(t)
	decisionPath := "/api/anomalies/" + testAnomaly + "/causes/"

	code, r := e.do(http.MethodPost, decisionPath+causeDeploy+"/decision",
		map[string]any{"decision": "confirmed", "note": "发布时间线吻合", "analyst": "测试员甲"})
	if code != 200 {
		t.Fatalf("confirm deploy: %d %v", code, r)
	}
	code, r = e.do(http.MethodPost, decisionPath+causeWxpay+"/decision",
		map[string]any{"decision": "excluded", "note": "暂排除渠道", "analyst": "测试员甲"})
	if code != 200 {
		t.Fatalf("exclude wxpay: %d %v", code, r)
	}
	if code, r = e.do(http.MethodPost, "/api/anomalies/"+testAnomaly+"/notes",
		map[string]any{"text": "复盘备注", "analyst": "测试员甲"}); code != 200 {
		t.Fatalf("note: %d %v", code, r)
	}
	if code, r = e.do(http.MethodPost, "/api/anomalies/"+testAnomaly+"/conclude",
		map[string]any{"summary": "发布主因", "analyst": "测试员甲"}); code != 200 {
		t.Fatalf("conclude: %d %v", code, r)
	}

	code, r = e.do(http.MethodPost, "/api/data/backfill",
		map[string]any{"analyst": "测试员甲"})
	if code != 200 {
		t.Fatalf("backfill: %d %v", code, r)
	}
	rec := r["record"].(map[string]any)
	if rec["dataVersionTo"].(float64) != 2 {
		t.Fatalf("dataVersionTo = %v", rec["dataVersionTo"])
	}
	reopened := r["reopenedAnomalies"].([]any)
	if len(reopened) != 1 || reopened[0] != testAnomaly {
		t.Fatalf("reopened = %v", reopened)
	}
	flagged := r["flaggedCauses"].([]any)
	if len(flagged) != 2 {
		t.Fatalf("expected 2 flagged decided causes, got %d", len(flagged))
	}

	code, aPayload := e.get("/api/anomalies/" + testAnomaly)
	if code != 200 {
		t.Fatalf("get anomaly: %d", code)
	}
	a := aPayload
	if a["status"] != model.AnomalyReopened || a["reopenReason"] != model.ReopenDataBackfill {
		t.Fatalf("anomaly state = %s %s", a["status"], a["reopenReason"])
	}
	c1 := cause(t, a, causeDeploy)
	c2 := cause(t, a, causeWxpay)
	if c1["decision"] != model.DecisionConfirmed || c1["decidedBy"] != "测试员甲" || c1["decisionNote"] != "发布时间线吻合" {
		t.Fatalf("C1 human conclusion not preserved: %v", c1)
	}
	if c1["evidenceChanged"] != true {
		t.Fatal("confirmed deploy cause must be flagged evidenceChanged")
	}
	if c2["decision"] != model.DecisionExcluded || c2["decidedBy"] != "测试员甲" {
		t.Fatalf("C2 exclusion not preserved: %v", c2)
	}
	if c2["evidenceChanged"] != true {
		t.Fatal("excluded wxpay cause must also be flagged when evidence changes")
	}
	c4 := cause(t, a, "cause-evt_pipeline_ods_delay")
	if c4["verifyState"] != model.VerifyStrengthened {
		t.Fatalf("pipeline verify state = %v", c4["verifyState"])
	}
	if a["detectedActualValue"].(float64) > 91.2 || a["actualValue"].(float64) < 95 {
		t.Fatalf("values not frozen/corrected: detected=%v current=%v", a["detectedActualValue"], a["actualValue"])
	}

	// Repeated backfill is idempotent and must not bump versions again.
	if code, r2 := e.do(http.MethodPost, "/api/data/backfill", map[string]any{}); code != 200 || r2["alreadyApplied"] != true {
		t.Fatalf("repeat backfill = %d %v", code, r2)
	}
	_, st := e.get("/api/state")
	if st["dataVersion"].(float64) != 2 {
		t.Fatalf("data version after repeat = %v", st["dataVersion"])
	}
	if len(st["backfills"].([]any)) != 1 {
		t.Fatal("backfill record duplicated")
	}
}

func TestBackfillReopensAfterDecisionWithoutFormalConclusion(t *testing.T) {
	e := newEnv(t)

	// Analyst confirms one cause but never clicks "完成结论".
	if code, r := e.do(http.MethodPost,
		"/api/anomalies/"+testAnomaly+"/causes/"+causeDeploy+"/decision",
		map[string]any{"decision": "confirmed", "note": "先确认主因", "analyst": "林岚"}); code != 200 {
		t.Fatalf("confirm: %d %v", code, r)
	}
	code, r := e.do(http.MethodPost, "/api/data/backfill", map[string]any{})
	if code != 200 {
		t.Fatalf("backfill: %d %v", code, r)
	}
	if len(r["reopenedAnomalies"].([]any)) != 1 {
		t.Fatalf("decision-only flow should reopen the anomaly: %v", r["reopenedAnomalies"])
	}
	_, aPayload := e.get("/api/anomalies/" + testAnomaly)
	if aPayload["status"] != model.AnomalyReopened || aPayload["reopenReason"] != model.ReopenDataBackfill {
		t.Fatalf("status = %v reason = %v", aPayload["status"], aPayload["reopenReason"])
	}
	c1 := cause(t, aPayload, causeDeploy)
	if c1["decision"] != model.DecisionConfirmed || c1["evidenceChanged"] != true {
		t.Fatalf("confirmed item not preserved/flagged: %v", c1)
	}
}

func TestUntouchedAnomalyStaysAnalyzingOnBackfill(t *testing.T) {
	e := newEnv(t)

	// Backfill the evening window without any analyst action. The evening
	// anomaly is still re-verified and its evidence changes, but there is no
	// human conclusion to reopen.
	code, r := e.do(http.MethodPost, "/api/data/backfill", map[string]any{})
	if code != 200 {
		t.Fatalf("backfill: %d %v", code, r)
	}
	if len(r["reopenedAnomalies"].([]any)) != 0 {
		t.Fatalf("untouched anomaly should not be marked reopened: %v", r["reopenedAnomalies"])
	}
	_, aPayload := e.get("/api/anomalies/" + testAnomaly)
	if aPayload["status"] != model.AnomalyAnalyzing {
		t.Fatalf("untouched anomaly status = %v", aPayload["status"])
	}
}

func TestEventWithdrawReopensAndResetRestores(t *testing.T) {
	e := newEnv(t)

	if code, r := e.do(http.MethodPost, "/api/reset", map[string]any{}); code != 200 || r["ok"] != true {
		t.Fatalf("reset: %d %v", code, r)
	}
	if code, r := e.do(http.MethodPost,
		"/api/anomalies/"+testAnomaly+"/causes/"+causeWxpay+"/decision",
		map[string]any{"decision": "confirmed", "note": "渠道错误码一致", "analyst": "分析员乙"}); code != 200 {
		t.Fatalf("confirm: %d %v", code, r)
	}
	if code, _ := e.do(http.MethodPost, "/api/anomalies/"+testAnomaly+"/conclude",
		map[string]any{"summary": "渠道故障结论", "analyst": "分析员乙"}); code != 200 {
		t.Fatalf("conclude: %d", code)
	}

	code, r := e.do(http.MethodPost, "/api/events/"+eventWxpay+"/withdraw",
		map[string]any{"reason": "演练通告误发", "analyst": "分析员乙"})
	if code != 200 {
		t.Fatalf("withdraw: %d %v", code, r)
	}
	reopened := r["reopenedAnomalies"].([]any)
	if len(reopened) != 1 || reopened[0] != testAnomaly {
		t.Fatalf("reopened = %v", reopened)
	}

	_, a := e.get("/api/anomalies/" + testAnomaly)
	if a["status"] != model.AnomalyReopened || a["reopenReason"] != model.ReopenEventWithdrawn {
		t.Fatalf("state = %v %v", a["status"], a["reopenReason"])
	}
	c2 := cause(t, a, causeWxpay)
	if c2["decision"] != model.DecisionConfirmed || c2["decidedBy"] != "分析员乙" {
		t.Fatalf("confirmed decision lost after withdraw: %v", c2)
	}
	if c2["evidenceChanged"] != true || c2["verifyState"] != model.VerifyContradicted {
		t.Fatalf("c2 re-verification wrong: changed=%v state=%v", c2["evidenceChanged"], c2["verifyState"])
	}
	var invalidEventEvidence bool
	for _, item := range c2["evidence"].([]any) {
		ev := item.(map[string]any)
		if ev["ref"] == eventWxpay && ev["status"] == model.EvidenceInvalid {
			invalidEventEvidence = true
		}
	}
	if !invalidEventEvidence {
		t.Fatal("withdrawn event evidence not marked invalid")
	}

	// Idempotent withdrawal.
	if code, r2 := e.do(http.MethodPost, "/api/events/"+eventWxpay+"/withdraw",
		map[string]any{"reason": "again"}); code != 200 || r2["alreadyWithdrawn"] != true {
		t.Fatalf("repeat withdraw = %d %v", code, r2)
	}

	// Reset returns the pristine seeded workspace.
	if code, _ := e.do(http.MethodPost, "/api/reset", map[string]any{}); code != 200 {
		t.Fatalf("second reset status %d", code)
	}
	_, st := e.get("/api/state")
	a0 := st["anomalies"].([]any)[0].(map[string]any)
	if a0["status"] != model.AnomalyAnalyzing {
		t.Fatalf("reset did not restore analyzing state: %v", a0["status"])
	}
	if st["dataVersion"].(float64) != 1 || len(st["backfills"].([]any)) != 0 {
		t.Fatalf("reset did not restore data version/backfills: v=%v bf=%d", st["dataVersion"], len(st["backfills"].([]any)))
	}
	ev := st["events"].([]any)
	for _, item := range ev {
		if item.(map[string]any)["id"] == eventWxpay && item.(map[string]any)["status"] != model.EventActive {
			t.Fatal("reset did not restore event status")
		}
	}
}

package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/domain"
	"feedbackrewrite/internal/rewrite"
	"feedbackrewrite/internal/service"
	"feedbackrewrite/internal/store"
)

func newTestServer(t *testing.T, withAssets bool) (*httptest.Server, *service.Service) {
	t.Helper()
	cat, err := catalog.Load(filepath.Join("..", "..", "data", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	st, err := store.OpenFile(filepath.Join(t.TempDir(), "feedback.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := service.New(cat, rewrite.NewMock(), st)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var assets fs.FS
	if withAssets {
		assets = os.DirFS(filepath.Join("..", "..", "web"))
	}
	handler := New(svc, assets, logger)
	return httptest.NewServer(handler), svc
}

func doRequest(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp.StatusCode, decoded
}

func decodeBody[T any](t *testing.T, body map[string]any) T {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return out
}

const apiSampleRaw = "林晓负责的支付模块原定 11月30日上线，结果到 12月2日才提测，比计划晚了 2 天。\n" +
	"上线前还出现了 3 次支付回调失败，客户投诉了 2 次。\n" +
	"希望他以后提前 3天同步风险，代码评审时多关注异常分支。"

func TestAPIEndToEndClosedLoop(t *testing.T) {
	t.Parallel()
	server, _ := newTestServer(t, false)
	defer server.Close()
	base := server.URL

	if status, body := doRequest(t, http.MethodGet, base+"/api/health", nil); status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health = %d %v", status, body)
	}
	status, metaBody := doRequest(t, http.MethodGet, base+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("meta status %d", status)
	}
	meta := decodeBody[domain.Catalog](t, metaBody)
	if len(meta.Styles) != 3 || meta.Model.Name != rewrite.MockModelName {
		t.Fatalf("unexpected meta: %+v", meta.Styles)
	}

	status, sampleBody := doRequest(t, http.MethodGet, base+"/api/sample?id=sample-payment", nil)
	if status != http.StatusOK || sampleBody["title"] == "" {
		t.Fatalf("sample = %d %v", status, sampleBody)
	}

	status, createdBody := doRequest(t, http.MethodPost, base+"/api/feedbacks", map[string]any{
		"manager": "赵磊", "raw_text": apiSampleRaw,
	})
	if status != http.StatusCreated {
		t.Fatalf("create status %d body %v", status, createdBody)
	}
	created := decodeBody[domain.Feedback](t, createdBody)
	if created.ID == "" || len(created.Facts) != 3 || len(created.Branches) != 1 {
		t.Fatalf("created feedback unexpected: %+v", created)
	}
	fid := created.ID
	employeeBranch := created.Branches[0].ID

	status, listBody := doRequest(t, http.MethodGet, base+"/api/feedbacks", nil)
	if status != http.StatusOK {
		t.Fatalf("list status %d", status)
	}
	list := decodeBody[struct {
		Feedbacks []domain.FeedbackSummary `json:"feedbacks"`
	}](t, listBody)
	if len(list.Feedbacks) != 1 || list.Feedbacks[0].ID != fid {
		t.Fatalf("list unexpected: %+v", list.Feedbacks)
	}

	// 生成支持改进提案。
	status, genBody := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+employeeBranch+"/generate",
		map[string]any{"style": "improvement"})
	if status != http.StatusOK {
		t.Fatalf("generate status %d body %v", status, genBody)
	}
	gen := decodeBody[domain.Feedback](t, genBody)
	if gen.Branches[0].Pending == nil || len(gen.Branches[0].Pending.Sentences) < 5 {
		t.Fatalf("proposal missing: %+v", gen.Branches[0].Pending)
	}

	// 确认保存 → 正式版本。
	status, confirmBody := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+employeeBranch+"/confirm",
		map[string]any{"manager": "赵磊", "note": "事实已核对"})
	if status != http.StatusCreated {
		t.Fatalf("confirm status %d body %v", status, confirmBody)
	}
	confirmed := decodeBody[domain.Feedback](t, confirmBody)
	if confirmed.Branches[0].CurrentVersion != 1 || len(confirmed.Branches[0].Versions) != 1 {
		t.Fatalf("confirm did not save v1: %+v", confirmed.Branches[0])
	}

	// 新增 HR 分支，只追踪 F2（投诉事实）。
	status, addBody := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches",
		map[string]any{
			"recipient_id": "hr", "template_id": "tpl_growth", "fact_ids": []string{"F2"},
		})
	if status != http.StatusCreated {
		t.Fatalf("add branch status %d body %v", status, addBody)
	}
	added := decodeBody[domain.Feedback](t, addBody)
	var hrBranchID string
	for _, b := range added.Branches {
		if b.RecipientID == "hr" {
			hrBranchID = b.ID
		}
	}
	if hrBranchID == "" {
		t.Fatal("hr branch not created")
	}

	// HR 分支生成并确认。
	doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+hrBranchID+"/generate",
		map[string]any{"style": "fact_clear"})
	status, hrConfirm := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+hrBranchID+"/confirm",
		map[string]any{"manager": "赵磊"})
	if status != http.StatusCreated {
		t.Fatalf("hr confirm status %d body %v", status, hrConfirm)
	}

	// 修改 F1 事实（交付日期），只应让追踪 F1 的默认分支失效。
	current := decodeBody[domain.Feedback](t, func() map[string]any {
		_, b := doRequest(t, http.MethodGet, base+"/api/feedbacks/"+fid, nil)
		return b
	}())
	factPayload := make([]map[string]any, 0, len(current.Facts))
	for _, f := range current.Facts {
		item := map[string]any{"id": f.ID, "content": f.Content, "anchors": f.Anchors}
		if f.ID == "F1" {
			item["content"] = "支付模块上线时间变更为 12月5日。"
			item["anchors"] = []string{"12月5日", "支付模块"}
		}
		factPayload = append(factPayload, item)
	}
	status, factsBody := doRequest(t, http.MethodPut,
		base+"/api/feedbacks/"+fid+"/facts", map[string]any{"facts": factPayload})
	if status != http.StatusOK {
		t.Fatalf("replace facts status %d body %v", status, factsBody)
	}
	afterFacts := decodeBody[domain.Feedback](t, factsBody)
	statusByBranch := map[string]string{}
	for _, b := range afterFacts.Branches {
		statusByBranch[b.ID] = b.Status
	}
	if statusByBranch[employeeBranch] != domain.BranchStale {
		t.Errorf("employee branch status = %s, want stale", statusByBranch[employeeBranch])
	}
	if statusByBranch[hrBranchID] != domain.BranchCurrent {
		t.Errorf("HR branch status = %s, want current", statusByBranch[hrBranchID])
	}

	// 影响分析接口。
	status, impactBody := doRequest(t, http.MethodGet, base+"/api/feedbacks/"+fid+"/impact", nil)
	if status != http.StatusOK {
		t.Fatalf("impact status %d", status)
	}
	impact := decodeBody[domain.ImpactReport](t, impactBody)
	if len(impact.StaleBranchIDs) != 1 || impact.StaleBranchIDs[0] != employeeBranch {
		t.Errorf("impact stale = %v", impact.StaleBranchIDs)
	}

	// 并列比较两个已确认版本。
	compareURL := base + "/api/feedbacks/" + fid + "/compare?left_branch=" + employeeBranch +
		"&left_version=1&right_branch=" + hrBranchID + "&right_version=1"
	status, compareBody := doRequest(t, http.MethodGet, compareURL, nil)
	if status != http.StatusOK {
		t.Fatalf("compare status %d body %v", status, compareBody)
	}
	compare := decodeBody[domain.CompareResult](t, compareBody)
	if len(compare.Pairs) == 0 || compare.Left.BranchID != employeeBranch || compare.Right.BranchID != hrBranchID {
		t.Fatalf("compare result unexpected: %+v", compare)
	}

	// 校验与错误路径。
	status, errBody := doRequest(t, http.MethodPost, base+"/api/feedbacks", map[string]any{"manager": "赵磊"})
	if status != http.StatusBadRequest || errBody["error"] == nil {
		t.Fatalf("empty raw should 400, got %d %v", status, errBody)
	}
	status, _ = doRequest(t, http.MethodGet, base+"/api/feedbacks/FB-MISSING", nil)
	if status != http.StatusNotFound {
		t.Errorf("missing feedback should 404, got %d", status)
	}
	status, badStyle := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+hrBranchID+"/generate",
		map[string]any{"style": "nope"})
	if status != http.StatusBadRequest {
		t.Errorf("bad style should 400, got %d body %v", status, badStyle)
	}
}

func TestAPIConfirmConstraintViolation(t *testing.T) {
	t.Parallel()
	server, _ := newTestServer(t, false)
	defer server.Close()
	base := server.URL

	_, createdBody := doRequest(t, http.MethodPost, base+"/api/feedbacks", map[string]any{
		"manager": "赵磊", "raw_text": apiSampleRaw,
	})
	created := decodeBody[domain.Feedback](t, createdBody)
	fid := created.ID
	bid := created.Branches[0].ID
	_, genBody := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+bid+"/generate",
		map[string]any{"style": "fact_clear"})
	gen := decodeBody[domain.Feedback](t, genBody)
	var target string
	for _, s := range gen.Branches[0].Pending.Sentences {
		if s.Section == domain.SectionFact {
			for _, fid2 := range s.FactIDs {
				if fid2 == "F1" {
					target = s.ID
				}
			}
		}
	}
	if target == "" {
		t.Fatal("F1 sentence not found")
	}
	status, editBody := doRequest(t, http.MethodPatch,
		base+"/api/feedbacks/"+fid+"/branches/"+bid+"/proposal",
		map[string]any{"sentences": []map[string]string{{"id": target, "text": "这件事以后再说。"}}})
	if status != http.StatusOK {
		t.Fatalf("edit proposal status %d body %v", status, editBody)
	}
	status, confirmBody := doRequest(t, http.MethodPost,
		base+"/api/feedbacks/"+fid+"/branches/"+bid+"/confirm",
		map[string]any{"manager": "赵磊"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("constraint violation should 422, got %d body %v", status, confirmBody)
	}
	errObj, _ := confirmBody["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "constraint_violation" {
		t.Fatalf("unexpected error body: %v", confirmBody)
	}
	missing, _ := errObj["missing"].([]any)
	if len(missing) == 0 {
		t.Fatal("missing fact reports should be included")
	}
}

func TestAPIServesEmbeddedWeb(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat(filepath.Join("..", "..", "web", "index.html")); err != nil {
		t.Skipf("web assets not present: %v", err)
	}
	server, _ := newTestServer(t, true)
	defer server.Close()
	resp, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("get index: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index status %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(raw, []byte("反馈")) {
		t.Fatal("index.html should contain Chinese product title")
	}
}

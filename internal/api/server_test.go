package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"formhelp/internal/api"
	"formhelp/internal/engine"
	"formhelp/internal/mockgen"
	"formhelp/internal/model"
	"formhelp/internal/seed"
	"formhelp/internal/store"
)

func newTestServer(t *testing.T) (*api.Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Replace(seed.DefaultState()); err != nil {
		t.Fatal(err)
	}
	gen := mockgen.New()
	var calls []model.ModelCall
	if err := st.Mutate(func(s *model.State) error {
		calls = engine.Bootstrap(s, gen)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if err := st.AppendModelCall(c); err != nil {
			t.Fatal(err)
		}
	}
	srv := api.New(st, gen, nil)
	return srv, st
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestStateAndHealth(t *testing.T) {
	srv, _ := newTestServer(t)
	code, out := doJSON(t, srv.Handler(), "GET", "/api/health", nil)
	if code != 200 || out["model"] != mockgen.ModelName {
		t.Fatalf("health 异常: code=%d out=%v", code, out)
	}
	code, state := doJSON(t, srv.Handler(), "GET", "/api/state", nil)
	if code != 200 {
		t.Fatalf("state 状态码 %d", code)
	}
	fields, ok := state["fields"].([]any)
	if !ok || len(fields) != 16 {
		t.Fatalf("种子应有 16 个字段，实际 %v", state["fields"])
	}
}

func TestCreateFieldGenerateAdoptRewrite(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()
	code, out := doJSON(t, h, "POST", "/api/fields", map[string]any{
		"label": "测试新字段", "purpose": "验证链路", "commonErrors": "格式错误；相关信息缺失",
		"type": "text", "rules": map[string]any{"required": true, "maxLength": 10}, "generate": true,
	})
	if code != 201 {
		t.Fatalf("创建字段失败 code=%d out=%v", code, out)
	}
	state := out["state"].(map[string]any)
	var newID string
	for _, f := range state["fields"].([]any) {
		ff := f.(map[string]any)
		if ff["label"] == "测试新字段" {
			newID = ff["id"].(string)
			p := ff["proposal"].(map[string]any)
			if p["help"] == "" || len(p["marks"].([]any)) == 0 {
				t.Fatalf("新字段应生成带标注建议: %v", p)
			}
		}
	}
	if newID == "" {
		t.Fatal("未找到新字段")
	}

	code, out = doJSON(t, h, "POST", "/api/fields/"+newID+"/adopt", nil)
	if code != 200 || out["ok"] != true {
		t.Fatalf("采纳失败: %d %v", code, out)
	}
	code, out = doJSON(t, h, "PUT", "/api/fields/"+newID+"/copy",
		map[string]any{"help": "人工说明", "example": "示例"})
	if code != 200 {
		t.Fatalf("改写保存失败: %d %v", code, out)
	}
	state = out["state"].(map[string]any)
	for _, f := range state["fields"].([]any) {
		ff := f.(map[string]any)
		if ff["id"] == newID {
			applied := ff["applied"].(map[string]any)
			if applied["origin"] != "manual" || applied["help"] != "人工说明" {
				t.Fatalf("人工版本未生效: %v", applied)
			}
		}
	}
}

func TestRuleChangeImpactRecomputeConflictResolve(t *testing.T) {
	srv, st := newTestServer(t)
	h := srv.Handler()

	// company_name 种子人工文案写着 50 个字符；把最大长度改为 30。
	rules := st.Snapshot().Fields[1].Rules
	if st.Snapshot().Fields[1].ID != "company_name" {
		t.Fatalf("种子顺序变化: %s", st.Snapshot().Fields[1].ID)
	}
	rules.MaxLength = 30
	code, out := doJSON(t, h, "PUT", "/api/fields/company_name/rules", map[string]any{"rules": rules})
	if code != 200 {
		t.Fatalf("规则保存失败: %d %v", code, out)
	}
	impact := out["impact"].(map[string]any)
	affected := impact["affected"].([]any)
	if len(affected) != 1 || affected[0].(map[string]any)["fieldId"] != "company_name" {
		t.Fatalf("直接变更影响集异常: %v", affected)
	}

	code, out = doJSON(t, h, "POST", "/api/recompute", map[string]any{"changedFieldId": "company_name"})
	if code != 200 {
		t.Fatalf("重算失败: %d %v", code, out)
	}
	result := out["result"].(map[string]any)
	conflicts := result["conflicts"].([]any)
	if len(conflicts) != 1 || conflicts[0] != "company_name" {
		t.Fatalf("应产生 company_name 冲突: %v", result)
	}
	state := out["state"].(map[string]any)
	var conflict map[string]any
	for _, f := range state["fields"].([]any) {
		ff := f.(map[string]any)
		if ff["id"] == "company_name" {
			applied := ff["applied"].(map[string]any)
			if applied["origin"] != "manual" || !strings.Contains(applied["help"].(string), "50 个字符") {
				t.Fatalf("人工版本被覆盖: %v", applied)
			}
			conflict = ff["conflict"].(map[string]any)
		}
	}
	if conflict == nil {
		t.Fatal("冲突对象缺失")
	}
	reasons := conflict["reasons"].([]any)
	found := false
	for _, r := range reasons {
		if strings.Contains(r.(string), "30") && strings.Contains(r.(string), "50") {
			found = true
		}
	}
	if !found {
		t.Fatalf("冲突理由未对比新旧长度: %v", reasons)
	}

	// 逐字段确认：保留人工版本。
	code, out = doJSON(t, h, "POST", "/api/fields/company_name/conflict/resolve",
		map[string]any{"decision": "keep"})
	if code != 200 {
		t.Fatalf("冲突确认失败: %d %v", code, out)
	}
	state = out["state"].(map[string]any)
	for _, f := range state["fields"].([]any) {
		ff := f.(map[string]any)
		if ff["id"] == "company_name" && ff["conflict"] != nil {
			t.Fatal("保留后冲突应清除")
		}
	}

	// 非法规则返回 400。
	code, out = doJSON(t, h, "PUT", "/api/fields/company_name/rules",
		map[string]any{"rules": map[string]any{"pattern": "[0-9"}})
	if code != 400 || out["ok"] != false {
		t.Fatalf("非法正则应 400: code=%d out=%v", code, out)
	}

	// 模型调用日志可查询。
	code, logs := doJSON(t, h, "GET", "/api/logs/model", nil)
	if code != 200 || int(logs["total"].(float64)) < 16 {
		t.Fatalf("模型日志异常: code=%d logs=%v", code, logs)
	}
}

func TestChainRecomputeViaAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()
	// 发票类型专票选项更名，触发 invoice_type -> tax_number -> taxpayer_type 传播。
	state := srvSnapshot(t, srv)
	var rules map[string]any
	for _, f := range state["fields"].([]any) {
		ff := f.(map[string]any)
		if ff["id"] == "invoice_type" {
			rules = ff["rules"].(map[string]any)
			for _, o := range rules["options"].([]any) {
				oo := o.(map[string]any)
				if oo["value"] == "special" {
					oo["label"] = "增值税专用发票（可抵扣）"
				}
			}
		}
	}
	code, out := doJSON(t, h, "PUT", "/api/fields/invoice_type/rules", map[string]any{"rules": rules})
	if code != 200 {
		t.Fatalf("规则保存失败: %d %v", code, out)
	}
	impact := out["impact"].(map[string]any)
	ids := map[string]bool{}
	for _, n := range impact["affected"].([]any) {
		ids[n.(map[string]any)["fieldId"].(string)] = true
	}
	for _, id := range []string{"invoice_type", "tax_number", "bank_name", "bank_account", "taxpayer_type"} {
		if !ids[id] {
			t.Fatalf("依赖链缺少 %s，实际 %v", id, ids)
		}
	}
	code, out = doJSON(t, h, "POST", "/api/recompute", map[string]any{"changedFieldId": "invoice_type"})
	if code != 200 {
		t.Fatalf("链上重算失败: %d %v", code, out)
	}
	result := out["result"].(map[string]any)
	conflicts := result["conflicts"].([]any)
	if len(conflicts) != 1 || conflicts[0] != "tax_number" {
		t.Fatalf("链上人工 tax_number 应成为唯一冲突: %v", result)
	}
}

func srvSnapshot(t *testing.T, srv *api.Server) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/state", nil)
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

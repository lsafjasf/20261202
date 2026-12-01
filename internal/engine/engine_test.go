package engine_test

import (
	"strings"
	"testing"
	"time"

	"formhelp/internal/engine"
	"formhelp/internal/mockgen"
	"formhelp/internal/model"
	"formhelp/internal/seed"
)

// chainState 构造 src -> mid -> leaf 三级条件链，以及 date1 -> date2 跨字段链。
func chainState() *model.State {
	return &model.State{
		Seq: 0,
		Fields: []*model.Field{
			{ID: "src", Label: "发票类型", Type: model.TypeSelect, Order: 1,
				Rules: model.Rules{Required: true, Options: []model.Option{
					{Value: "a", Label: "普通票"}, {Value: "b", Label: "专用票旧名"},
				}}},
			{ID: "mid", Label: "税号", Type: model.TypeText, Order: 2,
				Rules: model.Rules{Required: true, MaxLength: 18,
					VisibleWhen: &model.Visibility{Mode: "all", Conditions: []model.Condition{
						{Field: "src", Op: "eq", Value: "b"},
					}}},
				Applied: &model.Copy{Help: "旧文案：当发票类型等于「专用票旧名」时填写，最多 18 个字符。",
					Example: "OLD", Origin: "mock", Revision: 1, UpdatedAt: time.Now()},
			},
			{ID: "leaf", Label: "纳税人身份", Type: model.TypeRadio, Order: 3,
				Rules: model.Rules{Options: []model.Option{{Value: "g", Label: "一般纳税人"}},
					VisibleWhen: &model.Visibility{Mode: "all", Conditions: []model.Condition{
						{Field: "mid", Op: "nonempty"},
					}}},
			},
			{ID: "d1", Label: "下单日期", Type: model.TypeDate, Order: 4, Rules: model.Rules{Required: true}},
			{ID: "d2", Label: "交付日期", Type: model.TypeDate, Order: 5,
				Rules: model.Rules{Required: true, Cross: &model.CrossCheck{Type: "gte", Field: "d1"}}},
			{ID: "manual", Label: "企业名称", Type: model.TypeText, Order: 6,
				Rules: model.Rules{Required: true, MaxLength: 30},
				Applied: &model.Copy{Help: "请填写企业全称，长度不超过 20 个字符。", Example: "测试公司",
					Origin: "manual", Revision: 1, UpdatedAt: time.Now()},
			},
		},
	}
}

func TestImpactPropagatesAlongChain(t *testing.T) {
	st := chainState()
	report, err := engine.Analyze(st, "src")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]model.AffectedNode{}
	for _, n := range report.Affected {
		got[n.FieldID] = n
	}
	if len(got) != 3 {
		t.Fatalf("src 应影响 src/mid/leaf 三个字段，实际 %d: %v", len(got), mapKeys(got))
	}
	if got["leaf"].Depth != 2 {
		t.Fatalf("leaf 应为第 2 层传播，实际 depth=%d path=%v", got["leaf"].Depth, got["leaf"].Path)
	}
	if strings.Join(got["leaf"].Path, "->") != "src->mid->leaf" {
		t.Fatalf("传播路径错误: %v", got["leaf"].Path)
	}
	if len(report.Edges) != 3 {
		t.Fatalf("应有 3 条依赖边（src->mid, mid->leaf, d1->d2），实际 %d: %+v", len(report.Edges), report.Edges)
	}

	dReport, err := engine.Analyze(st, "d1")
	if err != nil {
		t.Fatal(err)
	}
	if len(dReport.Affected) != 2 || dReport.Affected[1].FieldID != "d2" {
		t.Fatalf("跨字段链传播错误: %+v", dReport.Affected)
	}
}

func TestSeedGraphHasDeepChain(t *testing.T) {
	st := seed.DefaultState()
	report, err := engine.Analyze(st, "invoice_type")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]model.AffectedNode{}
	for _, n := range report.Affected {
		byID[n.FieldID] = n
	}
	leaf, ok := byID["taxpayer_type"]
	if !ok || leaf.Depth != 2 {
		t.Fatalf("种子表单应存在 invoice_type->tax_number->taxpayer_type 二级链: %+v", byID)
	}
	for _, id := range []string{"tax_number", "bank_name", "bank_account"} {
		if _, ok := byID[id]; !ok {
			t.Errorf("种子链缺少下游字段 %s", id)
		}
	}
}

func TestValidateRules(t *testing.T) {
	st := chainState()
	bad := model.Rules{MinLength: 10, MaxLength: 2}
	if err := engine.ValidateRules(bad, st.Fields); err == nil {
		t.Error("最小长度大于最大长度应报错")
	}
	badPattern := model.Rules{Pattern: `[0-9`}
	if err := engine.ValidateRules(badPattern, st.Fields); err == nil {
		t.Error("非法正则应报错")
	}
	dangling := model.Rules{VisibleWhen: &model.Visibility{Mode: "all", Conditions: []model.Condition{
		{Field: "ghost", Op: "eq", Value: "x"},
	}}}
	if err := engine.ValidateRules(dangling, st.Fields); err == nil {
		t.Error("引用不存在字段应报错")
	}
	badCross := model.Rules{Cross: &model.CrossCheck{Type: "approx", Field: "d1"}}
	if err := engine.ValidateRules(badCross, st.Fields); err == nil {
		t.Error("非法跨字段类型应报错")
	}
	good := model.Rules{Required: true, MaxLength: 50,
		VisibleWhen: &model.Visibility{Mode: "any", Conditions: []model.Condition{
			{Field: "src", Op: "nonempty"},
		}}}
	if err := engine.ValidateRules(good, st.Fields); err != nil {
		t.Errorf("合法规则不应报错: %v", err)
	}
}

func TestRecomputeManualPreservedAndConflict(t *testing.T) {
	st := chainState()
	gen := mockgen.New()
	result, calls, err := engine.Recompute(st, "manual", gen)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("应为每个受影响字段记录一次模型调用，实际 %d", len(calls))
	}
	if !contains(result.Conflicts, "manual") {
		t.Fatalf("人工字段应进入冲突列表: %+v", result.Conflicts)
	}
	mf := engine.FindField(st, "manual")
	if mf.Applied.Origin != "manual" || !strings.Contains(mf.Applied.Help, "20 个字符") {
		t.Fatal("人工版本必须原样保留")
	}
	if mf.Conflict == nil {
		t.Fatal("应生成待确认冲突")
	}
	joined := strings.Join(mf.Conflict.Reasons, " | ")
	if !strings.Contains(joined, "20") || !strings.Contains(joined, "30") {
		t.Errorf("冲突理由应指出旧文案 20 与新规则 30 的不一致: %s", joined)
	}
	if mf.Conflict.Status != "pending" {
		t.Errorf("冲突初始状态应为 pending，实际 %s", mf.Conflict.Status)
	}

	// 逐字段保留人工版本
	if _, err := engine.ResolveConflictKeep(st, "manual"); err != nil {
		t.Fatal(err)
	}
	if engine.FindField(st, "manual").Conflict != nil {
		t.Error("确认保留后冲突应清除")
	}
	if engine.FindField(st, "manual").Applied.Help != "请填写企业全称，长度不超过 20 个字符。" {
		t.Error("保留决策不得改动人工文案")
	}
}

func TestRecomputeChainAutoUpdatesMockAndKeepsManual(t *testing.T) {
	st := chainState()
	// 源头选项更名，下游条件文案应随之变化。
	src := engine.FindField(st, "src")
	src.Rules.Options[1].Label = "专用票新名（可抵扣）"
	// 把 mid 改成人工版本，验证链上人工版本受保护并带传播路径冲突。
	mid := engine.FindField(st, "mid")
	mid.Applied = &model.Copy{Help: "人工税号说明，当发票类型等于「专用票旧名」时填写。",
		Example: "91110108MA01ABC23X", Origin: "manual", Revision: 3, UpdatedAt: time.Now()}
	mid.History = []model.CopyRevision{{Revision: 2, Help: "旧人工版", Origin: "manual", At: time.Now()}}

	gen := mockgen.New()
	result, _, err := engine.Recompute(st, "src", gen)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(result.Regenerated, "leaf") || !contains(result.Regenerated, "mid") {
		t.Errorf("链上字段都应重算: %+v", result.Regenerated)
	}
	if !contains(result.Conflicts, "mid") {
		t.Errorf("链上人工字段 mid 应产生冲突: %+v", result.Conflicts)
	}
	midNow := engine.FindField(st, "mid")
	if midNow.Applied.Origin != "manual" ||
		!strings.Contains(midNow.Applied.Help, "专用票旧名") ||
		strings.Contains(midNow.Applied.Help, "新名（可抵扣）") {
		t.Fatalf("人工 mid 文案必须原样保留旧版本: %s", midNow.Applied.Help)
	}
	if len(midNow.Conflict.Chain) != 2 || midNow.Conflict.Chain[0] != "src" || midNow.Conflict.Chain[1] != "mid" {
		t.Fatalf("冲突应携带传播路径 src->mid: %v", midNow.Conflict.Chain)
	}
	chainReason := strings.Join(midNow.Conflict.Reasons, " ")
	if !strings.Contains(chainReason, "发票类型") || !strings.Contains(chainReason, "税号") {
		t.Errorf("冲突理由应包含链上字段名: %s", chainReason)
	}
	newHelp := midNow.Conflict.NewProposal.Help
	if !strings.Contains(newHelp, "专用票新名（可抵扣）") {
		t.Errorf("新建议应使用更名后的上游选项: %s", newHelp)
	}

	// leaf 是 Mock 来源且其文案不直接引用选项名（条件是 mid nonempty），
	// 这里验证采纳冲突新建议后状态流转。
	if _, err := engine.AdoptProposal(st, "mid"); err != nil {
		t.Fatal(err)
	}
	midAfter := engine.FindField(st, "mid")
	if midAfter.Applied.Origin != "mock" || midAfter.Applied.Revision != 4 {
		t.Fatalf("采纳后应为 Mock r4，实际 origin=%s rev=%d", midAfter.Applied.Origin, midAfter.Applied.Revision)
	}
	if midAfter.Conflict != nil {
		t.Error("采纳后冲突应清除")
	}
	if len(midAfter.History) < 2 {
		t.Errorf("旧人工版本应进入历史保留，实际 %d 条", len(midAfter.History))
	}
}

func TestLengthMentionContextFilter(t *testing.T) {
	mentions := engine.ExtractLengthMentions("注意不要填成 15 位旧税号；请填写 18 位统一社会信用代码")
	if len(mentions) != 2 {
		t.Fatalf("应抽取 15 位与 18 位两个片段，实际 %+v", mentions)
	}
	f := &model.Field{
		ID: "tax", Label: "信用代码",
		Rules:   model.Rules{MaxLength: 18, PatternHint: "18 位统一社会信用代码"},
		Applied: &model.Copy{Help: "注意不要填成 15 位旧税号；请填写 18 位统一社会信用代码。", Origin: "manual"},
	}
	st := &model.State{Fields: []*model.Field{f}}
	node := model.AffectedNode{FieldID: "tax", Depth: 0, Path: []string{"tax"}}
	reasons := engine.DetectConflictReasons(st, f, node, "tax", f.Label)
	for _, r := range reasons {
		if strings.Contains(r, "15") {
			t.Fatalf("“15 位旧税号”属于错误提醒语境，不应产生长度冲突: %s", r)
		}
	}
}

func TestSaveManualCopyCreatesProtectedVersion(t *testing.T) {
	st := chainState()
	// manual 字段改写
	updated, err := engine.SaveManualCopy(st, "manual", "全新的人工说明，限制 28 字。", "示例")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Applied.Origin != "manual" || updated.Applied.Revision != 2 {
		t.Fatalf("改写后应为 manual r2: %+v", updated.Applied)
	}
	if len(updated.History) != 1 || updated.History[0].Revision != 1 {
		t.Fatalf("原 r1 应归档到历史: %+v", updated.History)
	}
	if _, err := engine.SaveManualCopy(st, "manual", "  ", ""); err == nil {
		t.Error("空说明应被拒绝")
	}
}

func contains(list []string, want string) bool {
	for _, x := range list {
		if x == want {
			return true
		}
	}
	return false
}

func mapKeys(m map[string]model.AffectedNode) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

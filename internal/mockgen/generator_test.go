package mockgen

import (
	"strings"
	"testing"

	"formhelp/internal/model"
)

func testCreditField() (*model.Field, []*model.Field) {
	invoiceType := &model.Field{
		ID:    "invoice_type",
		Label: "发票类型",
		Type:  model.TypeSelect,
		Rules: model.Rules{Options: []model.Option{
			{Value: "normal", Label: "普通发票"},
			{Value: "special", Label: "增值税专用发票"},
		}},
	}
	credit := &model.Field{
		ID:           "tax_number",
		Label:        "统一社会信用代码",
		Purpose:      "增值税专用发票的购买方税务识别号，需与税务登记信息一致。",
		CommonErrors: "误填 15 位旧税号；字母写成小写；混入空格",
		Type:         model.TypeText,
		Rules: model.Rules{
			Required:    true,
			MaxLength:   18,
			Pattern:     `^[0-9A-HJ-NPQRTUWXY]{18}$`,
			PatternHint: "18 位统一社会信用代码（数字与大写字母，不含 I、O、Z、S、V）",
			VisibleWhen: &model.Visibility{Mode: "all", Conditions: []model.Condition{
				{Field: "invoice_type", Op: "eq", Value: "special"},
			}},
		},
	}
	return credit, []*model.Field{invoiceType, credit}
}

func TestGenerateDeterministicAndMarksAligned(t *testing.T) {
	g := New()
	f, all := testCreditField()
	p1 := g.Generate(f, all)
	p2 := g.Generate(f, all)
	if p1.Help != p2.Help || p1.Example != p2.Example {
		t.Fatal("Mock 生成必须是确定性的")
	}
	if p1.Model != ModelName {
		t.Fatalf("模型标识异常: %s", p1.Model)
	}
	if !strings.Contains(p1.Help, "增值税专用发票") {
		t.Errorf("说明应包含条件选项名: %s", p1.Help)
	}
	if p1.Example != "91110108MA01ABC23X" {
		t.Errorf("信用代码示例不符合预期: %q", p1.Example)
	}
	if len(p1.Marks) < 3 {
		t.Fatalf("应至少标注条件/长度/格式三处歧义，实际 %d: %+v", len(p1.Marks), p1.Marks)
	}
	for _, m := range p1.Marks {
		text := p1.Help
		if m.Target == "example" {
			text = p1.Example
		}
		chars := []rune(text)
		if m.End <= 0 {
			t.Errorf("标注缺少偏移: %+v", m)
			continue
		}
		if string(chars[m.Start:m.End]) != m.Quote {
			t.Errorf("标注偏移与引用不一致: quote=%q got=%q mark=%+v", m.Quote, string(chars[m.Start:m.End]), m)
		}
		if m.Reason == "" || m.Suggestion == "" {
			t.Errorf("歧义标注必须包含原因与建议: %+v", m)
		}
	}
	if sig := InputSig(f); len(sig) != 12 || sig != InputSig(f) {
		t.Fatalf("输入签名异常: %q", sig)
	}
}

func TestGeneratePlainFieldExample(t *testing.T) {
	g := New()
	phone := &model.Field{ID: "phone", Label: "联系手机", Type: model.TypePhone,
		Rules: model.Rules{Required: true, Pattern: `^1[3-9]\d{9}$`, PatternHint: "11 位大陆手机号"}}
	p := g.Generate(phone, nil)
	if p.Example != "13812345678" {
		t.Errorf("手机号示例错误: %q", p.Example)
	}
	if !strings.Contains(p.Help, "11 位") {
		t.Errorf("说明应包含格式要点: %s", p.Help)
	}
}

func TestParseErrorItems(t *testing.T) {
	items := ParseErrorItems("填写简称；字数超限、字母小写\n混入空格")
	want := []string{"填写简称", "字数超限", "字母小写"}
	if len(items) != len(want) {
		t.Fatalf("解析结果 %v，期望 %v", items, want)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("第 %d 项 %q，期望 %q（全部 %v）", i, items[i], want[i], items)
		}
	}
}

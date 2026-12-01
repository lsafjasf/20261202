package mockmodel

import "testing"

func TestParseSuccess(t *testing.T) {
	text := "商户: 云岭科技\n发票号: INV-001\n金额: ￥3,200.00\n开票日期: 2026年11月20日"
	got, err := Parse(text)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Merchant != "云岭科技" {
		t.Errorf("merchant = %q", got.Merchant)
	}
	if got.Amount != 3200 {
		t.Errorf("amount = %v, want 3200", got.Amount)
	}
	if got.Currency != "CNY" {
		t.Errorf("currency = %q", got.Currency)
	}
	if got.InvoiceDate != "2026-11-20" {
		t.Errorf("date = %q", got.InvoiceDate)
	}
	if got.InvoiceNo != "INV-001" {
		t.Errorf("invoice no = %q", got.InvoiceNo)
	}
}

func TestParseMissingFields(t *testing.T) {
	if _, err := Parse("商户: 某公司\n金额: 100"); err == nil {
		t.Fatal("expected error for missing date")
	}
	if _, err := Parse("完全无法识别的文本"); err == nil {
		t.Fatal("expected error for unparseable text")
	}
}

func TestAmountFormats(t *testing.T) {
	cases := map[string]float64{
		"金额: 3200":          3200,
		"金额: 3,200.00":      3200,
		"金额: ￥1,234,567.89": 1234567.89,
		"金额: 99.5":          99.5,
		"金额: -50":           -50,
	}
	for text, want := range cases {
		got, err := Parse(text + "\n商户: 测试公司\n开票日期: 2026-01-01")
		if err != nil {
			t.Errorf("%q: unexpected error %v", text, err)
			continue
		}
		if got.Amount != want {
			t.Errorf("%q: amount = %v, want %v", text, got.Amount, want)
		}
	}
}

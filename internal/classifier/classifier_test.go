package classifier

import (
	"testing"

	"expenseclassifier/internal/domain"
	"expenseclassifier/internal/store"
)

func TestClassifyPriority(t *testing.T) {
	c := New(store.DefaultRules())

	got := c.Classify("星巴克咖啡", "拿铁", 38)
	if got.Source != domain.SourceMerchant || got.Category != "餐饮" || got.Score < 0.9 {
		t.Fatalf("商户规则优先, got %+v", got)
	}

	got = c.Classify("未知小店", "高铁票", 550)
	if got.Source != domain.SourceKeyword || got.Category != "交通" {
		t.Fatalf("关键词规则应在预算规则之前, got %+v", got)
	}

	got = c.Classify("未知小店", "杂项采购", 6000)
	if got.Source != domain.SourceBudget || got.RuleVer != "v1" {
		t.Fatalf("金额命中预算规则, got %+v", got)
	}

	got = c.Classify("未知小店", "杂项", 50)
	if got.Source != domain.SourceMock || got.Score >= 0.7 {
		t.Fatalf("兜底模型应为低置信度, got %+v", got)
	}
}

func TestParseCSVAndHash(t *testing.T) {
	csv := "商户,描述,金额,币种,日期\n星巴克,咖啡,38.5,CNY,2026-12-01\n滴滴,打车,80,,\n"
	recs, err := ParseCSV(strReader(csv))
	if err != nil || len(recs) != 2 {
		t.Fatalf("解析失败: %v %d", err, len(recs))
	}
	if recs[0].Currency != "CNY" || recs[1].Currency != "CNY" {
		t.Fatalf("币种默认值错误: %+v", recs)
	}
	h1 := InputHash(recs[0].Merchant, recs[0].Desc, recs[0].Amount, recs[0].Currency, recs[0].Date)
	h2 := InputHash("星巴克", "咖啡", 38.5, "CNY", "2026-12-01")
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("输入哈希不稳定: %s vs %s", h1, h2)
	}
}

func TestParseCSVEnglishHeader(t *testing.T) {
	csv := "merchant,description,amount,date\nAcme,stationery,12.3,2026-12-01\n"
	recs, err := ParseCSV(strReader(csv))
	if err != nil || len(recs) != 1 || recs[0].Merchant != "Acme" {
		t.Fatalf("英文表头解析失败: %v %+v", err, recs)
	}
}

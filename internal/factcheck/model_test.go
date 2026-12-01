package factcheck

import (
	"context"
	"strings"
	"testing"
)

const sampleText = `星澜科技今日宣布，公司于2026年12月2日在上海发布星澜 X1 智能眼镜，并同步开放企业版预约。

星澜 X1 智能眼镜整机重量38克，官方标称单次充电续航12小时。星澜科技称，首批产品将于2027年1月15日发货，起售价为2499元。

星澜科技创始人周明表示：“我们希望让轻量AI眼镜真正进入日常工作，而不是停留在演示视频里。”公司预计，新品首年出货量将达到40万台，较上一代增长35%。`

func TestLocalMockExtractSample(t *testing.T) {
	model := NewLocalMock()
	drafts, err := model.Extract(context.Background(), sampleText)
	if err != nil {
		t.Fatal(err)
	}
	byCategory := map[string][]Draft{}
	runes := []rune(sampleText)
	for _, draft := range drafts {
		byCategory[draft.Category] = append(byCategory[draft.Category], draft)
		if draft.Span.Start < 0 || draft.Span.End > len(runes) || draft.Span.Start >= draft.Span.End {
			t.Fatalf("invalid span for %q: %+v", draft.Value, draft.Span)
		}
		got := string(runes[draft.Span.Start:draft.Span.End])
		if got != draft.Value {
			t.Fatalf("span mismatch: value %q at span %q", draft.Value, got)
		}
	}
	for _, category := range []string{CategoryCompany, CategoryProduct, CategoryTime, CategoryNumber, CategoryQuote} {
		if len(byCategory[category]) == 0 {
			t.Errorf("expected at least one %s fact, got none", category)
		}
	}
	if !hasFact(byCategory[CategoryCompany], "星澜科技") {
		t.Errorf("missing company 星澜科技: %+v", byCategory[CategoryCompany])
	}
	if !hasFact(byCategory[CategoryProduct], "星澜 X1 智能眼镜") {
		t.Errorf("missing product 星澜 X1 智能眼镜: %+v", byCategory[CategoryProduct])
	}
	for _, draft := range byCategory[CategoryCompany] {
		if draft.Value == "公司" || draft.Value == "智能" {
			t.Errorf("generic company candidate leaked: %+v", draft)
		}
	}
	if !hasFact(byCategory[CategoryNumber], "2499元") {
		t.Errorf("missing number 2499元: %+v", byCategory[CategoryNumber])
	}
	if !hasFactPrefix(byCategory[CategoryNumber], "40万") {
		t.Errorf("missing unit number 40万台: %+v", byCategory[CategoryNumber])
	}
	second := findDraft(byCategory[CategoryNumber], "2499元")
	if second.Span.Paragraph != 2 {
		t.Errorf("expected paragraph 2, got %d", second.Span.Paragraph)
	}
}

func TestLocalMockExtractsQuotedProductAfterAnnouncement(t *testing.T) {
	text := "灵犀科技今日推出了“灵犀 Air 智能眼镜”，并开放预约。"
	drafts, err := NewLocalMock().Extract(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	var products []Draft
	for _, draft := range drafts {
		if draft.Category == CategoryProduct {
			products = append(products, draft)
		}
	}
	product := findDraft(products, "灵犀 Air 智能眼镜")
	if product.Value == "" {
		t.Fatalf("quoted product was not extracted: %+v", products)
	}
	runes := []rune(text)
	if got := string(runes[product.Span.Start:product.Span.End]); got != "灵犀 Air 智能眼镜" {
		t.Fatalf("quoted product span mismatch: %q", got)
	}
}

func hasFact(drafts []Draft, value string) bool {
	return findDraft(drafts, value).Value != ""
}

func hasFactPrefix(drafts []Draft, prefix string) bool {
	for _, draft := range drafts {
		if strings.HasPrefix(draft.Value, prefix) {
			return true
		}
	}
	return false
}

func findDraft(drafts []Draft, value string) Draft {
	for _, draft := range drafts {
		if draft.Value == value {
			return draft
		}
	}
	return Draft{}
}

package model

import "testing"

func TestRewriteQuestionMarkIdempotent(t *testing.T) {
	text := "星云引擎迎来新进展"
	first := Rewrite(text, "改成问句")
	if first != text+"？" {
		t.Fatalf("unexpected first rewrite: %q", first)
	}
	second := Rewrite(first, "改成问句")
	if second != first {
		t.Fatalf("question rewrite must be idempotent, got %q", second)
	}
}

func TestRewriteShortenKeepsResultStable(t *testing.T) {
	text := "一二三四五六七八九十一二三四五六七八九十一二三四五"
	first := Rewrite(text, "精简缩短")
	if len([]rune(first)) != 14 {
		t.Fatalf("want 14 runes, got %d", len([]rune(first)))
	}
	if Rewrite(first, "精简缩短") != first {
		t.Fatal("shortening an already short title must be stable")
	}
}

func TestGenerateTitlesReturnsFive(t *testing.T) {
	facts := Extract("《星河芯片》2026年营收增长25%", 1)
	titles := GenerateTitles(facts, "《星河芯片》2026年营收增长25%")
	if len(titles) != 5 {
		t.Fatalf("want 5 titles, got %d", len(titles))
	}
	seen := map[string]bool{}
	for _, title := range titles {
		if title == "" || seen[title] {
			t.Fatalf("duplicate or empty title: %q", title)
		}
		seen[title] = true
	}
}

package main

import (
	"strings"
	"testing"
)

func TestSplitSentences(t *testing.T) {
	got := splitSentences("第一句。第二句！\n第三句。")
	if len(got) != 3 || got[0] != "第一句。" || got[2] != "第三句。" {
		t.Fatalf("unexpected split: %#v", got)
	}
}

func gapTexts(t *Thread) []string {
	var out []string
	for _, item := range detectGaps(t) {
		out = append(out, item.Text)
	}
	return out
}

func TestDetectGaps(t *testing.T) {
	thread := &Thread{ID: "x", Messages: []Message{
		{ID: "a", From: "u1", Body: "正文。", SentAt: "2026-01-02T10:00:00Z",
			Attachments: []Attachment{{Name: "f.xlsx", Present: true}}},
		{ID: "b", From: "u2", Body: "请看《missing.pdf》。", SentAt: "2026-01-01T09:00:00Z"}, // 时间乱序
		{ID: "a-copy", From: "u1", Body: "正文。", SentAt: "2026-01-02T10:00:00Z", CopyOf: "a",
			Attachments: []Attachment{{Name: "f.xlsx", Present: false}}}, // 副本 + 重名 + 缺失
	}}
	gaps := strings.Join(gapTexts(thread), "\n")
	for _, want := range []string{"多副本", "缺失", "重名", "乱序", "missing.pdf"} {
		if !strings.Contains(gaps, want) {
			t.Errorf("gap %q not found in:\n%s", want, gaps)
		}
	}
}

func TestGenerateKeepsRefs(t *testing.T) {
	thread := &Thread{ID: "x", Messages: []Message{
		{ID: "m1", From: "u", Body: "背景说明。请尽快确认。", SentAt: "2026-01-01T00:00:00Z"},
	}}
	sum := generateSummary(thread)
	if sum.Sections[0].Items[0].Refs[0] != (Ref{MessageID: "m1", Sentence: 0}) {
		t.Errorf("background ref wrong: %+v", sum.Sections[0].Items[0].Refs)
	}
	if sum.Sections[2].Items[0].Refs[0] != (Ref{MessageID: "m1", Sentence: 1}) {
		t.Errorf("todo ref wrong: %+v", sum.Sections[2].Items[0].Refs)
	}
}

func TestMergeRespectsLocks(t *testing.T) {
	prev := &Summary{Sections: []Section{
		{Key: "todo", Title: "待回复事项", Locked: true, Items: []Item{{Text: "人工修改"}}},
	}}
	fresh := &Summary{Sections: []Section{
		{Key: "background", Title: "背景", Items: []Item{{Text: "新背景"}}},
		{Key: "todo", Title: "待回复事项", Items: []Item{{Text: "模型新输出"}}},
	}}
	merged := mergeSummary(prev, fresh)
	if merged.Sections[0].Items[0].Text != "新背景" {
		t.Error("unlocked section should be regenerated")
	}
	if merged.Sections[1].Items[0].Text != "人工修改" {
		t.Error("locked section should be preserved")
	}
}

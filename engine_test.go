package main

import (
	"strings"
	"testing"
	"time"
)

func TestBuildSummaryMergesCrossDayAndKeepsFinalOwner(t *testing.T) {
	submissions := []Submission{
		{
			ID: "prev", Person: "陈曦", Timezone: "America/Los_Angeles", Date: "2026-12-01",
			Today:      []string{"完成摘要生成接口"},
			ReportedAt: parseTime("2026-12-01T16:00:00Z"),
		},
		{
			ID: "old", Person: "陈曦", Timezone: "America/Los_Angeles", Date: "2026-12-02",
			Yesterday:  []string{"完成摘要生成接口"},
			ReportedAt: parseTime("2026-12-02T01:00:00Z"),
		},
		{
			ID: "new", Person: "Maya", Timezone: "Asia/Singapore", Date: "2026-12-02",
			Yesterday:  []string{"完成摘要生成接口"},
			ReportedAt: parseTime("2026-12-02T02:00:00Z"),
		},
	}

	summary := buildSummary("2026-12-02", submissions, nil, parseTime("2026-12-02T03:00:00Z"))
	var matches []SummaryPoint
	for _, section := range summary.Sections {
		for _, point := range section.Points {
			if point.Text == "完成摘要生成接口" {
				matches = append(matches, point)
			}
		}
	}
	if len(matches) != 1 {
		t.Fatalf("expected one merged point, got %d", len(matches))
	}
	if got := matches[0].Owners[0]; got != "Maya" {
		t.Fatalf("expected final owner Maya, got %q", got)
	}
	if got := len(matches[0].Sources); got != 3 {
		t.Fatalf("expected all three sources, got %d", got)
	}
}

func TestBlockerTimelinePreservesOwnerHistory(t *testing.T) {
	submissions := []Submission{
		{
			ID: "old", Person: "林悦", Timezone: "Asia/Shanghai", Date: "2026-12-02",
			Blockers:   []BlockerInput{{Title: "设计稿验收等待确认", Owner: "林悦", Status: "open", Note: "等待产品"}},
			ReportedAt: parseTime("2026-12-02T01:00:00Z"),
		},
		{
			ID: "new", Person: "陈曦", Timezone: "America/Los_Angeles", Date: "2026-12-02",
			Blockers:   []BlockerInput{{Title: "设计稿验收等待确认", Owner: "陈曦", Status: "in_progress", Note: "已接手"}},
			ReportedAt: parseTime("2026-12-02T03:00:00Z"),
		},
	}

	summary := buildSummary("2026-12-02", submissions, nil, parseTime("2026-12-02T04:00:00Z"))
	var blocker *SummaryPoint
	for _, section := range summary.Sections {
		if section.Topic != "阻塞与依赖" {
			continue
		}
		blocker = &section.Points[0]
	}
	if blocker == nil {
		t.Fatal("expected blocker point")
	}
	if len(blocker.Timeline) != 2 {
		t.Fatalf("expected two timeline events, got %d", len(blocker.Timeline))
	}
	if blocker.Timeline[0].Owner != "林悦" || blocker.Timeline[1].Owner != "陈曦" {
		t.Fatalf("unexpected timeline owners: %#v", blocker.Timeline)
	}
	if strings.Join(blocker.Owners, ",") != "陈曦,林悦" {
		t.Fatalf("expected final owner then history, got %#v", blocker.Owners)
	}
	if blocker.Status != "in_progress" {
		t.Fatalf("expected latest status, got %q", blocker.Status)
	}
}

func TestPreviousDate(t *testing.T) {
	if got := previousDate("2026-03-01"); got != "2026-02-28" {
		t.Fatalf("unexpected previous date: %s", got)
	}
	if got := displayDate("2026-12-02"); got != "12月2日" {
		t.Fatalf("unexpected display date: %s", got)
	}
	if got := normalizeText("完成 API：去重！"); got != "完成api去重" {
		t.Fatalf("unexpected normalized text: %s", got)
	}
}

func TestCleanLinesDeduplicates(t *testing.T) {
	got := cleanLines([]string{" - 完成接口 ", "完成接口", "补齐测试", ""})
	if len(got) != 2 || got[0] != "完成接口" || got[1] != "补齐测试" {
		t.Fatalf("unexpected lines: %#v", got)
	}
}

func TestStorePersistsSubmission(t *testing.T) {
	path := t.TempDir() + "/store.json"
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	before := len(store.Submissions("2026-12-02"))
	_, err = store.AddSubmission(Submission{
		Person: "测试成员", Timezone: "UTC", Date: "2026-12-02",
		Today: []string{"验证 JSON 持久化"}, ReportedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reloaded.Submissions("2026-12-02")); got != before+1 {
		t.Fatalf("expected persisted submission, before=%d after=%d", before, got)
	}
}

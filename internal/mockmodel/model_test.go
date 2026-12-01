package mockmodel_test

import (
	"testing"
	"time"

	"goalflow/internal/domain"
	"goalflow/internal/mockmodel"
)

func TestSuggestDeterministicAndMeasurable(t *testing.T) {
	now := time.Date(2026, 12, 2, 1, 30, 0, 0, time.UTC)
	req := domain.SuggestionRequest{
		Text:    "我负责订单系统，希望提升性能，优化接口响应，加强监控，做好代码质量。",
		Quarter: "2027Q1",
	}
	a := mockmodel.Suggest(req, now)
	b := mockmodel.Suggest(req, now)
	if a.Model != mockmodel.ModelName {
		t.Fatalf("unexpected model name %q", a.Model)
	}
	if len(a.Goals) < 3 {
		t.Fatalf("expected >=3 goals, got %d", len(a.Goals))
	}
	for i, g := range a.Goals {
		if g.Title == "" || g.Metric == "" || g.TargetValue == "" {
			t.Fatalf("goal %d missing measurable fields: %+v", i, g)
		}
		if len(g.Checkpoints) != 3 {
			t.Fatalf("goal %d has %d checkpoints", i, len(g.Checkpoints))
		}
		for _, cp := range g.Checkpoints {
			if _, err := time.Parse("2006-01-02", cp.Deadline); err != nil {
				t.Fatalf("bad deadline %q: %v", cp.Deadline, err)
			}
		}
	}
	if len(a.VagueSpans) < 4 {
		t.Fatalf("expected vague spans, got %d", len(a.VagueSpans))
	}
	runes := []rune(req.Text)
	for _, sp := range a.VagueSpans {
		if string(runes[sp.Start:sp.End]) != sp.Term {
			t.Fatalf("offset mismatch: %q vs %q", string(runes[sp.Start:sp.End]), sp.Term)
		}
	}
	// Deterministic content apart from GeneratedAt.
	if a.Goals[0].Title != b.Goals[0].Title || a.VagueSpans[0].Term != b.VagueSpans[0].Term {
		t.Fatal("suggestion is not deterministic")
	}
	// Numeric baseline extraction feeds a quantified target.
	withNumber := mockmodel.Suggest(domain.SuggestionRequest{
		Text: "把接口延迟从 380ms 优化到更低，提升性能。", Quarter: "2027Q1",
	}, now)
	perf := withNumber.Goals[0]
	if perf.Baseline == "" || perf.TargetValue == "" {
		t.Fatalf("numeric input should produce baseline/target: %+v", perf)
	}
}

func TestQuarterStartAndDeadline(t *testing.T) {
	start := mockmodel.QuarterStart("2027Q1")
	if start.Format("2006-01-02") != "2027-01-01" {
		t.Fatalf("Q1 start = %s", start.Format("2006-01-02"))
	}
	if got := mockmodel.Deadline(start, 84); got != "2027-03-26" {
		t.Fatalf("deadline +84 = %s, want 2027-03-26", got)
	}
}

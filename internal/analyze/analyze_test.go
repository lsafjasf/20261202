package analyze

import (
	"strings"
	"testing"

	"focusreview/internal/domain"
	"focusreview/internal/scoring"
)

func TestNormalizeReasonSynonymsMerge(t *testing.T) {
	cases := map[string]string{
		"手机通知": "phone_notify",
		"微信消息": "phone_notify",
		"手机震动": "phone_notify",
		"手机推送": "phone_notify",
		"同事找我": "colleague_interrupt",
		"旁边吵":  "noise",
		"噪音":   "noise",
		"走神":   "mind_wander",
		"临时会议": "meeting",
	}
	for raw, wantKey := range cases {
		key, label := NormalizeReason(raw)
		if key != wantKey {
			t.Errorf("NormalizeReason(%q) key = %q, want %q (label=%q)", raw, key, wantKey, label)
		}
	}
	// Unknown but identical free text must still merge via raw-derived key.
	k1, _ := NormalizeReason("走廊打印故障")
	k2, _ := NormalizeReason(" 走廊打印故障 ")
	if k1 != k2 || !strings.HasPrefix(k1, "raw:") {
		t.Fatalf("unknown wording should get stable raw key: %q vs %q", k1, k2)
	}
}

func TestAnalyzeDeviationAndSuggestions(t *testing.T) {
	a := Analyze(SessionInput{
		PlannedMin: 120, ActualMin: 70,
		Interruptions: []domain.Interruption{
			{RawReason: "手机通知", Count: 3},
			{RawReason: "微信消息", Count: 1},
			{RawReason: "同事打断", Count: 1},
		},
	}, scoring.Current())
	if a.DeviationMin != -50 {
		t.Fatalf("deviation = %d, want -50", a.DeviationMin)
	}
	if a.AdherencePct != 58.3 {
		t.Fatalf("adherence = %v, want 58.3", a.AdherencePct)
	}
	if a.InterruptionCount != 5 {
		t.Fatalf("interruption count = %d, want 5", a.InterruptionCount)
	}
	if len(a.CommonReasons) == 0 || a.CommonReasons[0].ReasonKey != "phone_notify" || a.CommonReasons[0].Count != 4 {
		t.Fatalf("top reason wrong: %+v", a.CommonReasons)
	}
	if len(a.Suggestions) < 2 {
		t.Fatalf("expected suggestions, got %v", a.Suggestions)
	}
	if !strings.Contains(a.DraftConclusion, "120") || !strings.Contains(a.DraftConclusion, "70") {
		t.Fatalf("draft conclusion missing numbers: %s", a.DraftConclusion)
	}
}

func TestMatchAdjustment(t *testing.T) {
	if key, _, ok := MatchAdjustment("专注前把手机放到抽屉并开勿扰"); !ok || key != "phone_notify" {
		t.Fatalf("phone adjustment not matched: key=%q ok=%v", key, ok)
	}
	if _, _, ok := MatchAdjustment("把计划拆成 45 分钟小块"); ok {
		t.Fatal("pure planning text should not match a reason category")
	}
}

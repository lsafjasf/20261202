package merge_test

import (
	"testing"
	"time"

	"focusreview/internal/merge"
	"focusreview/internal/scoring"
	"focusreview/internal/seed"
)

func TestBuildCrossWeekReport(t *testing.T) {
	data := seed.Build()
	report, err := merge.Build(
		[]string{"2026-W47", "2026-W48", "2026-W49"},
		data.Sessions, data.Reviews, scoring.Current(),
		time.Date(2026, 12, 2, 21, 0, 0, 0, time.FixedZone("CST", 8*3600)),
	)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	if report.PreservedRecordCount != 11 {
		t.Fatalf("preserved records = %d, want 11", report.PreservedRecordCount)
	}
	if len(report.RawSessions) != 11 {
		t.Fatalf("raw sessions in report = %d", len(report.RawSessions))
	}

	// W47 review was saved under rule v1 -> flagged not comparable.
	var w47 *merge.WeekComparison
	for i := range report.Weeks {
		if report.Weeks[i].WeekID == "2026-W47" {
			w47 = &report.Weeks[i]
		}
	}
	if w47 == nil {
		t.Fatal("W47 missing from week comparisons")
	}
	if w47.Comparable {
		t.Fatal("W47 (rule v1) must be marked not comparable against current v2")
	}
	if w47.IncomparableReason == "" {
		t.Fatal("expected incomparable reason text")
	}

	// Phone variants across three weeks merge into one category with 12 hits
	// (8 in W47 + 2 in W48 + 2 in W49) and four distinct raw wordings.
	var phone *merge.MergedReason
	for i := range report.MergedReasons {
		if report.MergedReasons[i].ReasonKey == "phone_notify" {
			phone = &report.MergedReasons[i]
		}
	}
	if phone == nil {
		t.Fatal("phone_notify merged reason missing")
	}
	if phone.TotalCount != 12 {
		t.Fatalf("phone total = %d, want 12", phone.TotalCount)
	}
	wantAliases := map[string]bool{"手机通知": false, "微信消息": false, "手机震动": false, "手机推送": false}
	if len(phone.Aliases) != 4 {
		t.Fatalf("phone aliases = %v, want 4 raw wordings", phone.Aliases)
	}
	for _, a := range phone.Aliases {
		if _, ok := wantAliases[a]; ok {
			wantAliases[a] = true
		}
	}
	for raw, seen := range wantAliases {
		if !seen {
			t.Errorf("raw wording %q not preserved in aliases", raw)
		}
	}

	// Task version alignment must separate t_focus v1/v2/v3.
	var focus *merge.TaskVersionAlignment
	for i := range report.TaskAlignments {
		if report.TaskAlignments[i].TaskID == "t_focus_review" {
			focus = &report.TaskAlignments[i]
		}
	}
	if focus == nil || len(focus.Versions) != 3 {
		t.Fatalf("focus task versions = %+v", focus)
	}
	if focus.Versions[0].TaskVersion != "v1" || focus.Versions[2].TaskVersion != "v3" {
		t.Fatalf("versions not ordered: %s, %s", focus.Versions[0].TaskVersion, focus.Versions[2].TaskVersion)
	}
	if focus.Trend != "improved" {
		t.Fatalf("focus v1->v3 trend = %q (%s), want improved", focus.Trend, focus.TrendLabel)
	}

	// Adjustment effect: W47 phone adjustment -> W48 phone count 8 -> 2.
	var phoneEffect *merge.AdjustmentEffect
	for i := range report.AdjustmentEffects {
		e := &report.AdjustmentEffects[i]
		if e.MatchedKey == "phone_notify" && e.FromWeek == "2026-W47" && e.ToWeek == "2026-W48" {
			phoneEffect = e
		}
	}
	if phoneEffect == nil {
		t.Fatal("W47->W48 phone adjustment effect missing")
	}
	if phoneEffect.BeforeCount != 8 || phoneEffect.AfterCount != 2 || phoneEffect.Verdict != "improved" {
		t.Fatalf("unexpected phone effect: %+v", phoneEffect)
	}

	// Original raw reasons must remain on the session records.
	foundRaw := false
	for _, s := range report.RawSessions {
		for _, it := range s.Interruptions {
			if it.RawReason == "手机震动" {
				foundRaw = true
			}
		}
	}
	if !foundRaw {
		t.Fatal("original raw wording was lost from preserved sessions")
	}
}

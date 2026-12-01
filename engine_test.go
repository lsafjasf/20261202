package main

import (
	"testing"
	"time"
)

func testTime() time.Time {
	return time.Date(2026, 12, 2, 10, 0, 0, 0, time.FixedZone("CST", 8*60*60))
}

func TestRecalculateOnlyAffectedBranch(t *testing.T) {
	st := seedState(testTime())
	affected := Recalculate(st, []string{"ACT-201"}, testTime())
	want := map[string]bool{"ACT-201": true, "DEC-101": true}
	if len(affected) != len(want) {
		t.Fatalf("affected = %v, want only %v", affected, want)
	}
	for _, id := range affected {
		if !want[id] {
			t.Fatalf("unexpected affected node %s in %v", id, affected)
		}
	}
}

func TestRecalculateDecisionBranchIncludesFollowUps(t *testing.T) {
	st := seedState(testTime())
	affected := Recalculate(st, []string{"DEC-102"}, testTime())
	seen := make(map[string]bool)
	for _, id := range affected {
		seen[id] = true
	}
	for _, id := range []string{"DEC-102", "ACT-203", "TASK-302"} {
		if !seen[id] {
			t.Fatalf("%s not included in %v", id, affected)
		}
	}
	if seen["ACT-201"] || seen["DEC-101"] {
		t.Fatalf("unrelated branch recalculated: %v", affected)
	}
}

func TestDeriveOverdueAndDueSoon(t *testing.T) {
	now := testTime()
	action := &Action{ID: "ACT-T", DueDate: "2026-12-01", Status: actionOpen}
	view := deriveAction(action, now)
	if !view.Overdue || view.Health != healthOverdue {
		t.Fatalf("expected overdue, got %+v", view)
	}
	action.DueDate = "2026-12-04"
	view = deriveAction(action, now)
	if view.Overdue || view.Health != healthDueSoon || view.DaysToDue != 2 {
		t.Fatalf("expected due soon with 2 days, got %+v", view)
	}
}

func TestSupersededNodesDoNotRaiseAttention(t *testing.T) {
	st := seedState(testTime())
	for _, id := range []string{"DEC-103", "ACT-204"} {
		if view := st.Derived[id]; view == nil || view.Health != healthSuperseded || view.Attention {
			t.Fatalf("%s should be superseded without attention, got %+v", id, view)
		}
	}
}

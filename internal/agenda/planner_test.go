package agenda

import "testing"

func testInputs() GenerateRequest {
	return GenerateRequest{
		GoalID:  "decision",
		StartAt: "2026-12-02T10:00",
		Attendees: []Attendee{
			{ID: "a1", Name: "张三"}, {ID: "a2", Name: "李四"}, {ID: "a3", Name: "王五"},
		},
		Materials: []Material{
			{ID: "m1", Title: "方案对比", Kind: "doc", Pages: 12},
			{ID: "m2", Title: "数据周报", Kind: "sheet", Pages: 8},
		},
	}
}

func TestGenerateScheduleAndTotals(t *testing.T) {
	a, err := Generate(testInputs())
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if len(a.Items) != 4 {
		t.Fatalf("expected 4 items (opening + 2 materials + closing), got %d", len(a.Items))
	}
	if a.TotalMin != 49 {
		t.Fatalf("expected total 49, got %d", a.TotalMin)
	}
	if a.PlannedMin != 60 || a.OvertimeMin != 0 {
		t.Fatalf("expected planned 60 / overtime 0, got planned %d overtime %d", a.PlannedMin, a.OvertimeMin)
	}
	if a.Items[0].StartLabel != "10:00" || a.Items[len(a.Items)-1].EndLabel != "10:49" {
		t.Fatalf("unexpected schedule bounds: first=%s lastEnd=%s",
			a.Items[0].StartLabel, a.Items[len(a.Items)-1].EndLabel)
	}
	for _, it := range a.Items {
		if it.Goal == "" {
			t.Errorf("item %s missing discussion goal", it.ID)
		}
	}
}

func TestRecalculateKeepsLockedItemAndReportsOvertime(t *testing.T) {
	gen, err := Generate(testInputs())
	if err != nil {
		t.Fatal(err)
	}

	// Organizer locks the first material item and manually extends it to 30m.
	locked := gen.Items[1]
	if locked.SourceKey != "material:m1" {
		t.Fatalf("unexpected item at index 1: %s", locked.SourceKey)
	}
	locked.Locked = true
	locked.DurationMin = 30
	gen.Items[1] = locked

	req := RecalcRequest{GenerateRequest: testInputs(), Items: gen.Items}
	req.Attendees = append(req.Attendees,
		Attendee{ID: "a4", Name: "赵六"}, Attendee{ID: "a5", Name: "钱七"},
		Attendee{ID: "a6", Name: "孙八"}, Attendee{ID: "a7", Name: "周九"}, Attendee{ID: "a8", Name: "吴十"})
	req.Materials = append(req.Materials, Material{ID: "m3", Title: "路线图", Kind: "slides", Pages: 20})

	got, err := Recalculate(req)
	if err != nil {
		t.Fatalf("Recalculate returned error: %v", err)
	}

	if len(got.Items) != 5 {
		t.Fatalf("expected 5 items after adding m3, got %d", len(got.Items))
	}
	// Locked item keeps identity, position, order and manual duration.
	kept := got.Items[1]
	if kept.ID != locked.ID || kept.SourceKey != "material:m1" {
		t.Fatalf("locked item moved/replaced: %+v", kept)
	}
	if !kept.Locked || kept.DurationMin != 30 {
		t.Fatalf("locked duration not preserved: %+v", kept)
	}
	if kept.SuggestedDurationMin != 22 {
		t.Fatalf("expected recomputed suggestion 22 for m1 with 8 attendees, got %d", kept.SuggestedDurationMin)
	}
	if kept.OvertimeMin != 8 {
		t.Fatalf("expected locked overtime 8, got %d", kept.OvertimeMin)
	}
	// Unlocked items adopt recomputed durations.
	if got.Items[0].DurationMin != 9 { // opening 5 + 4 attendee boost over threshold 4
		t.Errorf("opening not recalculated: %d", got.Items[0].DurationMin)
	}
	if got.Items[2].DurationMin != 22 { // m2 sheet: 10 + 4 pages bonus + 3 goal extra + 5 attendee
		t.Errorf("m2 not recalculated: %d", got.Items[2].DurationMin)
	}
	// New material inserted before the closing block.
	if got.Items[3].SourceKey != "material:m3" || got.Items[4].SourceKey != "goal:closing" {
		t.Fatalf("new material inserted at wrong position: %s then %s",
			got.Items[3].SourceKey, got.Items[4].SourceKey)
	}
	if got.TotalMin != 100 || got.OvertimeMin != 40 {
		t.Fatalf("expected total 100 / overtime 40, got %d / %d", got.TotalMin, got.OvertimeMin)
	}
	if len(got.Warnings) < 2 {
		t.Fatalf("expected overtime warnings, got %v", got.Warnings)
	}
}

func TestRecalculateGoalChangeAddsGoalBlock(t *testing.T) {
	gen, _ := Generate(testInputs())
	req := RecalcRequest{GenerateRequest: testInputs(), Items: gen.Items}
	req.GoalID = "brainstorm"

	got, err := Recalculate(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedMin != 90 {
		t.Errorf("planned min should follow new goal, got %d", got.PlannedMin)
	}
	hasIdeation := false
	closingIdx := -1
	for i, it := range got.Items {
		if it.SourceKey == "goal:extra:ideation" {
			hasIdeation = true
			if i+1 < len(got.Items) && got.Items[i+1].SourceKey != "goal:closing" {
				t.Errorf("ideation block should sit right before closing")
			}
		}
		if it.SourceKey == "goal:closing" {
			closingIdx = i
		}
	}
	if !hasIdeation || closingIdx < 0 {
		t.Fatalf("brainstorm extra block missing: %+v", got.Items)
	}
}

func TestRecalculateRemovedSourceKeepsLockedDropsUnlocked(t *testing.T) {
	gen, _ := Generate(testInputs())
	// Lock m1; leave m2 unlocked.
	gen.Items[1].Locked = true
	gen.Items[1].DurationMin = 25

	req := RecalcRequest{GenerateRequest: testInputs(), Items: gen.Items}
	req.Materials = []Material{req.Materials[1]} // keep only m2

	got, err := Recalculate(req)
	if err != nil {
		t.Fatal(err)
	}
	var lockedKept, unlockedDropped bool
	for _, it := range got.Items {
		if it.SourceKey == "material:m1" {
			lockedKept = it.Locked && it.DurationMin == 25 && it.SourceMissing
		}
	}
	for _, it := range got.Items {
		if it.SourceKey == "material:m2" {
			unlockedDropped = true // m2 still exists
		}
	}
	if !lockedKept {
		t.Error("locked item for removed material should be retained with SourceMissing")
	}
	if !unlockedDropped {
		t.Error("remaining material m2 should still be present")
	}

	// Now lock nothing and remove m1: its unlocked block must be dropped.
	gen2, _ := Generate(testInputs())
	req2 := RecalcRequest{GenerateRequest: testInputs(), Items: gen2.Items}
	req2.Materials = []Material{req2.Materials[1]}
	got2, err := Recalculate(req2)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range got2.Items {
		if it.SourceKey == "material:m1" {
			t.Error("unlocked item whose material was removed should be dropped")
		}
	}
}

func TestValidationRejectsEmptyAttendeesAndItems(t *testing.T) {
	if _, err := Generate(GenerateRequest{GoalID: "decision", Attendees: nil}); err == nil {
		t.Error("expected error for no attendees")
	}
	bad := &Agenda{GoalID: "decision", Attendees: []Attendee{{Name: "甲"}}, Items: nil}
	if err := ValidateForSave(bad); err == nil {
		t.Error("expected save validation error for empty items")
	}
}

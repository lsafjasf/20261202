package engine_test

import (
	"testing"

	"goalflow/internal/domain"
	"goalflow/internal/engine"
	"goalflow/internal/seed"
)

func seedContext() engine.Context {
	db := seed.Seed()
	return engine.Context{Goals: db.Goals, Users: db.Users, Progress: db.Progress}
}

func patchOf(g domain.Goal) domain.GoalPatch {
	cps := make([]domain.Checkpoint, len(g.Checkpoints))
	copy(cps, g.Checkpoints)
	return domain.GoalPatch{
		Title: g.Title, Statement: g.Statement, Metric: g.Metric, Baseline: g.Baseline,
		TargetValue: g.TargetValue, Weight: g.Weight, Quarter: g.Quarter, Checkpoints: cps,
	}
}

func findConflict(rep domain.ChangeReport, goalID, field string) *domain.Conflict {
	for i := range rep.Conflicts {
		c := &rep.Conflicts[i]
		if c.GoalID == goalID && c.Field == field {
			return c
		}
	}
	return nil
}

func TestCascadePropagationFourLayers(t *testing.T) {
	ctx := seedContext()
	gco, _ := ctx.GoalByID("g-co-q4")
	patch := patchOf(gco)
	patch.TargetValue = "≥ 99.99%"
	for i := range patch.Checkpoints {
		if patch.Checkpoints[i].ID == "cp-co-2" {
			patch.Checkpoints[i].Deadline = "2026-11-13"
		}
	}

	rep := engine.BuildReport("g-co-q4", patch, ctx)
	if rep.Mode != "upper-change" {
		t.Fatalf("mode = %q, want upper-change", rep.Mode)
	}
	if rep.Summary.Layers != 4 {
		t.Fatalf("layers = %d, want 4 (got summary %+v)", rep.Summary.Layers, rep.Summary)
	}
	if rep.Summary.AffectedGoals != 5 {
		t.Fatalf("affected goals = %d, want 5", rep.Summary.AffectedGoals)
	}

	emp := findConflict(rep, "g-emp-1", engine.CPDeadlineField("cp-e1-2"))
	if emp == nil {
		t.Fatal("missing propagated conflict on g-emp-1/cp-e1-2")
	}
	if emp.NewValue != "2026-11-13" || emp.OldValue != "2026-11-20" {
		t.Fatalf("unexpected values %q -> %q", emp.OldValue, emp.NewValue)
	}
	if emp.Severity != domain.SeverityBlocking || !emp.HasProgress || emp.DoneCount != 1 {
		t.Fatalf("progress conflict should be blocking with 1 complete record, got %+v", emp)
	}
	if len(emp.Path) != 4 {
		t.Fatalf("path length = %d, want 4: %+v", len(emp.Path), emp.Path)
	}
	if emp.Path[0].GoalID != "g-co-q4" || emp.Path[3].GoalID != "g-emp-1" {
		t.Fatalf("path chain wrong: %+v", emp.Path)
	}
	if findConflict(rep, "g-emp-2", engine.CPDeadlineField("cp-e2-2")) == nil {
		t.Fatal("missing propagated conflict on g-emp-2")
	}

	// The analyzer is pure: descendant committed content must be untouched.
	g1, _ := ctx.GoalByID("g-emp-1")
	if g1.TargetValue != "≤ 200ms" {
		t.Fatalf("descendant target mutated by analysis: %q", g1.TargetValue)
	}
	if cp := g1.Checkpoints[1]; cp.ID != "cp-e1-2" || cp.Deadline != "2026-11-20" {
		t.Fatalf("descendant checkpoint mutated: %+v", cp)
	}
}

func TestReviewEditMarksCompletedRemovalBlocking(t *testing.T) {
	ctx := seedContext()
	g1, _ := ctx.GoalByID("g-emp-1")
	patch := patchOf(g1)
	patch.TargetValue = "≤ 150ms"
	patch.Checkpoints = patch.Checkpoints[1:] // drop cp-e1-1 (completed)

	rep := engine.BuildReport("g-emp-1", patch, ctx)
	if rep.Mode != "review-edit" {
		t.Fatalf("mode = %q, want review-edit", rep.Mode)
	}
	removal := findConflict(rep, "g-emp-1", "checkpoint:cp-e1-1")
	// Removal diff uses field "checkpoint:<id>" without suffix.
	if removal == nil {
		for _, c := range rep.Conflicts {
			if c.CheckpointID == "cp-e1-1" && c.Kind == domain.ChangeRemoved {
				removal = &c
			}
		}
	}
	if removal == nil || removal.Severity != domain.SeverityBlocking || !removal.HasProgress {
		t.Fatalf("completed-checkpoint removal must be blocking, got %+v", removal)
	}

	// Aligning a propagated deadline writes the value but keeps the CP id.
	c := domain.Conflict{Field: engine.CPDeadlineField("cp-e1-2"), CheckpointID: "cp-e1-2", NewValue: "2026-11-18"}
	updated := engine.ApplyConflictValue(g1, c)
	var cp *domain.Checkpoint
	for i := range updated.Checkpoints {
		if updated.Checkpoints[i].ID == "cp-e1-2" {
			cp = &updated.Checkpoints[i]
		}
	}
	if cp == nil || cp.Deadline != "2026-11-18" {
		t.Fatalf("align did not write deadline: %+v", cp)
	}
	if len(updated.Checkpoints) != 3 {
		t.Fatalf("ApplyConflictValue must not remove checkpoints, got %d", len(updated.Checkpoints))
	}
}

func TestValidatePatch(t *testing.T) {
	if err := engine.ValidatePatch(domain.GoalPatch{Title: "", TargetValue: "x"}); err == nil {
		t.Fatal("empty title should fail validation")
	}
	badDate := domain.GoalPatch{Title: "t", TargetValue: "1", Checkpoints: []domain.Checkpoint{
		{ID: "c1", Title: "n", Deadline: "2026/11/20"},
	}}
	if err := engine.ValidatePatch(badDate); err == nil {
		t.Fatal("bad date format should fail validation")
	}
	good := domain.GoalPatch{Title: "t", TargetValue: "1", Checkpoints: []domain.Checkpoint{
		{ID: "c1", Title: "n", Deadline: "2026-11-20"},
	}}
	if err := engine.ValidatePatch(good); err != nil {
		t.Fatalf("valid patch rejected: %v", err)
	}
}

package extract

import (
	"testing"

	"tasktpl/internal/model"
	"tasktpl/internal/store"
)

func TestFromTaskMarksTaskSpecificSteps(t *testing.T) {
	task := store.SeedTasks()[0]
	draft := FromTask(task)

	if len(draft.NonReusableSteps) != 1 {
		t.Fatalf("expected 1 non-reusable step, got %d", len(draft.NonReusableSteps))
	}
	if draft.NonReusableSteps[0].StepID != "s3" {
		t.Fatalf("unexpected non-reusable step: %+v", draft.NonReusableSteps[0])
	}
	for _, step := range draft.Steps {
		if step.Name == "导入客户A专属活动数据" {
			t.Fatal("task-specific step must not appear as reusable")
		}
	}
	if len(draft.Source.FieldMapping) != len(task.Fields) {
		t.Fatal("field mapping must cover every task field")
	}
	if !draft.Fields[2].Sensitive {
		t.Fatal("sensitive flag must be propagated to template field")
	}
}

func TestMergeKeepsSourcesAndSplitRestoresCheckpoints(t *testing.T) {
	tasks := store.SeedTasks()
	a := FromTask(tasks[0])
	b := FromTask(tasks[1])

	tplA := model.Template{ID: "a", Name: a.Name, Scope: a.Scope, Status: "saved",
		Sources: []model.TemplateSource{a.Source}, Steps: a.Steps, Fields: a.Fields,
		NonReusableSteps: a.NonReusableSteps}
	tplB := model.Template{ID: "b", Name: b.Name, Scope: b.Scope, Status: "saved",
		Sources: []model.TemplateSource{b.Source}, Steps: b.Steps, Fields: b.Fields,
		NonReusableSteps: b.NonReusableSteps}

	merged := Merge(tplA, tplB, "m1")
	if len(merged.Sources) != 2 {
		t.Fatalf("merged template must keep both sources, got %d", len(merged.Sources))
	}
	if len(merged.MergedFrom) != 2 || merged.MergedFrom[0] != "a" {
		t.Fatalf("mergedFrom not retained: %v", merged.MergedFrom)
	}
	var changed *model.TemplateStep
	for i := range merged.Steps {
		if merged.Steps[i].DiffKind == "changed" {
			changed = &merged.Steps[i]
		}
	}
	if changed == nil {
		t.Fatal("expected a changed diff step for 发布后验收")
	}
	if len(changed.Checkpoints) != 3 {
		t.Fatalf("changed step should union checkpoints (3), got %d", len(changed.Checkpoints))
	}

	restoredA, restoredB := Split(merged, tplA, tplB)
	cpA := checkpointNames(restoredA, "发布后验收")
	cpB := checkpointNames(restoredB, "发布后验收")
	if len(cpA) != 2 || len(cpB) != 2 {
		t.Fatalf("split must restore each template's own checkpoints: %v / %v", cpA, cpB)
	}
	if restoredA.Status != "saved" || restoredB.Status != "saved" {
		t.Fatal("restored templates must return to saved status")
	}
}

func TestSimilarityDetectsRelatedTemplates(t *testing.T) {
	tasks := store.SeedTasks()
	a := FromTask(tasks[0])
	b := FromTask(tasks[1])
	c := FromTask(tasks[2])
	tplA := model.Template{Steps: a.Steps, Fields: a.Fields}
	tplB := model.Template{Steps: b.Steps, Fields: b.Fields}
	tplC := model.Template{Steps: c.Steps, Fields: c.Fields}

	if Similarity(tplA, tplB) <= Similarity(tplA, tplC) {
		t.Fatal("release templates should be more similar than patch template")
	}
	diffs := CompareSteps(tplA, tplB)
	if len(diffs) != 3 {
		t.Fatalf("expected 3 compared steps, got %d", len(diffs))
	}
}

func checkpointNames(tpl model.Template, stepName string) []string {
	for _, step := range tpl.Steps {
		if step.Name == stepName {
			names := make([]string, 0, len(step.Checkpoints))
			for _, cp := range step.Checkpoints {
				names = append(names, cp.Name)
			}
			return names
		}
	}
	return nil
}

package extract

import (
	"sort"
	"time"

	"tasktpl/internal/model"
)

func now() string { return time.Now().Format(time.RFC3339) }

func mergeStringLists(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range append(append([]string{}, a...), b...) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// Merge 合并两个模板，保留来源任务、字段映射与差异步骤。
func Merge(a, b model.Template, newID string) model.Template {
	diffs := CompareSteps(a, b)
	merged := model.Template{
		ID:               newID,
		Name:             "合并：" + a.Name + " + " + b.Name,
		Description:      "由「" + a.Name + "」与「" + b.Name + "」合并生成",
		Scope:            mergeScopes(a.Scope, b.Scope),
		Status:           "saved",
		Sources:          append(append([]model.TemplateSource{}, a.Sources...), b.Sources...),
		Fields:           mergeFields(a.Fields, b.Fields),
		NonReusableSteps: append(append([]model.NonReusableStep{}, a.NonReusableSteps...), b.NonReusableSteps...),
		MergedFrom:       []string{a.ID, b.ID},
		CreatedAt:        now(),
		UpdatedAt:        now(),
	}

	steps := []model.TemplateStep{}
	diffNames := []string{}
	for _, d := range diffs {
		diffNames = append(diffNames, d.Name+"("+d.Kind+")")
		switch d.Kind {
		case "common":
			steps = append(steps, withMeta(*d.StepA, "common", a.ID, mergeTasks(*d.StepA, *d.StepB)))
		case "changed":
			steps = append(steps, withMeta(mergeChangedStep(*d.StepA, *d.StepB), "changed", a.ID,
				mergeTasks(*d.StepA, *d.StepB)))
		case "only_a":
			steps = append(steps, withMeta(*d.StepA, "only_a", a.ID, d.StepA.SourceTaskIDs))
		case "only_b":
			steps = append(steps, withMeta(*d.StepB, "only_b", b.ID, d.StepB.SourceTaskIDs))
		}
	}
	merged.Steps = steps
	merged.MergeRecords = append(append([]model.MergeRecord{}, a.MergeRecords...), b.MergeRecords...)
	merged.MergeRecords = append(merged.MergeRecords, model.MergeRecord{
		TemplateID: newID, TemplateName: merged.Name,
		DiffSteps: diffNames, MergedAt: now(),
	})
	return merged
}

func withMeta(step model.TemplateStep, kind, originID string, tasks []string) model.TemplateStep {
	step.DiffKind = kind
	step.OriginTemplateID = originID
	step.SourceTaskIDs = tasks
	step.Reusable = true
	return step
}

func mergeTasks(a, b model.TemplateStep) []string {
	return mergeStringLists(a.SourceTaskIDs, b.SourceTaskIDs)
}

// mergeChangedStep 保留两侧检查点的并集，详情采用 A 并标注差异。
func mergeChangedStep(a, b model.TemplateStep) model.TemplateStep {
	out := a
	seen := map[string]bool{}
	for _, cp := range a.Checkpoints {
		seen[cp.Name] = true
	}
	for _, cp := range b.Checkpoints {
		if !seen[cp.Name] {
			out.Checkpoints = append(out.Checkpoints, cp)
			seen[cp.Name] = true
		}
	}
	out.Detail = a.Detail + "；合并补充：" + b.Detail
	return out
}

func mergeFields(a, b []model.TemplateField) []model.TemplateField {
	seen := map[string]bool{}
	out := []model.TemplateField{}
	for _, f := range append(append([]model.TemplateField{}, a...), b...) {
		if seen[f.Key] {
			continue
		}
		seen[f.Key] = true
		out = append(out, f)
	}
	return out
}

func mergeScopes(a, b string) string {
	if a == b {
		return a
	}
	return a + "、" + b
}

// Split 将合并模板拆回两个原始模板，恢复各自检查点。
func Split(merged model.Template, originalA, originalB model.Template) (model.Template, model.Template) {
	restore := func(orig model.Template) model.Template {
		orig.Status = "saved"
		orig.MergedFrom = nil
		orig.UpdatedAt = now()
		for i := range orig.Steps {
			orig.Steps[i].DiffKind = "common"
			orig.Steps[i].OriginTemplateID = ""
		}
		return orig
	}
	return restore(originalA), restore(originalB)
}

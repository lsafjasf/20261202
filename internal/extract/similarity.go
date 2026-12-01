package extract

import (
	"sort"
	"strings"

	"tasktpl/internal/model"
)

func norm(s string) string {
	return strings.TrimSpace(strings.ToLower(s))
}

// Similarity 基于步骤名称重合度与字段重合度给出 0~1 的相似度分数。
func Similarity(a, b model.Template) float64 {
	stepScore := jaccard(stepNameSet(a), stepNameSet(b))
	fieldScore := jaccard(fieldKeySet(a), fieldKeySet(b))
	if len(a.Steps) == 0 || len(b.Steps) == 0 {
		return fieldScore
	}
	return stepScore*0.7 + fieldScore*0.3
}

func stepNameSet(t model.Template) map[string]bool {
	set := map[string]bool{}
	for _, st := range t.Steps {
		set[norm(st.Name)] = true
	}
	return set
}

func fieldKeySet(t model.Template) map[string]bool {
	set := map[string]bool{}
	for _, f := range t.Fields {
		set[norm(f.Key)] = true
	}
	return set
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	inter, union := 0, map[string]bool{}
	for k := range a {
		union[k] = true
		if b[k] {
			inter++
		}
	}
	for k := range b {
		union[k] = true
	}
	return float64(inter) / float64(len(union))
}

// CompareSteps 比较两个模板的步骤，输出按名称排序的差异清单。
func CompareSteps(a, b model.Template) []model.StepDiff {
	mapA, mapB := map[string]model.TemplateStep{}, map[string]model.TemplateStep{}
	for _, st := range a.Steps {
		mapA[norm(st.Name)] = st
	}
	for _, st := range b.Steps {
		mapB[norm(st.Name)] = st
	}

	names := map[string]bool{}
	for n := range mapA {
		names[n] = true
	}
	for n := range mapB {
		names[n] = true
	}
	ordered := make([]string, 0, len(names))
	for n := range names {
		ordered = append(ordered, n)
	}
	sort.Strings(ordered)

	diffs := make([]model.StepDiff, 0, len(ordered))
	for _, n := range ordered {
		sa, inA := mapA[n]
		sb, inB := mapB[n]
		switch {
		case inA && !inB:
			diffs = append(diffs, model.StepDiff{Name: n, Kind: "only_a", StepA: &sa})
		case !inA && inB:
			diffs = append(diffs, model.StepDiff{Name: n, Kind: "only_b", StepB: &sb})
		case checkpointKey(sa) == checkpointKey(sb):
			diffs = append(diffs, model.StepDiff{Name: n, Kind: "common", StepA: &sa, StepB: &sb})
		default:
			diffs = append(diffs, model.StepDiff{
				Name: n, Kind: "changed", StepA: &sa, StepB: &sb,
				CheckpointDelta: checkpointDelta(sa, sb),
			})
		}
	}
	return diffs
}

func checkpointKey(s model.TemplateStep) string {
	names := make([]string, 0, len(s.Checkpoints))
	for _, cp := range s.Checkpoints {
		names = append(names, norm(cp.Name))
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}

func checkpointDelta(a, b model.TemplateStep) []model.Checkpoint {
	inB := map[string]bool{}
	for _, cp := range b.Checkpoints {
		inB[norm(cp.Name)] = true
	}
	delta := []model.Checkpoint{}
	for _, cp := range a.Checkpoints {
		if !inB[norm(cp.Name)] {
			delta = append(delta, cp)
		}
	}
	return delta
}

package main

import (
	"sort"
	"time"
)

var relationLabels = map[string]string{
	"retry":        "重试",
	"fallback":     "降级",
	"compensation": "补偿",
}

func buildTaskView(raw task) *taskView {
	started, _ := time.Parse(time.RFC3339, raw.StartedAt)
	ended, _ := time.Parse(time.RFC3339, raw.EndedAt)
	duration := int64(0)
	if !started.IsZero() && !ended.IsZero() {
		duration = ended.Sub(started).Milliseconds()
	}

	view := &taskView{
		ID:         raw.ID,
		Title:      raw.Title,
		Goal:       raw.Goal,
		Status:     raw.Status,
		Agent:      raw.Agent,
		Model:      raw.Model,
		Trigger:    raw.Trigger,
		StartedAt:  raw.StartedAt,
		EndedAt:    raw.EndedAt,
		DurationMS: duration,
		CallCount:  len(raw.Calls),
	}

	callIDs := make(map[string]int, len(raw.Calls))
	for i, item := range raw.Calls {
		callIDs[item.ID] = i
	}

	views := make(map[string]*callView, len(raw.Calls))
	sideEffects := make(map[string]bool)
	for _, item := range raw.Calls {
		masked, maskedFields := maskParams(item.Params)
		copied := item
		copied.Params = masked
		copied.MaskedFields = maskedFields
		copied.ParamSummary = summarizeParams(masked)
		if item.Relation != nil {
			copied.RelationLabel = relationLabels[item.Relation.Type]
			copied.RelationOrigin = item.Relation.OriginCallID
			if originIndex, ok := callIDs[item.Relation.OriginCallID]; ok {
				copied.OriginNodeIndex = originIndex + 1
			}
		}
		if item.Status == "failed" {
			view.FailureCount++
		}
		if item.Relation != nil {
			switch item.Relation.Type {
			case "retry":
				view.RetryCount++
			case "fallback":
				view.FallbackCount++
			case "compensation":
				view.Compensation++
			}
		}
		view.MaskedCount += len(maskedFields)
		for _, sideEffect := range item.SideEffects {
			sideEffects[sideEffect] = true
		}
		view.ImpactSummary.add(item.Impacts)
		view.AllCalls = append(view.AllCalls, copied)
		views[item.ID] = &callView{call: copied}
	}

	for i := range raw.Calls {
		current := views[raw.Calls[i].ID]
		parentID := raw.Calls[i].ParentID
		if parentID == "" {
			view.Calls = append(view.Calls, current)
			continue
		}
		if parent, ok := views[parentID]; ok {
			parent.Children = append(parent.Children, current)
			parent.ChildCount++
			continue
		}
		view.Calls = append(view.Calls, current)
	}

	view.SideEffectKeys = make([]string, 0, len(sideEffects))
	for key := range sideEffects {
		view.SideEffectKeys = append(view.SideEffectKeys, key)
	}
	sort.Strings(view.SideEffectKeys)
	return view
}

func (summary *impactSummary) add(impacts []impact) {
	for _, item := range impacts {
		switch item.Kind {
		case "file":
			summary.Files++
		case "record":
			summary.Records++
		case "external":
			summary.External++
		}
		if item.State == "failed" || item.State == "partial" {
			summary.Failed++
		}
	}
}

func buildOverview(data traceFile) overview {
	result := overview{
		Tasks:       make([]*taskView, 0, len(data.Tasks)),
		GeneratedAt: time.Now().Format(time.RFC3339),
		DataVersion: data.Version,
	}

	var latencyTotal int64
	var latencyCalls int
	for _, raw := range data.Tasks {
		view := buildTaskView(raw)
		result.Tasks = append(result.Tasks, view)
		result.Stats.TaskCount++
		result.Stats.CallCount += view.CallCount
		result.Stats.FailureCount += view.FailureCount
		result.Stats.AffectedTotal += view.ImpactSummary.Files + view.ImpactSummary.Records + view.ImpactSummary.External
		if raw.Status == "degraded" {
			result.Stats.DegradedCount++
		}
		for _, item := range raw.Calls {
			latencyTotal += item.DurationMS
			latencyCalls++
		}
	}
	if latencyCalls > 0 {
		result.Stats.AverageLatency = latencyTotal / int64(latencyCalls)
	}
	return result
}

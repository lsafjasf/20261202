// Package check 实现预测假设的检查引擎：缺失/冲突/偏离历史检查、
// 依赖图上游变化的失效传播，以及尊重人工锁定的重算。
package check

import "hypocheck/internal/model"

// Engine 持有 mock 模型目录并执行检查。
type Engine struct {
	metrics map[string]model.Metric
}

func New() *Engine {
	return &Engine{metrics: model.MetricMap()}
}

// index 以 key 索引假设切片。
func index(hyps []model.Hypothesis) map[string]*model.Hypothesis {
	m := make(map[string]*model.Hypothesis, len(hyps))
	for i := range hyps {
		m[hyps[i].Key] = &hyps[i]
	}
	return m
}

// topoOrder 按上游在前的顺序返回假设 key；遇到环时保留剩余节点以保证可继续检查。
func topoOrder(hyps []model.Hypothesis) []string {
	indeg := map[string]int{}
	adj := map[string][]string{}
	keys := make([]string, 0, len(hyps))
	present := map[string]bool{}
	for _, h := range hyps {
		present[h.Key] = true
		keys = append(keys, h.Key)
	}
	for _, h := range hyps {
		for _, up := range h.Upstream {
			if present[up] {
				adj[up] = append(adj[up], h.Key)
				indeg[h.Key]++
			}
		}
	}
	queue := []string{}
	for _, k := range keys {
		if indeg[k] == 0 {
			queue = append(queue, k)
		}
	}
	order := make([]string, 0, len(keys))
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		order = append(order, k)
		for _, next := range adj[k] {
			indeg[next]--
			if indeg[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if len(order) < len(keys) {
		seen := map[string]bool{}
		for _, k := range order {
			seen[k] = true
		}
		for _, k := range keys {
			if !seen[k] {
				order = append(order, k)
			}
		}
	}
	return order
}

// recompute 沿依赖图重算。人工锁定的假设不会被覆盖；
// 上游变化导致的失效沿图向下传播，锁定期间挂起（PendingRecompute），
// 解锁后的下一次检查自动补算。
func (e *Engine) recompute(hyps []model.Hypothesis) (recomputed, skippedLock []string) {
	m := index(hyps)
	changed := map[string]bool{}
	for _, h := range hyps {
		if h.CheckedValue != nil && h.Value != nil && *h.CheckedValue != *h.Value {
			changed[h.Key] = true
		}
	}

	for _, k := range topoOrder(hyps) {
		h := m[k]
		staleFrom := []string{}
		for _, up := range h.Upstream {
			if changed[up] {
				staleFrom = append(staleFrom, up)
			}
		}

		// 上游本轮变化，或此前锁定期间已挂起重算。
		if len(staleFrom) > 0 || h.PendingRecompute {
			h.Stale = true
			if len(staleFrom) > 0 {
				h.StaleFrom = staleFrom
			}
			h.PendingRecompute = true

			metric, known := e.metrics[k]
			values := map[string]float64{}
			hasFormula := known && metric.Compute != nil
			if known {
				for _, up := range metric.Upstream {
					if uh, ok := m[up]; ok && uh.Value != nil {
						values[up] = *uh.Value
					}
				}
			}

			var newValue float64
			canCompute := false
			if hasFormula {
				newValue, canCompute = metric.Compute(values)
			}

			switch {
			case h.Locked:
				// 人工锁定：重算不得覆盖，挂起保留，对下游仍视为变化输入。
				skippedLock = append(skippedLock, k)
				changed[k] = true
			case canCompute:
				h.Value = &newValue
				h.PendingRecompute = false
				recomputed = append(recomputed, k)
				changed[k] = true
			default:
				// 无公式可自动重算：用户手工改过取值则视为已修正，否则保持挂起；
				// 失效在两种情况下都继续向下游传播。
				if h.CheckedValue != nil && h.Value != nil && *h.CheckedValue != *h.Value {
					h.PendingRecompute = false
				}
				changed[k] = true
			}
			continue
		}

		h.Stale = false
		h.StaleFrom = []string{}
	}
	return recomputed, skippedLock
}

// markChecked 在检查结束后推进基线。挂起重算（锁定或缺公式）的假设保留旧基线，
// 以便解锁后补算、或持续提示人工复核；用户手工修改后基线随其新值推进。
func markChecked(hyps []model.Hypothesis) {
	for i := range hyps {
		h := &hyps[i]
		if h.PendingRecompute && h.Value != nil &&
			(h.CheckedValue == nil || *h.CheckedValue == *h.Value) {
			continue
		}
		h.CheckedValue = h.Value
	}
}

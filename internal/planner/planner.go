// Package planner 根据候选任务、团队容量与人工确认范围计算迭代建议。
// 模型由本地 mock 数据提供，本包只负责纯计算，不做持久化。
package planner

import (
	"fmt"
	"sort"

	"iterationplanner/internal/model"
)

const (
	RiskOverload   = "overload"
	RiskMissingDep = "dependency_missing"
)

// Engine 持有一次计算所需的不可变输入。
type Engine struct {
	tasks    []model.Task
	taskMap  map[string]model.Task
	capacity int
	manual   map[string]bool
}

// Build 基于当前数据与计划重算建议视图。
// 容量或任务依赖变化后调用方应重新调用 Build；
// 人工确认的任务（manual）始终保留在范围内。
func Build(tasks []model.Task, members []model.Member, plan model.Plan) model.PlanView {
	capacity := 0
	for _, m := range members {
		capacity += m.Capacity
	}

	e := &Engine{
		tasks:    tasks,
		taskMap:  make(map[string]model.Task, len(tasks)),
		capacity: capacity,
		manual:   map[string]bool{},
	}
	for _, t := range tasks {
		e.taskMap[t.ID] = t
	}
	for _, id := range plan.ManualTaskIDs {
		if _, ok := e.taskMap[id]; ok {
			e.manual[id] = true
		}
	}

	inScope, reasons := e.computeScope()

	used := 0
	scopeIDs := make([]string, 0, len(inScope))
	suggestedIDs := make([]string, 0)
	for _, t := range tasks {
		if !inScope[t.ID] {
			continue
		}
		scopeIDs = append(scopeIDs, t.ID)
		used += t.Estimate
		if !e.manual[t.ID] {
			suggestedIDs = append(suggestedIDs, t.ID)
		}
	}

	overloaded := used > capacity
	items := make([]model.PlanItem, 0, len(tasks))
	for _, t := range tasks {
		item := model.PlanItem{
			Task:      t,
			InScope:   inScope[t.ID],
			Manual:    e.manual[t.ID],
			Suggested: inScope[t.ID] && !e.manual[t.ID],
			Reason:    reasons[t.ID],
			Risks:     e.risksFor(t, inScope, used, overloaded),
		}
		items = append(items, item)
	}

	overloadBy := 0
	if overloaded {
		overloadBy = used - capacity
	}
	return model.PlanView{
		IterationID:   plan.IterationID,
		IterationName: plan.IterationName,
		Members:       append([]model.Member(nil), members...),
		TotalCapacity: capacity,
		UsedEstimate:  used,
		Remaining:     capacity - used,
		Overloaded:    overloaded,
		OverloadBy:    overloadBy,
		SuggestedIDs:  suggestedIDs,
		ScopeIDs:      scopeIDs,
		Items:         items,
		SavedTaskIDs:  append([]string(nil), plan.SavedTaskIDs...),
		UpdatedAt:     plan.UpdatedAt,
	}
}

// computeScope 返回范围内任务集合与每个任务的纳入理由。
func (e *Engine) computeScope() (map[string]bool, map[string]string) {
	inScope := map[string]bool{}
	reasons := map[string]string{}

	// 1. 人工确认项始终保留，即使超出容量。
	manualIDs := make([]string, 0, len(e.manual))
	for id := range e.manual {
		manualIDs = append(manualIDs, id)
	}
	sort.Strings(manualIDs)
	for _, id := range manualIDs {
		inScope[id] = true
		reasons[id] = "人工确认保留，重算时不会被自动剔除"
	}

	// 2. 剩余容量内按优先级贪心纳入候选，并补齐其依赖。
	// 人工项不自动补齐依赖：依赖无法满足时通过风险显式提示，
	// 而不是静默增加工作量，由用户自行决定是否移出。
	used := e.estimateOf(inScope)
	candidates := append([]model.Task(nil), e.tasks...)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority < candidates[j].Priority
		}
		return candidates[i].ID < candidates[j].ID
	})
	for _, t := range candidates {
		if inScope[t.ID] {
			continue
		}
		closure := e.closure(t.ID, inScope)
		closureEstimate := t.Estimate
		for id := range closure {
			closureEstimate += e.taskMap[id].Estimate
		}
		if used+closureEstimate > e.capacity {
			continue
		}
		inScope[t.ID] = true
		reasons[t.ID] = fmt.Sprintf("优先级 %d，预估 %d 人天，剩余容量可容纳，建议纳入",
			t.Priority, t.Estimate)
		e.pullDependencies(inScope, reasons, []string{t.ID})
		used = e.estimateOf(inScope)
	}

	// 3. 未纳入任务给出原因。
	for _, t := range e.tasks {
		if inScope[t.ID] {
			continue
		}
		if missing := e.missingDirectDeps(t, inScope); len(missing) > 0 {
			reasons[t.ID] = fmt.Sprintf("前置依赖 %s 未纳入，暂不建议排入", joinIDs(missing))
		} else {
			reasons[t.ID] = fmt.Sprintf("剩余容量不足（需 %d 人天），当前迭代未纳入", t.Estimate)
		}
	}
	return inScope, reasons
}

// pullDependencies 从 seeds 出发做 BFS，把传递依赖拉入范围。
func (e *Engine) pullDependencies(inScope map[string]bool, reasons map[string]string, seeds []string) {
	queue := append([]string(nil), seeds...)
	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]
		parent, ok := e.taskMap[parentID]
		if !ok {
			continue
		}
		for _, depID := range parent.DependsOn {
			if _, ok := e.taskMap[depID]; !ok || inScope[depID] {
				continue
			}
			inScope[depID] = true
			if e.manual[parentID] {
				reasons[depID] = fmt.Sprintf("人工保留任务 %s 的前置依赖，随之一并纳入", parentID)
			} else {
				reasons[depID] = fmt.Sprintf("建议任务 %s（%s）的前置依赖，需先行交付", parentID, parent.Title)
			}
			queue = append(queue, depID)
		}
	}
}

func (e *Engine) risksFor(t model.Task, inScope map[string]bool, used int, overloaded bool) []model.Risk {
	var risks []model.Risk

	if missing := e.missingDirectDeps(t, inScope); len(missing) > 0 {
		risks = append(risks, model.Risk{
			Type:    RiskMissingDep,
			Message: fmt.Sprintf("依赖缺失：前置任务 %s 不在迭代范围内，来源为任务依赖关系变化", joinIDs(missing)),
		})
	}

	if overloaded && e.manual[t.ID] {
		risks = append(risks, model.Risk{
			Type: RiskOverload,
			Message: fmt.Sprintf(
				"超载来源：人工确认保留项；当前范围合计 %d 人天，团队容量 %d 人天，超出 %d 人天",
				used, e.capacity, used-e.capacity),
		})
	}
	return risks
}

func (e *Engine) missingDirectDeps(t model.Task, inScope map[string]bool) []string {
	var missing []string
	for _, depID := range t.DependsOn {
		if _, ok := e.taskMap[depID]; !ok {
			continue
		}
		if !inScope[depID] {
			missing = append(missing, depID)
		}
	}
	return missing
}

func (e *Engine) estimateOf(inScope map[string]bool) int {
	total := 0
	for id := range inScope {
		total += e.taskMap[id].Estimate
	}
	return total
}

// closure 返回 seed 尚未在范围内的传递依赖集合。
func (e *Engine) closure(seed string, inScope map[string]bool) map[string]bool {
	out := map[string]bool{}
	queue := []string{seed}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		t, ok := e.taskMap[id]
		if !ok {
			continue
		}
		for _, depID := range t.DependsOn {
			if inScope[depID] || out[depID] || depID == seed {
				continue
			}
			if _, ok := e.taskMap[depID]; !ok {
				continue
			}
			out[depID] = true
			queue = append(queue, depID)
		}
	}
	return out
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += "、"
		}
		out += id
	}
	return out
}

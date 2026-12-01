package main

import (
	"sort"
	"strings"
	"time"
)

type Engine struct {
	now func() time.Time
}

func NewEngine(now func() time.Time) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{now: now}
}

func (e *Engine) Now() time.Time {
	return e.now().Round(time.Second)
}

// Recalculate refreshes only the seed nodes and the entities that structurally
// depend on them. Scanning dates is separate from recalculation.
func Recalculate(st *State, seeds []string, now time.Time) []string {
	if len(seeds) == 0 {
		return nil
	}

	decisions := make(map[string]*Decision, len(st.Decisions))
	actionsByDecision := make(map[string][]string)
	actions := make(map[string]*Action, len(st.Actions))
	tasksByAction := make(map[string][]string)
	tasks := make(map[string]*FollowUp, len(st.FollowUps))

	for _, d := range st.Decisions {
		decisions[d.ID] = d
	}
	for _, a := range st.Actions {
		actions[a.ID] = a
		actionsByDecision[a.DecisionID] = append(actionsByDecision[a.DecisionID], a.ID)
	}
	for _, t := range st.FollowUps {
		tasks[t.ID] = t
		tasksByAction[t.ActionID] = append(tasksByAction[t.ActionID], t.ID)
	}

	affected := make(map[string]bool)
	type queuedNode struct {
		id     string
		expand bool
	}
	queue := make([]queuedNode, 0, len(seeds))
	for _, id := range seeds {
		queue = append(queue, queuedNode{id: id, expand: true})
	}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		id := node.id
		if affected[id] {
			continue
		}
		affected[id] = true
		if !node.expand {
			continue
		}

		switch {
		case strings.HasPrefix(id, "DEC-"):
			for _, actionID := range actionsByDecision[id] {
				queue = append(queue, queuedNode{id: actionID})
				for _, taskID := range tasksByAction[actionID] {
					queue = append(queue, queuedNode{id: taskID})
				}
			}
		case strings.HasPrefix(id, "ACT-"):
			a := actions[id]
			if a != nil {
				queue = append(queue, queuedNode{id: a.DecisionID})
			}
			for _, taskID := range tasksByAction[id] {
				queue = append(queue, queuedNode{id: taskID})
			}
		case strings.HasPrefix(id, "TASK-"):
			t := tasks[id]
			if t != nil {
				queue = append(queue,
					queuedNode{id: t.ActionID},
					queuedNode{id: t.DecisionID})
			}
		}
	}

	ids := make([]string, 0, len(affected))
	for id := range affected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		switch {
		case strings.HasPrefix(id, "DEC-"):
			if d := decisions[id]; d != nil {
				st.Derived[id] = deriveDecision(st, d, now)
			}
		case strings.HasPrefix(id, "ACT-"):
			if a := actions[id]; a != nil {
				st.Derived[id] = deriveAction(a, now)
			}
		case strings.HasPrefix(id, "TASK-"):
			if t := tasks[id]; t != nil {
				st.Derived[id] = deriveFollowUp(t, now)
			}
		}
	}
	return ids
}

func deriveDecision(st *State, d *Decision, now time.Time) *Derived {
	out := &Derived{
		NodeID:       d.ID,
		Kind:         "decision",
		Health:       healthOnTrack,
		CalculatedAt: now,
	}
	if d.Status == decisionSuperseded {
		out.Health = healthSuperseded
		return out
	}
	if d.Status == decisionReopened {
		out.Health = healthReopened
		out.Attention = true
	}

	for _, action := range st.Actions {
		if action.DecisionID != d.ID {
			continue
		}
		out.Total++
		switch action.Status {
		case actionDone:
			out.Progress++
		case actionSuperseded:
			// Superseded actions do not advance the live decision.
		default:
			health := deriveAction(action, now).Health
			attention := health == healthOverdue || health == healthBlocked || health == healthDueSoon
			if attention {
				out.Attention = true
				if out.Health == healthOnTrack || out.Health == healthDone {
					out.Health = health
				}
				if health == healthOverdue {
					out.Health = healthOverdue
				} else if health == healthBlocked && out.Health != healthOverdue {
					out.Health = healthBlocked
				}
			}
		}
	}
	if out.Total > 0 && out.Progress == out.Total && d.Status != decisionReopened {
		out.Health = healthDone
		out.Attention = false
	}
	return out
}

func deriveAction(a *Action, now time.Time) *Derived {
	out := &Derived{
		NodeID:       a.ID,
		Kind:         "action",
		Health:       healthOnTrack,
		CalculatedAt: now,
	}
	if a.Status == actionSuperseded {
		out.Health = healthSuperseded
		return out
	}
	if a.Status == actionDone {
		out.Health = healthDone
		return out
	}
	if a.Status == actionBlocked {
		out.Health = healthBlocked
		out.Attention = true
		return out
	}

	due, err := time.ParseInLocation("2006-01-02", a.DueDate, now.Location())
	if err != nil {
		out.Attention = true
		out.Health = healthBlocked
		return out
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	due = time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, now.Location())
	out.DaysToDue = int(due.Sub(today).Hours() / 24)
	out.Overdue = out.DaysToDue < 0
	switch {
	case out.Overdue:
		out.Health = healthOverdue
		out.Attention = true
	case out.DaysToDue <= 3:
		out.Health = healthDueSoon
		out.Attention = true
	}
	return out
}

func deriveFollowUp(t *FollowUp, now time.Time) *Derived {
	out := &Derived{
		NodeID:       t.ID,
		Kind:         "followup",
		Health:       healthOnTrack,
		CalculatedAt: now,
	}
	switch t.Status {
	case taskSuperseded:
		out.Health = healthSuperseded
		return out
	case taskDone:
		out.Health = healthDone
		return out
	case taskCancelled:
		out.Health = healthBlocked
		return out
	}
	due, err := time.ParseInLocation("2006-01-02", t.DueDate, now.Location())
	if err != nil {
		out.Attention = true
		out.Health = healthBlocked
		return out
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	due = time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, now.Location())
	out.DaysToDue = int(due.Sub(today).Hours() / 24)
	out.Overdue = out.DaysToDue < 0
	if out.Overdue {
		out.Health = healthOverdue
		out.Attention = true
	} else if out.DaysToDue <= 3 {
		out.Health = healthDueSoon
		out.Attention = true
	}
	return out
}

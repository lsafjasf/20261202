package main

import (
	"fmt"
	"strings"
	"time"
)

func findAction(st *State, id string) (*Action, error) {
	for _, action := range st.Actions {
		if action.ID == id {
			return action, nil
		}
	}
	return nil, fmt.Errorf("%w: action %s", ErrNotFound, id)
}

func findDecision(st *State, id string) (*Decision, error) {
	for _, decision := range st.Decisions {
		if decision.ID == id {
			return decision, nil
		}
	}
	return nil, fmt.Errorf("%w: decision %s", ErrNotFound, id)
}

func AddEvidence(st *State, now time.Time, actionID, summary, link, actor string, complete bool) ([]string, error) {
	action, err := findAction(st, actionID)
	if err != nil {
		return nil, err
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return nil, fmt.Errorf("%w: 完成证据不能为空", ErrConflict)
	}
	if actor == "" {
		actor = "当前用户"
	}
	evidence := Evidence{
		ID:      nextID(st, "EVD"),
		Summary: summary,
		Link:    strings.TrimSpace(link),
		AddedBy: actor,
		At:      now,
	}
	action.Evidence = append(action.Evidence, evidence)
	action.UpdatedAt = now
	if complete && action.Status != actionSuperseded {
		actionStatusChange(st, action, actionDone, actor, "补充完成证据："+summary, now)
	}
	appendEvent(st, now, "evidence_added", "action", action.ID, actor,
		action.ID+" 补充完成证据", summary)
	return []string{action.ID}, nil
}

func ChangeOwner(st *State, now time.Time, actionID, owner, actor, note string) ([]string, error) {
	action, err := findAction(st, actionID)
	if err != nil {
		return nil, err
	}
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, fmt.Errorf("%w: 新负责人不能为空", ErrConflict)
	}
	if owner == action.Owner {
		return nil, fmt.Errorf("%w: 负责人没有变化", ErrConflict)
	}
	if actor == "" {
		actor = "当前用户"
	}
	action.OwnerHistory = append(action.OwnerHistory, OwnerChange{
		From: action.Owner, To: owner, At: now, Actor: actor, Note: strings.TrimSpace(note),
	})
	action.Owner = owner
	action.UpdatedAt = now
	appendEvent(st, now, "owner_change", "action", action.ID, actor,
		fmt.Sprintf("%s 负责人变更为 %s", action.ID, owner), note)
	return []string{action.ID}, nil
}

func ReopenDiscussion(st *State, now time.Time, actionID, reason, owner, dueDate string) ([]string, error) {
	action, err := findAction(st, actionID)
	if err != nil {
		return nil, err
	}
	decision, err := findDecision(st, action.DecisionID)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, fmt.Errorf("%w: 请说明重新讨论的原因", ErrConflict)
	}
	if owner == "" {
		owner = action.Owner
	}
	if dueDate == "" {
		dueDate = now.AddDate(0, 0, 3).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", dueDate); err != nil {
		return nil, fmt.Errorf("%w: 日期应为 YYYY-MM-DD", ErrConflict)
	}

	task := &FollowUp{
		ID: nextID(st, "TASK"), DecisionID: decision.ID, ActionID: action.ID,
		Title: "重新讨论：" + action.Title, Type: "rediscuss", Owner: owner,
		DueDate: dueDate, Status: taskOpen, CreatedAt: now, UpdatedAt: now,
	}
	st.FollowUps = append(st.FollowUps, task)
	decisionStatusChange(st, decision, decisionReopened, owner, reason, now)
	if action.Status == actionDone {
		actionStatusChange(st, action, actionInProgress, owner, "决定重新讨论："+reason, now)
	}
	appendEvent(st, now, "rediscuss", "decision", decision.ID, owner,
		decision.ID+" 发起重新讨论", reason)
	appendEvent(st, now, "followup_created", "followup", task.ID, owner,
		task.ID+" 已创建", task.Title)
	return []string{action.ID, decision.ID, task.ID}, nil
}

type NewActionInput struct {
	Title   string `json:"title"`
	Owner   string `json:"owner"`
	DueDate string `json:"dueDate"`
}

type NewDecisionInput struct {
	Title       string           `json:"title"`
	Summary     string           `json:"summary"`
	Owner       string           `json:"owner"`
	Meeting     string           `json:"meeting"`
	SourceQuote string           `json:"sourceQuote"`
	Supersedes  []string         `json:"supersedes"`
	Actions     []NewActionInput `json:"actions"`
}

func CreateDecision(st *State, now time.Time, in NewDecisionInput, actor string) ([]string, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: 决定标题不能为空", ErrConflict)
	}
	if actor == "" {
		actor = "当前用户"
	}

	decision := &Decision{
		ID: nextID(st, "DEC"), Title: title, Summary: strings.TrimSpace(in.Summary),
		Meeting: strings.TrimSpace(in.Meeting), Owner: strings.TrimSpace(in.Owner),
		Status: decisionActive, SourceQuote: strings.TrimSpace(in.SourceQuote),
		DecidedAt: now, UpdatedAt: now, StatusHistory: []StatusChange{},
	}
	if decision.Meeting == "" {
		decision.Meeting = now.Format("01 月 02 日") + " · 即时决策"
	}
	if decision.Owner == "" {
		decision.Owner = actor
	}
	st.Decisions = append(st.Decisions, decision)
	seeds := []string{decision.ID}

	for _, input := range in.Actions {
		actionTitle := strings.TrimSpace(input.Title)
		if actionTitle == "" {
			continue
		}
		dueDate := strings.TrimSpace(input.DueDate)
		if dueDate == "" {
			dueDate = now.AddDate(0, 0, 7).Format("2006-01-02")
		}
		if _, err := time.Parse("2006-01-02", dueDate); err != nil {
			return nil, fmt.Errorf("%w: 行动项日期应为 YYYY-MM-DD", ErrConflict)
		}
		owner := strings.TrimSpace(input.Owner)
		if owner == "" {
			owner = decision.Owner
		}
		action := &Action{
			ID: nextID(st, "ACT"), DecisionID: decision.ID, Title: actionTitle,
			Owner: owner, DueDate: dueDate, Status: actionOpen,
			CreatedAt: now, UpdatedAt: now,
			OwnerHistory: []OwnerChange{}, StatusHistory: []StatusChange{}, Evidence: []Evidence{},
		}
		st.Actions = append(st.Actions, action)
		appendEvent(st, now, "action_created", "action", action.ID, actor,
			"新增行动项 "+action.ID, action.Title)
	}

	for _, oldID := range in.Supersedes {
		old, err := findDecision(st, oldID)
		if err != nil {
			return nil, err
		}
		if old.ID == decision.ID {
			continue
		}
		decision.Supersedes = append(decision.Supersedes, old.ID)
		decisionStatusChange(st, old, decisionSuperseded, actor, "被 "+decision.ID+" 替代", now)
		old.SupersededBy = decision.ID
		seeds = append(seeds, old.ID)
		appendEvent(st, now, "superseded", "decision", old.ID, actor,
			old.ID+" 被 "+decision.ID+" 废止", title)
		for _, action := range st.Actions {
			if action.DecisionID != old.ID || action.Status == actionDone || action.Status == actionSuperseded {
				continue
			}
			actionStatusChange(st, action, actionSuperseded, actor, "随 "+old.ID+" 废止", now)
			appendEvent(st, now, "superseded", "action", action.ID, actor,
				action.ID+" 随旧决定废止", old.ID)
		}
		for _, task := range st.FollowUps {
			if task.DecisionID != old.ID || task.Status == taskDone || task.Status == taskSuperseded || task.Status == taskCancelled {
				continue
			}
			followUpStatusChange(task, taskSuperseded, actor, "随 "+old.ID+" 废止", now)
			appendEvent(st, now, "superseded", "followup", task.ID, actor,
				task.ID+" 随旧决定废止", old.ID)
		}
	}

	appendEvent(st, now, "decision_created", "decision", decision.ID, actor,
		"新增决定 "+decision.ID, decision.Title)
	return seeds, nil
}

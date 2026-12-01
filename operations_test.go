package main

import (
	"strings"
	"testing"
)

func TestAddEvidenceKeepsStatusHistory(t *testing.T) {
	st := seedState(testTime())
	now := testTime()
	seeds, err := AddEvidence(st, now, "ACT-201", "三套文案评审通过", "", "周可", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(seeds) != 1 || seeds[0] != "ACT-201" {
		t.Fatalf("seeds = %v", seeds)
	}
	action, _ := findAction(st, "ACT-201")
	if action.Status != actionDone {
		t.Fatalf("status = %s, want done", action.Status)
	}
	if len(action.StatusHistory) != 2 {
		t.Fatalf("status history lost: %+v", action.StatusHistory)
	}
	last := action.StatusHistory[len(action.StatusHistory)-1]
	if last.From != actionInProgress || last.To != actionDone {
		t.Fatalf("unexpected last transition: %+v", last)
	}
	if len(action.Evidence) != 1 || !strings.Contains(action.Evidence[0].Summary, "评审") {
		t.Fatalf("evidence not retained: %+v", action.Evidence)
	}
	if action.Evidence[0].ID != "EVD-002" {
		t.Fatalf("stable evidence ID collided: %s", action.Evidence[0].ID)
	}
}

func TestOwnerChangeRetainsPreviousOwner(t *testing.T) {
	st := seedState(testTime())
	_, err := ChangeOwner(st, testTime(), "ACT-203", "沈遥", "林岚", "罗晴休假")
	if err != nil {
		t.Fatal(err)
	}
	action, _ := findAction(st, "ACT-203")
	if action.Owner != "沈遥" || len(action.OwnerHistory) != 1 {
		t.Fatalf("owner history = %+v, owner = %s", action.OwnerHistory, action.Owner)
	}
	if action.OwnerHistory[0].From != "罗晴" || action.OwnerHistory[0].To != "沈遥" {
		t.Fatalf("unexpected owner history: %+v", action.OwnerHistory[0])
	}
}

func TestReopenPreservesEvidenceAndCreatesFollowUp(t *testing.T) {
	st := seedState(testTime())
	now := testTime().AddDate(0, 0, 1)
	seeds, err := ReopenDiscussion(st, now, "ACT-207", "客服反馈需要重新评估话术", "江屿", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(seeds) != 3 {
		t.Fatalf("seeds = %v", seeds)
	}
	action, _ := findAction(st, "ACT-207")
	if len(action.Evidence) != 1 {
		t.Fatalf("evidence lost: %+v", action.Evidence)
	}
	if len(action.StatusHistory) != 3 {
		t.Fatalf("status history should retain done and reopen: %+v", action.StatusHistory)
	}
	decision, _ := findDecision(st, "DEC-105")
	if decision.Status != decisionReopened || len(decision.StatusHistory) < 1 {
		t.Fatalf("decision history = %+v", decision)
	}
	var task *FollowUp
	for _, item := range st.FollowUps {
		if item.Type == "rediscuss" && item.CreatedAt.Equal(now) {
			task = item
		}
	}
	if task == nil || task.Status != taskOpen || task.ActionID != "ACT-207" {
		t.Fatalf("follow-up not created: %+v", task)
	}
}

func TestCreateDecisionSupersedesLinkedBranch(t *testing.T) {
	st := seedState(testTime())
	now := testTime()
	seeds, err := CreateDecision(st, now, NewDecisionInput{
		Title: "邀请奖励暂停一个月", Summary: "先观察阶梯奖励的作弊风险。",
		Owner: "苏禾", Supersedes: []string{"DEC-104"},
		Actions: []NewActionInput{{Title: "关闭奖励入口", Owner: "苏禾", DueDate: "2026-12-03"}},
	}, "苏禾")
	if err != nil {
		t.Fatal(err)
	}
	foundOldSeed := false
	for _, seed := range seeds {
		if seed == "DEC-104" {
			foundOldSeed = true
		}
	}
	if !foundOldSeed {
		t.Fatalf("supersede seed missing: %v", seeds)
	}
	old, _ := findDecision(st, "DEC-104")
	if old.Status != decisionSuperseded || old.SupersededBy == "" {
		t.Fatalf("old decision not superseded: %+v", old)
	}
	for _, id := range []string{"ACT-205", "ACT-206"} {
		action, _ := findAction(st, id)
		if action.Status != actionSuperseded {
			t.Fatalf("%s status = %s", id, action.Status)
		}
		if len(action.StatusHistory) == 0 {
			t.Fatalf("%s supersede history missing", id)
		}
	}
	decision, _ := findDecision(st, "DEC-104")
	if len(decision.StatusHistory) == 0 {
		t.Fatal("decision status history missing")
	}
}

func TestMockExtractionAssociatesActions(t *testing.T) {
	text := "决定：支付失败页增加人工客服入口\n行动：完成灰度发布｜负责人：江屿｜截止：2026-12-05"
	result := MockExtract(text, testTime())
	if result.Model != "local-rules-mock-v1" || len(result.Decisions) != 1 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	actions := result.Decisions[0].Actions
	if len(actions) != 1 || actions[0].Owner != "江屿" || actions[0].DueDate != "2026-12-05" {
		t.Fatalf("action parsing failed: %+v", actions)
	}
}

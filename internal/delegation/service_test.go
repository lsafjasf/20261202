package delegation

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	service, err := NewService(path)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	service.SetClock(func() time.Time {
		return time.Date(2026, 12, 2, 10, 30, 0, 0, time.FixedZone("CST", 8*3600))
	})
	return service
}

func TestSuggestionExplainsRanking(t *testing.T) {
	service := newTestService(t)
	suggestion, err := service.Suggestion("task-1042")
	if err != nil {
		t.Fatalf("Suggestion: %v", err)
	}
	if suggestion.StateRevision <= 0 || len(suggestion.Candidates) < 2 {
		t.Fatalf("unexpected suggestion: %+v", suggestion)
	}
	top := suggestion.Candidates[0]
	if top.MemberID == suggestion.Task.OwnerID {
		t.Fatal("task owner must not be recommended")
	}
	if !top.RoleMatch {
		t.Fatalf("top candidate should match responsibility: %+v", top)
	}
	if len(top.Reasons) < 3 {
		t.Fatalf("expected explainable reasons, got %d", len(top.Reasons))
	}
	if suggestion.Candidates[1].Score > top.Score {
		t.Fatal("candidates must be sorted by score")
	}
}

func TestConcurrentDelegationOnlyOneWins(t *testing.T) {
	service := newTestService(t)
	suggestion, err := service.Suggestion("task-1043")
	if err != nil {
		t.Fatalf("Suggestion: %v", err)
	}
	candidateID := suggestion.Candidates[0].MemberID
	const attempts = 8
	type outcome struct {
		result DelegationResult
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, attempts)
	var wait sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			result, err := service.Delegate("task-1043", DelegateRequest{
				Action:                "accept",
				ActorID:               fmt.Sprintf("%s", []string{"mgr-linlan", "mgr-zhouming", "mgr-chengxue"}[index%3]),
				CandidateID:           candidateID,
				ExpectedTaskVersion:   suggestion.Task.Version,
				ExpectedStateRevision: suggestion.StateRevision,
				Note:                  fmt.Sprintf("concurrent attempt %d", index),
			})
			outcomes <- outcome{result: result, err: err}
		}(i)
	}
	close(start)
	wait.Wait()
	close(outcomes)

	successes := 0
	conflicts := 0
	for item := range outcomes {
		if item.err == nil {
			successes++
			continue
		}
		var conflict *ConflictError
		if !errors.As(item.err, &conflict) {
			t.Fatalf("expected conflict, got %T: %v", item.err, item.err)
		}
		conflicts++
	}
	if successes != 1 || conflicts != attempts-1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	bootstrap := service.Bootstrap()
	task := taskByID(bootstrap.Tasks, "task-1043")
	if task == nil || task.Status != "delegated" || task.Version != suggestion.Task.Version+1 {
		t.Fatalf("unexpected task after concurrency: %+v", task)
	}
}

func TestRoleChangeForcesFreshEvaluation(t *testing.T) {
	service := newTestService(t)
	suggestion, err := service.Suggestion("task-1044")
	if err != nil {
		t.Fatalf("Suggestion: %v", err)
	}
	top := suggestion.Candidates[0]
	memberVersion := 0
	for _, member := range service.Bootstrap().Members {
		if member.ID == top.MemberID {
			memberVersion = member.Version
			break
		}
	}
	if memberVersion == 0 {
		t.Fatalf("candidate %s not found in state", top.MemberID)
	}
	_, err = service.UpdateMemberRole(top.MemberID, MemberRoleRequest{
		ActorID:               "mgr-zhouming",
		Responsibilities:      []string{"协作支持"},
		ExpectedMemberVersion: memberVersion,
	})
	if err != nil {
		t.Fatalf("UpdateMemberRole: %v", err)
	}

	_, err = service.Delegate("task-1044", DelegateRequest{
		Action:                "accept",
		ActorID:               "mgr-linlan",
		CandidateID:           top.MemberID,
		ExpectedTaskVersion:   suggestion.Task.Version,
		ExpectedStateRevision: suggestion.StateRevision,
	})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected state conflict, got %v", err)
	}
	if conflict.Code != "STATE_CHANGED" {
		t.Fatalf("expected STATE_CHANGED, got %s", conflict.Code)
	}
	if conflict.Suggestion == nil || conflict.Suggestion.StateRevision <= suggestion.StateRevision {
		t.Fatalf("conflict must include a freshly evaluated suggestion: %+v", conflict.Suggestion)
	}
}

func TestUndoRecordsOperatorAndRestoresTask(t *testing.T) {
	service := newTestService(t)
	suggestion, err := service.Suggestion("task-1045")
	if err != nil {
		t.Fatalf("Suggestion: %v", err)
	}
	result, err := service.Delegate("task-1045", DelegateRequest{
		Action:                "reassign",
		ActorID:               "mgr-linlan",
		CandidateID:           suggestion.Candidates[0].MemberID,
		ExpectedTaskVersion:   suggestion.Task.Version,
		ExpectedStateRevision: suggestion.StateRevision,
		Note:                  "test handoff",
	})
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	originalID := result.Delegation.ID
	undo, err := service.Undo(originalID, UndoRequest{
		ActorID: "mgr-zhouming",
		Note:    "undo test",
	})
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if undo.Delegation.UndoOf != originalID {
		t.Fatalf("undo record must reference original: %+v", undo.Delegation)
	}
	if undo.Delegation.ActorID != "mgr-zhouming" {
		t.Fatalf("undo operator not retained: %+v", undo.Delegation)
	}
	if undo.Task.Status != "pending" || undo.Task.OwnerID != suggestion.Task.OwnerID {
		t.Fatalf("task was not restored: %+v", undo.Task)
	}

	reloaded, err := NewService(service.path)
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	var original *Delegation
	for index := range reloaded.state.Delegations {
		record := reloaded.state.Delegations[index]
		if record.ID == originalID {
			original = &record
			break
		}
	}
	if original == nil || original.Status != "undone" || original.UndoneByID != "mgr-zhouming" {
		t.Fatalf("persisted original record lost undo metadata: %+v", original)
	}
}

func TestCancelCanBeUndone(t *testing.T) {
	service := newTestService(t)
	suggestion, err := service.Suggestion("task-1047")
	if err != nil {
		t.Fatalf("Suggestion: %v", err)
	}
	result, err := service.Delegate("task-1047", DelegateRequest{
		Action:                "cancel",
		ActorID:               "mgr-chengxue",
		ExpectedTaskVersion:   suggestion.Task.Version,
		ExpectedStateRevision: suggestion.StateRevision,
		Note:                  "需求已合并",
	})
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if result.Task.Status != "cancelled" || result.Delegation.Action != "cancel" {
		t.Fatalf("unexpected cancel result: %+v", result)
	}
	undo, err := service.Undo(result.Delegation.ID, UndoRequest{
		ActorID: "mgr-linlan",
		Note:    "撤销取消",
	})
	if err != nil {
		t.Fatalf("undo cancel: %v", err)
	}
	if undo.Task.Status != "pending" || undo.Task.OwnerID != suggestion.Task.OwnerID {
		t.Fatalf("cancel undo did not restore task: %+v", undo.Task)
	}
	if undo.Delegation.UndoOf != result.Delegation.ID || undo.Delegation.ActorID != "mgr-linlan" {
		t.Fatalf("cancel undo record incomplete: %+v", undo.Delegation)
	}
}

func taskByID(tasks []Task, id string) *Task {
	for index := range tasks {
		if tasks[index].ID == id {
			return &tasks[index]
		}
	}
	return nil
}

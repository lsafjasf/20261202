package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"handbook/internal/checker"
	"handbook/internal/domain"
	"handbook/internal/policy"
	"handbook/internal/store"
)

func TestCheckFlowRetainsPolicyAndConfirmations(t *testing.T) {
	t.Parallel()
	svc, checksPath := newTestService(t)
	ctx := context.Background()
	original := domain.Input{
		EmploymentType: "full_time",
		WorkLocation:   "shanghai",
		Situation:      "员工在试用期，计划每周远程办公两天，并咨询年假折算。",
	}

	check, err := svc.Create(ctx, original)
	if err != nil {
		t.Fatalf("create check: %v", err)
	}
	if check.CurrentRevision != 1 || len(check.Revisions) != 1 {
		t.Fatalf("unexpected initial revisions: %+v", check.Revisions)
	}
	first := check.Revisions[0]
	if first.PolicyVersion == "" || first.PolicyDigest == "" {
		t.Fatalf("policy snapshot missing: %+v", first)
	}
	if len(first.Assessments) == 0 {
		t.Fatal("expected potentially applicable clauses")
	}
	for _, assessment := range first.Assessments {
		if assessment.Location == "" || len(assessment.FactsToConfirm) == 0 || len(assessment.Exceptions) == 0 {
			t.Fatalf("assessment is missing required context: %+v", assessment)
		}
	}

	confirmed, err := svc.Confirm(check.ID, ConfirmationInput{
		Revision: 1,
		ClauseID: "remote-work",
		Decision: domain.DecisionApplicable,
		Note:     "经理已批准远程申请",
		Manager:  "李经理",
	})
	if err != nil {
		t.Fatalf("confirm clause: %v", err)
	}
	if len(confirmed.Confirmations) != 1 {
		t.Fatalf("expected one confirmation, got %d", len(confirmed.Confirmations))
	}

	changed := original
	changed.WorkLocation = "chengdu"
	reassessed, err := svc.Reassess(ctx, check.ID, changed)
	if err != nil {
		t.Fatalf("reassess check: %v", err)
	}
	if reassessed.CurrentRevision != 2 || len(reassessed.Revisions) != 2 {
		t.Fatalf("expected a second revision: %+v", reassessed.Revisions)
	}
	if len(reassessed.Confirmations) != 1 {
		t.Fatal("reassessment must retain earlier confirmations")
	}
	second := reassessed.Revisions[1]
	if second.Reason != "工作地点变更" {
		t.Fatalf("unexpected reassessment reason: %q", second.Reason)
	}
	if second.PolicyVersion != first.PolicyVersion || second.PolicyDigest != first.PolicyDigest {
		t.Fatal("reassessment must retain the policy snapshot")
	}

	if _, err := svc.Confirm(check.ID, ConfirmationInput{
		Revision: 1,
		ClauseID: "remote-work",
		Decision: domain.DecisionApplicable,
		Manager:  "李经理",
	}); !errors.Is(err, ErrNotCurrent) {
		t.Fatalf("expected stale revision error, got %v", err)
	}

	reopened, err := store.OpenFile(checksPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	persisted, err := reopened.Get(check.ID)
	if err != nil {
		t.Fatalf("get persisted check: %v", err)
	}
	if persisted.CurrentRevision != 2 || len(persisted.Confirmations) != 1 {
		t.Fatalf("persisted check lost history: %+v", persisted)
	}
}

func TestCreateRejectsUnknownOptions(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	_, err := svc.Create(context.Background(), domain.Input{
		EmploymentType: "contractor",
		WorkLocation:   "shanghai",
		Situation:      "需要确认条款",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Field != "employment_type" {
		t.Fatalf("expected employment type validation error, got %v", err)
	}
}

func TestCreateAcceptsChineseLabels(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	check, err := svc.Create(context.Background(), domain.Input{
		EmploymentType: "全职",
		WorkLocation:   "上海",
		Situation:      "需要确认年假折算。",
	})
	if err != nil {
		t.Fatalf("create with Chinese labels: %v", err)
	}
	context := check.Revisions[0].Context
	if context.EmploymentType != "full_time" || context.WorkLocation != "shanghai" {
		t.Fatalf("labels were not normalized: %+v", context)
	}
}

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	handbook, err := policy.Load(filepath.Join("..", "..", "data", "handbook.json"))
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	checksPath := filepath.Join(t.TempDir(), "checks.json")
	checks, err := store.OpenFile(checksPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(handbook, checker.NewMock(), checks), checksPath
}

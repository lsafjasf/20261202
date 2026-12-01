package checker

import (
	"context"
	"path/filepath"
	"testing"

	"handbook/internal/domain"
	"handbook/internal/policy"
)

func TestEvaluateChangesWithWorkLocation(t *testing.T) {
	t.Parallel()
	handbook, err := policy.Load(filepath.Join("..", "..", "data", "handbook.json"))
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	model := NewMock()
	base := domain.Input{
		EmploymentType: "full_time",
		WorkLocation:   "shanghai",
		Situation:      "计划每周远程办公两天",
	}

	shanghai, err := model.Evaluate(context.Background(), handbook, base)
	if err != nil {
		t.Fatalf("evaluate shanghai: %v", err)
	}
	remote := findAssessment(t, shanghai, "remote-work")
	if remote.Applicability != domain.ApplicabilityLikely {
		t.Fatalf("expected likely in Shanghai, got %q", remote.Applicability)
	}

	base.WorkLocation = "chengdu"
	chengdu, err := model.Evaluate(context.Background(), handbook, base)
	if err != nil {
		t.Fatalf("evaluate chengdu: %v", err)
	}
	remote = findAssessment(t, chengdu, "remote-work")
	if remote.Applicability != domain.ApplicabilityConditional {
		t.Fatalf("expected conditional in Chengdu, got %q", remote.Applicability)
	}
	if remote.Location == "" || len(remote.Exceptions) == 0 {
		t.Fatal("result should include clause location and exceptions")
	}
}

func findAssessment(t *testing.T, assessments []domain.Assessment, clauseID string) domain.Assessment {
	t.Helper()
	for _, assessment := range assessments {
		if assessment.ClauseID == clauseID {
			return assessment
		}
	}
	t.Fatalf("clause %q not found in assessments", clauseID)
	return domain.Assessment{}
}

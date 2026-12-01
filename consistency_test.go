package main

import "testing"

func TestConsistencyFlagsOppositePreference(t *testing.T) {
	result := EvaluateConsistency(
		SideA,
		map[string]string{
			DimFacts:        SideB,
			DimCitations:    SideB,
			DimCompleteness: SideB,
			DimExpression:   SideB,
		},
		"我认为响应 B 明显更好。",
		nil,
	)
	if result.Status != "review" {
		t.Fatalf("status = %q, want review", result.Status)
	}
	if result.Checks[1].Passed {
		t.Fatalf("alignment check should fail")
	}
}

func TestConsistencyAcceptsIndependentTradeoffs(t *testing.T) {
	result := EvaluateConsistency(
		SideA,
		map[string]string{
			DimFacts:        SideA,
			DimCitations:    SideB,
			DimCompleteness: SideA,
			DimExpression:   SideTie,
		},
		"响应 A 的事实和完整性更可靠，引用略弱。",
		[]string{"覆盖更完整"},
	)
	if result.Status != "consistent" {
		t.Fatalf("status = %q, checks = %+v", result.Status, result.Checks)
	}
}

func TestConsistencyWarnsOnMissingReason(t *testing.T) {
	result := EvaluateConsistency(
		SideTie,
		map[string]string{
			DimFacts:        SideA,
			DimCitations:    SideB,
			DimCompleteness: SideTie,
			DimExpression:   SideTie,
		},
		"",
		nil,
	)
	if result.Status != "review" {
		t.Fatalf("status = %q, want review", result.Status)
	}
	if result.Checks[2].Passed {
		t.Fatalf("reason check should fail")
	}
}

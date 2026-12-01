package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"titlecompare/internal/domain"
	"titlecompare/internal/store"
)

const testSummary = "《星云引擎》在2026年完成了3次重大升级，市场份额增长18%，客户覆盖金融与医疗行业。"

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return New(st)
}

func mustProject(p domain.Project, err error) domain.Project {
	if err != nil {
		panic("unexpected error: " + err.Error())
	}
	return p
}

func TestCreateProjectGeneratesFiveScoredCandidates(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))

	if len(p.Candidates) != 5 {
		t.Fatalf("want 5 candidates, got %d", len(p.Candidates))
	}
	for _, c := range p.Candidates {
		if len(c.Versions) != 1 || c.ActiveV != 1 {
			t.Fatalf("candidate %s should start at v1", c.ID)
		}
		snap := c.Versions[0].ScoreSnapshot
		if snap.Attraction <= 0 || snap.Completeness <= 0 || snap.LengthFit <= 0 || snap.Total <= 0 {
			t.Fatalf("score snapshot incomplete: %+v", snap)
		}
		if snap.RuleVersion != 1 || snap.FactVersion != 1 {
			t.Fatalf("unexpected snapshot versions: %+v", snap)
		}
	}
	if p.ActiveFactV != 1 || len(p.Facts) != 1 {
		t.Fatalf("unexpected facts: %+v", p.Facts)
	}
}

func TestCreateProjectRejectsShortSummary(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.CreateProject("太短"); !errors.Is(err, ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
}

func TestRewriteKeepsHistoryAndAllowsRollback(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))
	target := p.Candidates[0]
	original := target.Versions[0].Text

	updated := mustProject(svc.RewriteCandidate(p.ID, target.ID, "改成问句"))
	c := findCandidateInProject(updated, target.ID)
	if c.ActiveV != 2 || len(c.Versions) != 2 {
		t.Fatalf("rewrite should append v2, got active=%d versions=%d", c.ActiveV, len(c.Versions))
	}
	if c.Versions[0].Text != original {
		t.Fatal("old version text must be preserved for rollback")
	}

	rolled := mustProject(svc.RollbackCandidate(p.ID, target.ID, 1))
	c = findCandidateInProject(rolled, target.ID)
	if c.ActiveV != 1 || len(c.Versions) != 2 {
		t.Fatalf("rollback must keep history, got active=%d versions=%d", c.ActiveV, len(c.Versions))
	}

	again := mustProject(svc.RollbackCandidate(p.ID, target.ID, 2))
	c = findCandidateInProject(again, target.ID)
	if c.ActiveV != 2 {
		t.Fatalf("should be able to switch forward again, got %d", c.ActiveV)
	}
}

func TestRewriteRejectedWhenFactConstraintLost(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))
	var target domain.Candidate
	for _, c := range p.Candidates {
		if c.Versions[0].ScoreSnapshot.Length > 14 &&
			!containsAny(c.Versions[0].Text, p.Facts[0].Numbers) {
			target = c
		}
	}
	if target.ID == "" {
		t.Fatal("test fixture: no long candidate without numbers found")
	}

	// 缩短到 14 字会丢掉实体等已承载的硬事实，必须被拒绝且不产生新版本。
	_, err := svc.RewriteCandidate(p.ID, target.ID, "精简缩短到很短")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("want validation error for missing facts, got %v", err)
	}
	after := mustProject(svc.GetProject(p.ID))
	c := findCandidateInProject(after, target.ID)
	if len(c.Versions) != 1 {
		t.Fatalf("rejected rewrite must not append version, got %d", len(c.Versions))
	}
}

func TestScoringRuleBumpCreatesSideBySideConflict(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))
	target := p.Candidates[0]
	oldScore := target.Versions[0].ScoreSnapshot

	bumped := mustProject(svc.BumpScoringRule(p.ID))
	c := findCandidateInProject(bumped, target.ID)
	if c.ActiveV != 2 || len(c.Versions) != 2 {
		t.Fatalf("rule bump should add rescored version, got active=%d", c.ActiveV)
	}
	newScore := c.Versions[1].ScoreSnapshot
	if newScore.RuleVersion != 2 || oldScore.RuleVersion != 1 {
		t.Fatalf("rule versions not tracked correctly: old=%d new=%d",
			oldScore.RuleVersion, newScore.RuleVersion)
	}
	if c.Versions[0].ScoreSnapshot.Total == newScore.Total &&
		c.Versions[0].ScoreSnapshot.LengthFit == newScore.LengthFit {
		t.Fatal("new rule should produce a distinguishable score snapshot")
	}
	// 旧候选依然可以回切，实现冲突并列下的回退。
	rolled := mustProject(svc.RollbackCandidate(p.ID, target.ID, 1))
	if findCandidateInProject(rolled, target.ID).ActiveV != 1 {
		t.Fatal("rollback to pre-bump candidate failed")
	}
}

func TestFactRuleBumpKeepsOldFactVersions(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))

	bumped := mustProject(svc.BumpFactRule(p.ID))
	if len(bumped.Facts) != 2 || bumped.ActiveFactV != 2 {
		t.Fatalf("want a second fact version, got %+v", bumped.Facts)
	}
	if bumped.Facts[0].Version != 1 || bumped.Facts[1].RuleVersion != 2 {
		t.Fatalf("fact version history corrupted: %+v", bumped.Facts)
	}
	// 已生成的候选仍然指向旧事实版本，前端据此展示事实冲突。
	if bumped.Candidates[0].Versions[0].FactVersion != 1 {
		t.Fatal("existing candidates must retain their original fact version")
	}
}

func TestComparisonAndFinalChoiceRequireReasonAndKeepAuditTrail(t *testing.T) {
	svc := newTestService(t)
	p := mustProject(svc.CreateProject(testSummary))
	a, b := p.Candidates[0], p.Candidates[1]

	if _, err := svc.SaveComparison(p.ID, ComparisonRequest{
		CandidateAID: a.ID, CandidateBID: b.ID, WinnerID: a.ID, Reason: "短",
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("short reason should be rejected, got %v", err)
	}

	p = mustProject(svc.SaveComparison(p.ID, ComparisonRequest{
		CandidateAID: a.ID, CandidateBID: b.ID, WinnerID: b.ID,
		Reason: "信息完整度更高且包含关键数字",
	}))
	if len(p.Comparisons) != 1 {
		t.Fatalf("comparison not saved: %+v", p.Comparisons)
	}

	if _, err := svc.SaveFinalChoice(p.ID, FinalChoiceRequest{
		CandidateID: b.ID, Basis: "依据",
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("short basis should be rejected, got %v", err)
	}

	p = mustProject(svc.SaveFinalChoice(p.ID, FinalChoiceRequest{
		CandidateID:  b.ID,
		Basis:        "经并列比较胜出，事实约束齐全且长度适配",
		ComparisonID: p.Comparisons[0].ID,
	}))
	if p.ActiveChoice == "" || len(p.FinalChoices) != 1 {
		t.Fatalf("final choice not saved: %+v", p.FinalChoices)
	}
	choice := p.FinalChoices[0]
	if choice.FactVersion != 1 || choice.ScoreRule != 1 || choice.TitleVersion != 1 {
		t.Fatalf("final choice must snapshot versions: %+v", choice)
	}

	// 重新选择会追加记录而不是覆盖，审计轨迹完整保留。
	p = mustProject(svc.SaveFinalChoice(p.ID, FinalChoiceRequest{
		CandidateID: a.ID, Basis: "改用更具吸引力的表达并保留全部事实",
	}))
	if len(p.FinalChoices) != 2 || p.ActiveChoice != p.FinalChoices[1].ID {
		t.Fatalf("expected appended choice and updated active pointer: %+v", p.FinalChoices)
	}
}

func findCandidateInProject(p domain.Project, id string) *domain.Candidate {
	for i := range p.Candidates {
		if p.Candidates[i].ID == id {
			return &p.Candidates[i]
		}
	}
	panic("candidate not found: " + id)
}

func containsAny(text string, items []string) bool {
	for _, item := range items {
		if len(item) > 0 && strings.Contains(text, item) {
			return true
		}
	}
	return false
}

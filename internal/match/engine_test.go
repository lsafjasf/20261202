package match

import (
	"testing"

	"matchapp/internal/store"
)

func sampleData() (store.Candidate, store.Job) {
	cand := store.Candidate{
		ID:     "c1",
		Skills: []string{"Go", "React"},
		Cases: []store.Case{
			{ID: "case1", Tags: []string{"Go", "PostgreSQL"}},
		},
	}
	job := store.Job{
		ID:      "j1",
		Version: 1,
		Requirements: []store.SkillRequirement{
			{Name: "Go", Weight: 50, MustHave: true},
			{Name: "React", Weight: 30, MustHave: false},
			{Name: "AWS", Weight: 20, MustHave: false},
		},
	}
	return cand, job
}

func TestAnalyzeClassifiesSkillsAndScores(t *testing.T) {
	cand, job := sampleData()
	snap := Analyze(cand, job, nil, nil, ReasonInitial, false, "", "2026-01-01T00:00:00Z", "s1")

	status := map[string]string{}
	for _, a := range snap.Assessments {
		status[a.Skill] = a.Status
	}
	if status["Go"] != "matched" {
		t.Fatalf("Go 应为 matched，实际 %s", status["Go"])
	}
	if status["AWS"] != "gap" {
		t.Fatalf("AWS 应为 gap，实际 %s", status["AWS"])
	}
	if len(snap.Gaps) != 1 || snap.Gaps[0] != "AWS" {
		t.Fatalf("缺口列表错误: %v", snap.Gaps)
	}
	if len(snap.Questions) == 0 {
		t.Fatal("缺口技能应生成待确认问题")
	}
	if snap.RawScore <= 0 || snap.RawScore > 100 {
		t.Fatalf("原始评分越界: %v", snap.RawScore)
	}
	if snap.Level != "high" && snap.Level != "medium" && snap.Level != "low" {
		t.Fatalf("评分等级非法: %s", snap.Level)
	}
}

func TestManualMarkLowersAdjustedOnly(t *testing.T) {
	cand, job := sampleData()
	base := Analyze(cand, job, nil, nil, ReasonInitial, false, "", "2026-01-01T00:00:00Z", "s1")
	marked := Analyze(cand, job, nil, map[string]bool{"Go": true},
		ReasonWeightChange, false, "", "2026-01-02T00:00:00Z", "s2")

	if marked.RawScore != base.RawScore {
		t.Fatalf("人工标记不应改变原始评分: %v != %v", marked.RawScore, base.RawScore)
	}
	if marked.AdjustedScore >= base.AdjustedScore {
		t.Fatalf("人工标记后调整分应下降: %v >= %v", marked.AdjustedScore, base.AdjustedScore)
	}
}

func TestMustHaveGapCapsScore(t *testing.T) {
	cand, job := sampleData()
	job.Requirements = []store.SkillRequirement{
		{Name: "AWS", Weight: 10, MustHave: true},
		{Name: "Go", Weight: 90, MustHave: false},
	}
	snap := Analyze(cand, job, nil, nil, ReasonInitial, false, "", "2026-01-01T00:00:00Z", "s1")
	if snap.RawScore > 60 {
		t.Fatalf("必备项缺口时评分应封顶 60，实际 %v", snap.RawScore)
	}
}

func TestLockMessagePropagates(t *testing.T) {
	cand, job := sampleData()
	snap := Analyze(cand, job, nil, nil, ReasonWeightChange, true, "locked",
		"2026-01-01T00:00:00Z", "s1")
	if !snap.ManualLocked || snap.ManualLockMessage != "locked" {
		t.Fatalf("人工锁定信息未透传: %+v", snap)
	}
}

func TestBuildComparisons(t *testing.T) {
	cand, job := sampleData()
	s1 := Analyze(cand, job, nil, nil, ReasonInitial, false, "", "t1", "s1")
	s2 := Analyze(cand, job, map[string]int{"AWS": 60, "Go": 20, "React": 20},
		nil, ReasonWeightChange, false, "", "t2", "s2")
	cmp := BuildComparisons([]store.MatchSnapshot{s1, s2})
	if len(cmp) != 1 {
		t.Fatalf("应生成 1 条对比，实际 %d", len(cmp))
	}
	if cmp[0].Reason != ReasonWeightChange || cmp[0].NewSnapshotID != "s2" {
		t.Fatalf("对比内容错误: %+v", cmp[0])
	}
}

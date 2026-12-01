package main

import (
	"testing"
	"time"
)

func TestUnionEvidenceDedup(t *testing.T) {
	a := []EvidenceRef{{Kind: "achievement", ID: "a1"}, {Kind: "feedback", ID: "f1"}}
	b := []EvidenceRef{{Kind: "achievement", ID: "a1"}, {Kind: "achievement", ID: "a2"}}
	got := unionEvidence(a, b)
	if len(got) != 3 {
		t.Fatalf("expected 3 deduped refs, got %d", len(got))
	}
	if got[0].ID != "a1" || got[1].ID != "f1" || got[2].ID != "a2" {
		t.Fatalf("unexpected order/content: %+v", got)
	}
}

func TestIsStaleAchievement(t *testing.T) {
	g := Goal{ID: "g1", PeriodStart: "2026-01-01"}
	cases := []struct {
		name string
		a    Achievement
		want bool
	}{
		{"superseded", Achievement{ID: "a1", Date: "2026-05-01", SupersededBy: "a2"}, true},
		{"before period", Achievement{ID: "a2", Date: "2025-11-15"}, true},
		{"in period", Achievement{ID: "a3", Date: "2026-06-30"}, false},
		{"empty", Achievement{}, false},
	}
	for _, c := range cases {
		if got := isStaleAchievement(c.a, g); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestMergeEvidenceAcrossVersions(t *testing.T) {
	goals := []Goal{{ID: "g1", PeriodStart: "2026-01-01"}}
	achs := []Achievement{
		{ID: "a1", GoalID: "g1", Date: "2026-06-30"},
		{ID: "a2", GoalID: "g1", Date: "2025-11-15", SupersededBy: "a1"},
	}
	d := &Draft{Versions: []DraftVersion{
		{Version: 1, Statements: []Statement{
			{ID: "s1", GoalID: "g1", Evidence: []EvidenceRef{{Kind: "achievement", ID: "a1"}}},
		}},
		{Version: 2, Statements: []Statement{
			{ID: "s1", GoalID: "g1", Evidence: []EvidenceRef{
				{Kind: "achievement", ID: "a1"}, // 重复，应去重
				{Kind: "achievement", ID: "a2"}, // 过期，应标记
			}},
		}},
	}}
	merged := MergeEvidenceAcrossVersions(d, goals, achs)
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged refs, got %d: %+v", len(merged), merged)
	}
	byID := map[string]EvidenceRef{}
	for _, ev := range merged {
		byID[ev.ID] = ev
	}
	if byID["a1"].Stale {
		t.Errorf("a1 should not be stale")
	}
	if !byID["a2"].Stale {
		t.Errorf("a2 should be marked stale")
	}
}

func TestMockModelFlagsUnsupported(t *testing.T) {
	m := MockModel{}
	stmts := m.Generate(GenerateInput{
		Goals: []Goal{{ID: "g1", Title: "目标一"}, {ID: "g2", Title: "目标二"}},
		Achievements: []Achievement{
			{ID: "a1", GoalID: "g1", Title: "成果"},
		},
	})
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d", len(stmts))
	}
	if stmts[0].Unsupported || len(stmts[0].Evidence) != 1 {
		t.Errorf("g1 statement should be supported: %+v", stmts[0])
	}
	if !stmts[1].Unsupported {
		t.Errorf("g2 statement should be flagged unsupported")
	}
}

func TestSaveVersionKeepsHistoryAndEvidence(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{
		ID:        "d1",
		CreatedAt: time.Now(),
		Versions: []DraftVersion{{Version: 1, Statements: []Statement{
			{ID: "s1", GoalID: "g1", Text: "原文", Evidence: []EvidenceRef{{Kind: "achievement", ID: "a1"}}},
		}}},
	}
	if err := store.AddDraft(d); err != nil {
		t.Fatal(err)
	}
	// 模拟管理者修改评语但不带证据：服务端应强制保留旧引用
	d.Versions = append(d.Versions, DraftVersion{
		Version: 2,
		Statements: []Statement{
			func() Statement {
				st := Statement{ID: "s1", GoalID: "g1", Text: "修改后的评语", EditedBy: "manager"}
				st.Evidence = unionEvidence(d.Versions[0].Statements[0].Evidence, st.Evidence)
				return st
			}(),
		},
	})
	if err := store.UpdateDraft(d); err != nil {
		t.Fatal(err)
	}
	got, _ := store.GetDraft("d1")
	if len(got.Versions) != 2 {
		t.Fatalf("old versions must be kept, got %d", len(got.Versions))
	}
	latest := got.Latest().Statements[0]
	if len(latest.Evidence) != 1 || latest.Evidence[0].ID != "a1" {
		t.Fatalf("edited statement must retain cited evidence: %+v", latest)
	}
}

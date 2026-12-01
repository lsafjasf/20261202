package generator

import (
	"testing"

	"weeklyreport/internal/model"
)

func sampleBundle() Bundle {
	return Bundle{
		Tasks: []model.Task{
			{ID: "task-1", Title: "已完成任务", Owner: "甲", Status: model.StatusDone},
			{ID: "task-2", Title: "进行中任务", Owner: "乙", Status: model.StatusInProgress},
		},
		Meetings: []model.Meeting{
			{ID: "meeting-1", Title: "例会", Decisions: []string{"决定 A", "决定 B"}},
		},
		Risks: []model.Risk{
			{ID: "risk-1", Title: "开放风险", Level: "高", Status: model.RiskOpen, Mitigation: "缓解动作"},
			{ID: "risk-2", Title: "关闭风险", Level: "低", Status: model.RiskClosed},
		},
	}
}

func TestBuildSections(t *testing.T) {
	sections := Build(sampleBundle(), "now")

	achievements := sections[model.SectionAchievements].Items
	if len(achievements) != 3 {
		t.Fatalf("achievements = %d items, want 3 (1 task + 2 decisions)", len(achievements))
	}
	if achievements[0].SourceRefs[0].ID != "task-1" {
		t.Fatalf("first achievement must trace to task-1, got %+v", achievements[0].SourceRefs)
	}

	issues := sections[model.SectionIssues].Items
	if len(issues) != 1 || issues[0].SourceRefs[0].ID != "risk-1" {
		t.Fatalf("issues must contain only the open risk, got %+v", issues)
	}

	plans := sections[model.SectionPlans].Items
	if len(plans) != 2 {
		t.Fatalf("plans = %d items, want 2 (unfinished task + open risk)", len(plans))
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	first := Build(sampleBundle(), "now")
	second := Build(sampleBundle(), "now")
	if first[model.SectionAchievements].Items[0].Text != second[model.SectionAchievements].Items[0].Text {
		t.Fatal("mock generator output must be deterministic for identical inputs")
	}
}

func TestRegeneratePreservesLockedSections(t *testing.T) {
	current := Build(sampleBundle(), "before")
	locked := current[model.SectionAchievements]
	locked.Locked = true
	locked.Items[0].Text = "人工锁定内容"
	current[model.SectionAchievements] = locked

	// After the done task regresses, achievements would lose that item on
	// rebuild; the locked section must nevertheless remain untouched.
	bundle := sampleBundle()
	bundle.Tasks[0].Status = model.StatusTodo

	rebuilt, changed := Regenerate(current, bundle, "after")
	if rebuilt[model.SectionAchievements].Items[0].Text != "人工锁定内容" {
		t.Fatal("locked section was modified during recalculation")
	}
	if rebuilt[model.SectionAchievements].Locked != true {
		t.Fatal("locked flag must be preserved")
	}
	for _, key := range changed {
		if key == model.SectionAchievements {
			t.Fatal("locked section must not appear in the changed list")
		}
	}
	if len(changed) != 2 {
		t.Fatalf("changed sections = %v, want issues and plans", changed)
	}
	if rebuilt[model.SectionPlans].UpdatedAt != "after" {
		t.Fatal("unlocked section should be rebuilt with the new timestamp")
	}
}

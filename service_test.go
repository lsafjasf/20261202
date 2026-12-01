package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	return NewService(store)
}

func TestGenerateDeduplicatesAndPreservesVariants(t *testing.T) {
	service := newTestService(t)
	experience := "负责会员产品，从 0 到 1 搭建续费体系，协调研发、运营和数据团队完成三轮实验，续费率提升 12%。"

	first, err := service.Generate(experience, nil)
	if err != nil {
		t.Fatalf("first Generate: %v", err)
	}
	if len(first.Added) != 4 {
		t.Fatalf("first added = %d, want 4", len(first.Added))
	}
	if first.State.Stats.Active != 4 {
		t.Fatalf("active = %d, want 4", first.State.Stats.Active)
	}
	for _, question := range first.Added {
		if question.Source != nil {
			t.Fatalf("first variant should not have source: %#v", question.Source)
		}
		if question.JobVersion != first.State.Job.Version {
			t.Fatalf("question version = %d, job version = %d", question.JobVersion, first.State.Job.Version)
		}
		if question.CompetencyID == "" || question.AssessmentPoint == "" {
			t.Fatalf("question missing competency or assessment point: %#v", question)
		}
		if len(question.FollowUps) == 0 {
			t.Fatalf("question missing follow-up: %#v", question)
		}
	}

	second, err := service.Generate(experience, nil)
	if err != nil {
		t.Fatalf("second Generate: %v", err)
	}
	if len(second.Added) != 4 {
		t.Fatalf("second added = %d, want 4", len(second.Added))
	}
	seen := map[string]bool{}
	for _, question := range append(first.Added, second.Added...) {
		key := question.CompetencyID + "|" + question.Text
		if seen[key] {
			t.Fatalf("duplicate question generated: %s", question.Text)
		}
		seen[key] = true
	}
	for _, question := range second.Added {
		if question.Source == nil {
			t.Fatalf("second variant missing source: %#v", question)
		}
		if question.Source.Relation != "same_point_variant" {
			t.Fatalf("source relation = %q", question.Source.Relation)
		}
		if question.VariantNo != 2 {
			t.Fatalf("variant number = %d, want 2", question.VariantNo)
		}
	}

	third, err := service.Generate(experience, nil)
	if err != nil {
		t.Fatalf("third Generate: %v", err)
	}
	if len(third.Added) != 4 {
		t.Fatalf("third added = %d, want 4", len(third.Added))
	}
	all, err := service.Generate(experience, nil)
	if err != nil {
		t.Fatalf("final Generate: %v", err)
	}
	if len(all.Added) != 0 {
		t.Fatalf("exhausted variants added = %d, want 0", len(all.Added))
	}
	if all.Skipped != 4 {
		t.Fatalf("skipped = %d, want 4", all.Skipped)
	}
}

func TestJobVersionMarksQuestionsStale(t *testing.T) {
	service := newTestService(t)
	first, err := service.Generate("负责跨团队项目，推动三个团队按期上线。", nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	oldVersion := first.State.Job.Version
	competencies := append([]Competency(nil), first.State.Job.Competencies...)
	competencies[0].Description = "更新后的能力说明"
	competencies = append(competencies, Competency{Name: "商业判断", Description: "评估机会与投入产出"})

	updated, err := service.UpdateJob("高级产品经理", competencies)
	if err != nil {
		t.Fatalf("UpdateJob: %v", err)
	}
	if updated.Job.Version != oldVersion+1 {
		t.Fatalf("version = %d, want %d", updated.Job.Version, oldVersion+1)
	}
	if updated.Stats.Stale != len(first.Added) {
		t.Fatalf("stale = %d, want %d", updated.Stats.Stale, len(first.Added))
	}
	for _, question := range updated.Questions {
		if !question.Stale || question.StaleReason == "" {
			t.Fatalf("old question not marked stale: %#v", question)
		}
	}

	again, err := service.UpdateJob(updated.Job.Title, updated.Job.Competencies)
	if err != nil {
		t.Fatalf("no-op UpdateJob: %v", err)
	}
	if again.Job.Version != updated.Job.Version {
		t.Fatalf("no-op update changed version to %d", again.Job.Version)
	}

	regenerated, err := service.Generate("负责跨团队项目，推动三个团队按期上线。", nil)
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	if len(regenerated.Added) != 5 {
		t.Fatalf("new version added = %d, want 5", len(regenerated.Added))
	}
	for _, question := range regenerated.Added {
		if question.Stale || question.JobVersion != updated.Job.Version {
			t.Fatalf("new question has wrong version state: %#v", question)
		}
	}
}

func TestReplaceArchivesSourceAndKeepsSnapshot(t *testing.T) {
	service := newTestService(t)
	generated, err := service.Generate("负责复杂问题拆解和数据验证，结果超出预期。", []string{"comp_problem"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	original := generated.Added[0]
	state, err := service.SetFavorite(original.ID, true)
	if err != nil {
		t.Fatalf("SetFavorite: %v", err)
	}
	if !state.Questions[0].Favorite {
		t.Fatal("favorite flag not persisted")
	}

	replaced, err := service.Replace(original.ID, "候选人负责复杂问题拆解和数据验证，结果超出预期。")
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if replaced.Question.Text == original.Text {
		t.Fatal("replacement reused original text")
	}
	if replaced.Question.Source == nil {
		t.Fatal("replacement missing source snapshot")
	}
	if replaced.Question.Source.QuestionID != original.ID ||
		replaced.Question.Source.Question != original.Text ||
		replaced.Question.Source.Relation != "replacement" {
		t.Fatalf("unexpected source snapshot: %#v", replaced.Question.Source)
	}
	if !replaced.Question.Favorite {
		t.Fatal("replacement should inherit favorite state")
	}
	var archived *Question
	for i := range replaced.State.Questions {
		if replaced.State.Questions[i].ID == original.ID {
			archived = &replaced.State.Questions[i]
			break
		}
	}
	if archived == nil || !archived.Archived || archived.ReplacedByID != replaced.Question.ID {
		t.Fatalf("original not archived correctly: %#v", archived)
	}
	if replaced.State.Stats.Archived != 1 || replaced.State.Stats.Active != 1 {
		t.Fatalf("stats after replace: %#v", replaced.State.Stats)
	}

	if _, err := service.Delete(original.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	afterDelete := service.State()
	for _, question := range afterDelete.Questions {
		if strings.Contains(question.ID, original.ID) {
			t.Fatal("deleted question still visible")
		}
		if question.ID == replaced.Question.ID && (question.Source == nil || question.Source.Question != original.Text) {
			t.Fatal("source snapshot lost after source deletion")
		}
	}
}

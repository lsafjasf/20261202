package main

import (
	"strings"
	"testing"
)

func TestBuildComparisonFindsChangesAndPropagation(t *testing.T) {
	store := seedStore()
	course := store.Courses[0]
	review := store.Reviews[0]
	from, _ := versionByID(course, review.FromVersion)
	to, _ := versionByID(course, review.ToVersion)
	comparison := buildComparison(store, course, from, to, review)

	if comparison.DirectCounts.Added != 1 || comparison.DirectCounts.Deleted != 1 {
		t.Fatalf("unexpected direct counts: %+v", comparison.DirectCounts)
	}
	if comparison.DirectCounts.Rewritten != 3 || comparison.DirectCounts.Unchanged != 2 {
		t.Fatalf("unexpected rewritten/unchanged counts: %+v", comparison.DirectCounts)
	}
	kinds := map[string]string{}
	for _, change := range comparison.Chapters {
		kinds[change.Key] = change.Kind
	}
	if kinds["ab-testing"] != "added" || kinds["legacy-report"] != "deleted" {
		t.Fatalf("added/deleted chapter missing: %+v", kinds)
	}
	if kinds["visualization"] != "propagated" || kinds["modeling"] != "propagated" {
		t.Fatalf("prerequisite propagation missing: %+v", kinds)
	}
	visualization, _ := changeByKey(comparison, "visualization")
	if len(visualization.PropagationPath) != 2 || visualization.PropagationPath[0] != "SQL 分析与数据口径" {
		t.Fatalf("unexpected propagation path: %+v", visualization.PropagationPath)
	}
}

func TestDisabledAndDeletedMaterialsHaveSubstitutes(t *testing.T) {
	store := seedStore()
	course := store.Courses[0]
	review := store.Reviews[0]
	from, _ := versionByID(course, review.FromVersion)
	to, _ := versionByID(course, review.ToVersion)
	comparison := buildComparison(store, course, from, to, review)

	issues := 0
	for _, change := range comparison.Chapters {
		for _, issue := range change.Impact.MaterialIssues {
			issues++
			if strings.TrimSpace(issue.Substitute.Title) == "" ||
				strings.TrimSpace(issue.Substitute.Summary) == "" ||
				len(issue.Substitute.Steps) == 0 {
				t.Fatalf("material %s has incomplete substitute: %+v", issue.ID, issue.Substitute)
			}
		}
	}
	if issues != 2 {
		t.Fatalf("expected 2 material issues, got %d", issues)
	}
}

func TestRetainedLearningIsReported(t *testing.T) {
	store := seedStore()
	course := store.Courses[0]
	review := store.Reviews[0]
	from, _ := versionByID(course, review.FromVersion)
	to, _ := versionByID(course, review.ToVersion)
	comparison := buildComparison(store, course, from, to, review)

	deleted, _ := changeByKey(comparison, "legacy-report")
	if len(deleted.Impact.Retained) != 2 {
		t.Fatalf("expected retained learning in two cohorts, got %+v", deleted.Impact.Retained)
	}
	if deleted.Impact.Retained[0].Learners != 1 {
		t.Fatalf("unexpected retained learner count: %+v", deleted.Impact.Retained[0])
	}
	if comparison.ImpactSummary.RetainedLearners != 8 {
		t.Fatalf("unexpected retained total: %d", comparison.ImpactSummary.RetainedLearners)
	}
}

func versionByID(course Course, id string) (Version, bool) {
	for _, version := range course.Versions {
		if version.ID == id {
			return version, true
		}
	}
	return Version{}, false
}

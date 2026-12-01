package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStorePersistsMutationAndRecalcTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := OpenStore(path, testTime)
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	after, err := store.Mutate(Mutation{Trigger: "evidence_added", Reason: "test", Actor: "周可"},
		func(st *State, now time.Time) ([]string, error) {
			return AddEvidence(st, now, "ACT-201", "评审记录已归档", "", "周可", true)
		})
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision+1 {
		t.Fatalf("revision = %d, want %d", after.Revision, before.Revision+1)
	}
	last := after.Recalcs[len(after.Recalcs)-1]
	if last.Revision != after.Revision || len(last.Affected) == 0 {
		t.Fatalf("recalc trace missing: %+v", last)
	}
	newEvent := after.Events[len(after.Events)-1]
	if newEvent.Revision != after.Revision {
		t.Fatalf("event revision = %d, want %d", newEvent.Revision, after.Revision)
	}

	reopened, err := OpenStore(path, testTime)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reopened.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Revision != after.Revision {
		t.Fatalf("persisted revision = %d, want %d", persisted.Revision, after.Revision)
	}
	action, _ := findAction(&persisted, "ACT-201")
	if len(action.Evidence) != 1 || action.Status != actionDone {
		t.Fatalf("persisted action = %+v", action)
	}
}

func TestDateSweepOnlySeedsChangedDates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	now := testTime()
	store, err := OpenStore(path, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	before, _ := store.Snapshot()
	now = now.AddDate(0, 0, 2)
	after, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision == before.Revision {
		t.Fatal("date sweep should create a revision when a deadline crosses")
	}
	last := after.Recalcs[len(after.Recalcs)-1]
	if last.Trigger != "date_sweep" {
		t.Fatalf("trigger = %s", last.Trigger)
	}
	if len(last.Seeds) == 0 || len(last.Seeds) >= len(after.Actions)+len(after.FollowUps) {
		t.Fatalf("sweep seeds should be a limited changed set, got %v", last.Seeds)
	}
}

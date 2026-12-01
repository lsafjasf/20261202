package store

import (
	"path/filepath"
	"testing"
)

func TestOpenMutateAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "todos.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	err = st.Mutate(func(d *Database) error {
		d.Tasks = []Task{{ID: "t1", Title: "demo", Status: "active"}}
		d.Groups = []DuplicateGroup{{ID: "g1", TaskIDs: []string{"t1"}, Status: StatusPending}}
		return nil
	})
	if err != nil {
		t.Fatalf("mutate: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	db := reopened.Snapshot()
	if len(db.Tasks) != 1 || db.Tasks[0].ID != "t1" {
		t.Fatalf("tasks not persisted: %+v", db.Tasks)
	}
	if len(db.Groups) != 1 || db.Groups[0].ID != "g1" {
		t.Fatalf("groups not persisted: %+v", db.Groups)
	}

	snap := reopened.Snapshot()
	snap.Tasks[0].Title = "mutated copy"
	if reopened.Snapshot().Tasks[0].Title != "demo" {
		t.Fatal("snapshot must be a deep copy")
	}
}

func TestMutateRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = st.Mutate(func(d *Database) error {
		d.Tasks = []Task{{ID: "t1", Title: "keep"}}
		return nil
	})

	err = st.Mutate(func(d *Database) error {
		d.Tasks[0].Title = "should not persist"
		return ErrNotFound
	})
	if err == nil {
		t.Fatal("expected error to propagate")
	}
	if got := st.Snapshot().Tasks[0].Title; got != "keep" {
		t.Fatalf("failed mutation must roll back, got %q", got)
	}
}

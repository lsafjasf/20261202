package store_test

import (
	"path/filepath"
	"testing"

	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/store"
)

func TestOpenMissingAndReplaceReload(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if s.HasState() {
		t.Fatal("new store should have no state")
	}

	st := &model.State{
		SchemaVersion: model.SchemaVersion,
		DataVersion:   7,
		Analyst:       "测试员",
		Audit:         []model.AuditEntry{},
	}
	if err := s.Replace(st); err != nil {
		t.Fatalf("replace: %v", err)
	}

	s2, err := store.Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if !s2.HasState() {
		t.Fatal("reopened store should have state")
	}
	var gotVersion int
	s2.Read(func(st *model.State) { gotVersion = st.DataVersion })
	if gotVersion != 7 {
		t.Fatalf("persisted dataVersion = %d", gotVersion)
	}
	if _, err := filepath.Glob(filepath.Join(dir, ".state-*.tmp")); err != nil {
		t.Fatal(err)
	}
}

func TestUpdatePersistsAndAuditSeq(t *testing.T) {
	dir := t.TempDir()
	s, _ := store.Open(dir)
	_ = s.Replace(&model.State{SchemaVersion: 1, Audit: []model.AuditEntry{}})

	err := s.Update(func(st *model.State) error {
		store.AddAudit(st, "test.action", "anomaly", "a1", "tester", "hello", nil)
		return nil
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	s2, _ := store.Open(dir)
	var n int
	var summary string
	s2.Read(func(st *model.State) {
		n = len(st.Audit)
		if n == 1 {
			summary = st.Audit[0].Summary
			if st.Audit[0].Seq != 1 {
				t.Fatalf("audit seq = %d", st.Audit[0].Seq)
			}
		}
	})
	if n != 1 || summary != "hello" {
		t.Fatalf("audit not persisted: n=%d summary=%q", n, summary)
	}
}

func TestUpdateErrorDoesNotPersist(t *testing.T) {
	dir := t.TempDir()
	s, _ := store.Open(dir)
	_ = s.Replace(&model.State{SchemaVersion: 1, DataVersion: 3})

	err := s.Update(func(st *model.State) error {
		st.DataVersion = 99
		return errBoom
	})
	if err != errBoom {
		t.Fatalf("expected boom, got %v", err)
	}
	s2, _ := store.Open(dir)
	var v int
	s2.Read(func(st *model.State) { v = st.DataVersion })
	if v != 3 {
		t.Fatalf("failed update must not persist, got version %d", v)
	}
}

var errBoom = &boomError{}

type boomError struct{}

func (*boomError) Error() string { return "boom" }

func TestModelCallsAppendAndRead(t *testing.T) {
	dir := t.TempDir()
	s, _ := store.Open(dir)
	if err := s.AppendCall(model.ModelCall{Op: "analyze", Model: model.ModelName, TokensIn: 3}); err != nil {
		t.Fatal(err)
	}
	calls := s.ModelCalls(10)
	if len(calls) != 1 || calls[0].Op != "analyze" {
		t.Fatalf("calls = %+v", calls)
	}
}

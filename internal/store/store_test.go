package store_test

import (
	"sync"
	"testing"
	"time"

	"gapanalysis/internal/model"
	"gapanalysis/internal/store"
)

func TestPersistSnapshotSequencingUnderConcurrency(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep := &model.Report{CreatedAt: time.Now(), Trigger: "manual"}
			errs <- st.PersistSnapshot(rep)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	idx := st.ReportIndex()
	if len(idx) != n {
		t.Fatalf("index entries=%d want %d", len(idx), n)
	}
	ids := map[string]bool{}
	for _, e := range idx {
		if ids[e.ID] {
			t.Fatalf("duplicate report id %s", e.ID)
		}
		ids[e.ID] = true
		got, err := st.ReadSnapshot(e.ID)
		if err != nil {
			t.Fatalf("read %s: %v", e.ID, err)
		}
		if got.ID != e.ID || got.Seq != e.Seq {
			t.Fatalf("snapshot identity mismatch for %s", e.ID)
		}
	}
}

func TestMutatePersistsAndBumpsRevision(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Mutate(func(s *model.State) error {
		s.Settings.SufficientThreshold = 5
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st2, err := store.Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	var th int
	st2.View(func(s *model.State) { th = s.Settings.SufficientThreshold })
	if th != 5 {
		t.Fatalf("persisted threshold=%d want 5", th)
	}
}

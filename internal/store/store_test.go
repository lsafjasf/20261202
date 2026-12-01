package store

import (
	"path/filepath"
	"testing"

	"scheduler/internal/scheduler"
)

func TestPersistAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	settings := scheduler.Settings{StartDay: "2026-12-07", DailyMin: 480, MaxHorizonDays: 30}

	st, err := New(path, settings)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Mutate(func(state *State) error {
		state.Tasks = append(state.Tasks, &scheduler.Task{
			ID: "t1", Title: "持久化任务", DurationMin: 90,
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := New(path, settings)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := reloaded.Snapshot()
	if len(snapshot.Tasks) != 1 || snapshot.Tasks[0].Title != "持久化任务" {
		t.Fatalf("JSON 重新加载后任务丢失: %+v", snapshot.Tasks)
	}
	if snapshot.Version != 1 {
		t.Fatalf("版本号应为 1，实际: %d", snapshot.Version)
	}
}

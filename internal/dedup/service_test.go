package dedup

import (
	"path/filepath"
	"testing"

	"duplicate-todos/internal/store"
)

func testStore(t *testing.T, tasks []store.Task) *store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.Mutate(func(d *store.Database) error {
		d.Tasks = tasks
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

func sampleTasks() []store.Task {
	return []store.Task{
		{ID: "a", Title: "支付网关合同续费", Context: "确认续费价格并完成合同签署，避免支付中断。",
			Project: "P1", Assignees: []string{"张伟"}, DueDate: "2026-12-15", Status: "active"},
		{ID: "b", Title: "支付网关服务合同续费对接", Context: "确认续费报价、走合同签署流程，保证支付不中断。",
			Project: "P2", Assignees: []string{"张伟"}, DueDate: "2026-12-15", Status: "active"},
		{ID: "c", Title: "安全审计材料整理", Context: "汇总访问控制清单和漏洞扫描整改记录后提交审计。",
			Project: "P1", Assignees: []string{"王强"}, DueDate: "2026-12-20", Status: "active"},
		{ID: "d", Title: "季度安全审计材料准备", Context: "整理访问控制清单、漏洞扫描报告和整改记录，提交外部审计团队。",
			Project: "P3", Assignees: []string{"赵敏"}, DueDate: "2026-12-28", Status: "active"},
		{ID: "e", Title: "安排年度团建", Context: "调研团建场地并统计参与人数。",
			Project: "P1", Assignees: []string{"孙洁"}, DueDate: "2026-12-30", Status: "active"},
	}
}

func TestScanGroupsAndCrossProjectRules(t *testing.T) {
	st := testStore(t, sampleTasks())
	svc := New(st)
	groups, err := svc.Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("expected 2 duplicate groups, got %d: %+v", len(groups), groups)
	}

	var blockedID, allowedID string
	for _, g := range groups {
		if g.Suggestion.CrossProject && !g.Suggestion.CanMerge {
			blockedID = g.ID
		}
		if g.Suggestion.CrossProject && g.Suggestion.CanMerge {
			allowedID = g.ID
		}
	}
	if blockedID == "" || allowedID == "" {
		t.Fatalf("expected one blocked and one allowed cross-project group, got %+v", groups)
	}

	if _, err := svc.Merge(blockedID); err == nil {
		t.Fatal("merge of incompatible cross-project group must fail")
	}

	merged, err := svc.Merge(allowedID)
	if err != nil {
		t.Fatalf("merge allowed group: %v", err)
	}
	if len(merged.MergedFrom) != 2 {
		t.Fatalf("merged task must record 2 sources, got %v", merged.MergedFrom)
	}

	db := st.Snapshot()
	if len(db.MergeRecords) != 1 {
		t.Fatalf("expected 1 merge record, got %d", len(db.MergeRecords))
	}
	for _, task := range db.Tasks {
		if (task.ID == "a" || task.ID == "b") && task.Status != "merged" {
			t.Fatalf("original task %s must be marked merged", task.ID)
		}
	}
}

func TestUndoMergeRestoresOriginals(t *testing.T) {
	st := testStore(t, sampleTasks())
	svc := New(st)
	groups, _ := svc.Scan()

	var groupID string
	for _, g := range groups {
		if g.Suggestion.CanMerge {
			groupID = g.ID
		}
	}
	merged, err := svc.Merge(groupID)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	before := st.Snapshot()
	originalCount := 0
	for _, task := range before.Tasks {
		if task.ID == "a" || task.ID == "b" {
			originalCount++
		}
	}
	if originalCount != 2 {
		t.Fatalf("expected originals a and b before undo, got %d", originalCount)
	}

	if err := svc.UndoMerge(groupID); err != nil {
		t.Fatalf("undo: %v", err)
	}

	after := st.Snapshot()
	for _, task := range after.Tasks {
		if task.ID == merged.ID {
			t.Fatal("merged task must be removed after undo")
		}
		if (task.ID == "a" || task.ID == "b") && task.Status != "active" {
			t.Fatalf("original %s must be restored to active, got %s", task.ID, task.Status)
		}
	}
	if len(after.MergeRecords) != 0 {
		t.Fatalf("merge record must be removed, got %d", len(after.MergeRecords))
	}
	for _, g := range after.Groups {
		if g.ID == groupID && g.Status != store.StatusPending {
			t.Fatalf("group must return to pending, got %s", g.Status)
		}
	}
}

func TestKeepIgnoreAndRescanRetention(t *testing.T) {
	st := testStore(t, sampleTasks())
	svc := New(st)
	groups, _ := svc.Scan()

	if err := svc.Keep(groups[0].ID); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if err := svc.Ignore(groups[1].ID); err != nil {
		t.Fatalf("ignore: %v", err)
	}

	rescanned, err := svc.Scan()
	if err != nil {
		t.Fatalf("rescan: %v", err)
	}
	statuses := map[string]string{}
	for _, g := range rescanned {
		statuses[fingerprint(g.TaskIDs)] = g.Status
	}
	want := map[string]string{
		fingerprint(groups[0].TaskIDs): store.StatusKept,
		fingerprint(groups[1].TaskIDs): store.StatusIgnored,
	}
	for fp, expected := range want {
		if got := statuses[fp]; got != expected {
			t.Fatalf("group %s after rescan = %s, want %s", fp, got, expected)
		}
	}

	var keptID string
	for _, g := range rescanned {
		if g.Status == store.StatusKept {
			keptID = g.ID
		}
	}
	if err := svc.Reset(keptID); err != nil {
		t.Fatalf("reset: %v", err)
	}
	for _, g := range st.Snapshot().Groups {
		if g.ID == keptID && g.Status != store.StatusPending {
			t.Fatalf("reset failed, status = %s", g.Status)
		}
	}
}

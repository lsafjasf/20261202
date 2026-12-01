package service

import (
	"testing"

	"matchapp/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st := store.New(t.TempDir())
	if err := st.Load(); err != nil {
		t.Fatalf("加载种子数据失败: %v", err)
	}
	return New(st)
}

func TestRecalculateNeverOverwritesManualRejection(t *testing.T) {
	svc := newTestService(t)

	view, err := svc.CreateMatch("c-chen-lin", "j-frontend")
	if err != nil {
		t.Fatalf("首次匹配失败: %v", err)
	}
	snaps := len(view.Snapshots)

	view, err = svc.SaveManual("c-chen-lin", "j-frontend", "not_fit", "人工否决", "面试官")
	if err != nil {
		t.Fatalf("保存人工结论失败: %v", err)
	}

	view, err = svc.Recalculate("c-chen-lin", "j-frontend",
		map[string]int{"React": 10, "TypeScript": 10, "性能优化": 10, "Node.js": 10, "AWS": 60})
	if err != nil {
		t.Fatalf("重算失败: %v", err)
	}
	if len(view.Snapshots) != snaps+1 {
		t.Fatalf("重算应只追加 1 个快照: %d -> %d", snaps, len(view.Snapshots))
	}
	if view.Manual == nil || view.Manual.Decision != "not_fit" || view.Manual.By != "面试官" {
		t.Fatalf("人工否定结论被重算改动: %+v", view.Manual)
	}
	if !view.Latest.ManualLocked {
		t.Fatal("新快照应标记人工锁定")
	}
}

func TestBumpJobVersionAppendsSnapshotAndKeepsHistory(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.CreateMatch("c-chen-lin", "j-frontend"); err != nil {
		t.Fatalf("首次匹配失败: %v", err)
	}

	job, err := svc.BumpJobVersion("j-frontend", "v2",
		[]store.SkillRequirement{{Name: "AWS", Weight: 100, MustHave: true}})
	if err != nil {
		t.Fatalf("岗位升级失败: %v", err)
	}
	if job.Version != 2 || len(job.History) != 1 {
		t.Fatalf("版本归档错误: %+v", job)
	}

	view, err := svc.GetView("c-chen-lin", "j-frontend")
	if err != nil {
		t.Fatalf("读取线程失败: %v", err)
	}
	last := view.Latest
	if last.Reason != "job_version_change" || last.JobVersion != 2 {
		t.Fatalf("未生成版本变更快照: %+v", last)
	}
	if len(view.Comparisons) == 0 {
		t.Fatal("应生成旧/新评分对比")
	}
}

func TestCrossJobConflictDetected(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.CreateMatch("c-chen-lin", "j-frontend"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMatch("c-chen-lin", "j-backend"); err != nil {
		t.Fatal(err)
	}
	views := svc.MatchViews()
	conflicts := 0
	for _, v := range views {
		if v.CandidateID != "c-chen-lin" {
			continue
		}
		conflicts += len(v.Conflicts)
	}
	if conflicts < 2 {
		t.Fatalf("两个岗位线程应互相标注冲突，实际 %d", conflicts)
	}
}

func TestInvalidDecisionRejected(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.CreateMatch("c-chen-lin", "j-frontend"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveManual("c-chen-lin", "j-frontend", "maybe", "", "x"); err == nil {
		t.Fatal("非法人工结论应被拒绝")
	}
}

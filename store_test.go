package main

import "testing"

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(t.TempDir() + "/store.json")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestExtractKeepsProposerAndStance(t *testing.T) {
	r := MockExtract("存储", "会", "选项A：日记\n张三：我支持方案A\n王五：反对，会丢数据\n决定：采用A\n行动：补测试 @王五 截止:2026-12-10")
	if len(r.Options) != 1 || r.Decision != "采用A" || len(r.Actions) != 1 {
		t.Fatalf("extract incomplete: %+v", r)
	}
	if r.Viewpoints[0].Proposer != "张三" || r.Viewpoints[0].Stance != StanceSupport {
		t.Fatalf("support viewpoint wrong: %+v", r.Viewpoints[0])
	}
	if r.Viewpoints[1].Proposer != "王五" || r.Viewpoints[1].Stance != StanceOppose {
		t.Fatalf("dissent viewpoint wrong: %+v", r.Viewpoints[1])
	}
	if r.Actions[0].Owner != "王五" || r.Actions[0].Due != "2026-12-10" {
		t.Fatalf("action wrong: %+v", r.Actions[0])
	}
}

func TestRevisePreservesDissentAcrossVersions(t *testing.T) {
	s := newStore(t)
	v1, err := s.Create(&Record{
		Topic: "存储", Decision: "方案A",
		Viewpoints: []Viewpoint{{Proposer: "王五", Stance: StanceOppose, Content: "反对"}},
	}, "小李")
	if err != nil {
		t.Fatal(err)
	}
	// 修订 时客户端未携带旧观点，服务端必须继承，异议不丢失。
	v2, err := s.Revise(v1.ID, &Record{Decision: "方案B"}, "小李", "复盘修订")
	if err != nil {
		t.Fatal(err)
	}
	if v2.Version != 2 || v2.ParentID != v1.ID {
		t.Fatalf("version chain wrong: %+v", v2)
	}
	if len(v2.Viewpoints) != 1 || v2.Viewpoints[0].Proposer != "王五" {
		t.Fatalf("dissent lost in revise: %+v", v2.Viewpoints)
	}
	old, _ := s.Get(v1.ID)
	if old.Status != StatusSuperseded {
		t.Fatalf("old version not superseded: %s", old.Status)
	}
	if _, err := s.Update(v1.ID, &Record{}, "x", ""); err == nil {
		t.Fatal("superseded record must reject in-place edit")
	}
}

func TestMergedKeepsAllVersionsAndDissents(t *testing.T) {
	s := newStore(t)
	v1, _ := s.Create(&Record{
		Topic: "存储", Decision: "A",
		Viewpoints: []Viewpoint{{Proposer: "王五", Stance: StanceOppose, Content: "反对A"}},
	}, "u")
	if _, err := s.Revise(v1.ID, &Record{
		Decision: "B",
		Viewpoints: []Viewpoint{
			{Proposer: "王五", Stance: StanceOppose, Content: "反对A"}, // 重复，应去重
			{Proposer: "赵六", Stance: StanceOppose, Content: "反对B"},
		},
	}, "u", "修订"); err != nil {
		t.Fatal(err)
	}
	m, err := s.Merged("存储")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Versions) != 2 || m.Versions[0].Version != 1 {
		t.Fatalf("version history wrong: %+v", m.Versions)
	}
	if len(m.Viewpoints) != 2 || len(m.Dissents) != 2 {
		t.Fatalf("merged viewpoints wrong: %+v", m.Viewpoints)
	}
}

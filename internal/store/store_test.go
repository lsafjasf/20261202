package store

import (
	"errors"
	"path/filepath"
	"testing"

	"triage/internal/model"
	"triage/internal/seed"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	cls := model.NewMockClassifier()
	st, err := New(filepath.Join(t.TempDir(), "data.json"), cls.Classify)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return st
}

func submitN(t *testing.T, st *Store, n int) []string {
	t.Helper()
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		r, err := st.Submit("登录接口报错故障", "页面无法访问，接口超时，需要排查", "申请人")
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}
		ids = append(ids, r.ID)
	}
	return ids
}

// 多人同时分流：队列容量为 1 时，只有一个请求能原子占用成功。
func TestConcurrentTriageAtomicCapacity(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.SetCapacity("tech", "测试", 1); err != nil {
		t.Fatal(err)
	}
	ids := submitN(t, st, 8)

	errs := make(chan error, len(ids))
	for i, id := range ids {
		go func(i int, id string) {
			_, err := st.Confirm(id, "处理人-"+string(rune('A'+i)))
			errs <- err
		}(i, id)
	}
	ok, full := 0, 0
	for range ids {
		err := <-errs
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrQueueFull):
			full++
		case errors.Is(err, ErrLocked):
			// 同一请求不会并发，但不同处理人互不影响；锁定错误不计入容量结果
		default:
			t.Fatalf("意外错误: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("期望恰好 1 个请求占用队列，实际 %d（满员拒绝 %d）", ok, full)
	}
	if full != len(ids)-1 {
		t.Fatalf("期望 %d 个满员拒绝，实际 %d", len(ids)-1, full)
	}
	views := st.Teams()
	for _, v := range views {
		if v.ID == "tech" && v.Used != 1 {
			t.Fatalf("tech 实际占用 %d", v.Used)
		}
	}
}

// 同一请求被两人分流时，后到者拿到锁冲突，不能覆盖前者。
func TestLockConflict(t *testing.T) {
	st := newTestStore(t)
	ids := submitN(t, st, 1)
	id := ids[0]
	if _, err := st.AcquireLock(id, "甲"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AcquireLock(id, "乙"); !errors.Is(err, ErrLocked) {
		t.Fatalf("期望 ErrLocked，实际 %v", err)
	}
	r, err := st.Confirm(id, "甲")
	if err != nil {
		t.Fatalf("持锁人应可操作: %v", err)
	}
	if r.TeamID != "tech" {
		t.Fatalf("应进入 tech，实际 %s", r.TeamID)
	}
}

// 补充信息导致分类变化：原子迁移、保留原负责人，改派历史可追溯。
func TestSupplementReclassifyKeepsOwnerAndMaterials(t *testing.T) {
	st := newTestStore(t)
	r, err := st.Submit("登录接口报错", "接口超时无法访问", "申请人")
	if err != nil {
		t.Fatal(err)
	}
	r, err = st.Confirm(r.ID, "甲")
	if err != nil {
		t.Fatal(err)
	}
	if r.TeamID != "tech" || r.Owner == "" {
		t.Fatalf("初始分流异常 team=%s owner=%s", r.TeamID, r.Owner)
	}
	originalOwner := r.Owner

	// 补充财务类信息，模型应改判到 billing。
	updated, sug, err := st.Supplement(r.ID, "甲", "补充发票与退款说明", "这张发票金额有误，要求退款并重新对账")
	if err != nil {
		t.Fatal(err)
	}
	if sug.TeamID != "billing" {
		t.Fatalf("期望重分类到 billing，实际 %s", sug.TeamID)
	}
	if updated.TeamID != "billing" {
		t.Fatalf("期望队列迁移到 billing，实际 %s", updated.TeamID)
	}
	if updated.Owner != originalOwner {
		t.Fatalf("重分类后负责人丢失：原 %s 现 %s", originalOwner, updated.Owner)
	}
	if len(updated.Materials) != 1 {
		t.Fatalf("补充材料应保留，实际 %d 条", len(updated.Materials))
	}
	found := false
	for _, h := range updated.History {
		if h.Action == "reclassify" && h.FromTeam == "tech" && h.ToTeam == "billing" {
			found = true
		}
	}
	if !found {
		t.Fatal("缺少 reclassify 改派历史")
	}
}

// 分类回退：恢复原队列，负责人与全部材料不丢失。
func TestRollbackPreservesOwnerAndMaterials(t *testing.T) {
	st := newTestStore(t)
	r, _ := st.Submit("登录接口报错", "接口超时无法访问", "申请人")
	r, _ = st.Confirm(r.ID, "甲")
	owner := r.Owner
	updated, _, err := st.Supplement(r.ID, "甲", "发票问题", "发票金额有误需要退款对账")
	if err != nil {
		t.Fatal(err)
	}
	if updated.TeamID != "billing" {
		t.Fatalf("前置条件：应已迁移 billing，实际 %s", updated.TeamID)
	}

	rb, err := st.Rollback(r.ID, "甲", "误判回退")
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rb.TeamID != "tech" {
		t.Fatalf("回退后应恢复 tech，实际 %s", rb.TeamID)
	}
	if rb.Owner != owner {
		t.Fatalf("回退丢失负责人：原 %s 现 %s", owner, rb.Owner)
	}
	if len(rb.Materials) != 1 {
		t.Fatalf("回退丢失材料，剩余 %d 条", len(rb.Materials))
	}
	if rb.Status != model.StatusTriaged {
		t.Fatalf("回退后状态应为 triaged，实际 %s", rb.Status)
	}
}

// 目标队列满时，重分类被阻断但材料与原负责人保留。
func TestReclassifyBlockedWhenFull(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.SetCapacity("billing", "测试", 0); err != nil {
		t.Fatal(err)
	}
	r, _ := st.Submit("登录接口报错", "接口超时无法访问", "申请人")
	r, _ = st.Confirm(r.ID, "甲")
	updated, _, err := st.Supplement(r.ID, "甲", "发票问题", "发票金额有误需要退款对账")
	if err != nil {
		t.Fatal(err)
	}
	if updated.TeamID != "tech" {
		t.Fatalf("容量不足应保留原队列 tech，实际 %s", updated.TeamID)
	}
	if len(updated.Materials) != 1 || updated.Owner == "" {
		t.Fatal("阻断迁移时材料或负责人丢失")
	}
}

// 容量调整后实时反映可用席位。
func TestCapacityChangeReflectsUsage(t *testing.T) {
	st := newTestStore(t)
	team, err := st.SetCapacity("tech", "测试", 5)
	if err != nil {
		t.Fatal(err)
	}
	if team.Capacity != 5 {
		t.Fatalf("容量未更新: %d", team.Capacity)
	}
	views := st.Teams()
	for _, v := range views {
		if v.ID == "tech" && v.Available != 5 {
			t.Fatalf("可用席位应为 5，实际 %d", v.Available)
		}
	}
}

func TestSearchByKeywordAndStatus(t *testing.T) {
	st := newTestStore(t)
	r, _ := st.Submit("VPN 连不上", "网络环境权限配置问题", "钱七")
	if r.Suggested.TeamID != "ops" {
		t.Fatalf("应建议 ops，实际 %s", r.Suggested.TeamID)
	}
	got := st.Search(SearchFilter{Keyword: "VPN"})
	if len(got) != 1 || got[0].ID != r.ID {
		t.Fatalf("关键词搜索结果异常: %+v", got)
	}
	got = st.Search(SearchFilter{Status: model.StatusConfirmed})
	if len(got) != 0 {
		t.Fatalf("不应有已确认请求，实际 %d", len(got))
	}
}

func TestSeedDataShape(t *testing.T) {
	teams := seed.Teams()
	if len(teams) < 3 {
		t.Fatalf("初始队列过少: %d", len(teams))
	}
	for _, tm := range teams {
		if tm.ID == "" || tm.Capacity <= 0 || len(tm.Materials) == 0 {
			t.Fatalf("队列数据不完整: %+v", tm)
		}
	}
}

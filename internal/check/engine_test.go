package check

import (
	"testing"

	"hypocheck/internal/model"
)

func fptr(x float64) *float64 { return &x }

func seedForTest() *model.State {
	st := model.SeedState()
	return st
}

// TestLockedHypothesisNotOverwritten 验证人工锁定假设不会被重算覆盖，
// 且上游变化会挂起并向下游传播失效。
func TestLockedHypothesisNotOverwritten(t *testing.T) {
	engine := New()
	st := seedForTest()
	first := engine.Run(st)
	if first.ErrorCount == 0 {
		t.Fatalf("种子数据应包含冲突问题")
	}

	for i := range st.Hypotheses {
		if st.Hypotheses[i].Key == "unit_price" {
			st.Hypotheses[i].Value = fptr(95)
		}
	}
	report := engine.Run(st)

	var revenue model.Hypothesis
	for _, h := range report.Hypotheses {
		if h.Key == "revenue" {
			revenue = h
		}
	}
	if !revenue.Locked {
		t.Fatalf("revenue 应保持锁定")
	}
	if revenue.Value == nil || *revenue.Value != 18.6 {
		t.Fatalf("锁定假设被重算覆盖，得到 %v", revenue.Value)
	}
	if !revenue.PendingRecompute {
		t.Fatalf("锁定假设应挂起重算")
	}
	found := false
	for _, key := range report.SkippedLock {
		if key == "revenue" {
			found = true
		}
	}
	if !found {
		t.Fatalf("revenue 应出现在跳过列表 %v", report.SkippedLock)
	}
}

// TestUnlockTriggersRecompute 验证解锁后的下一次检查自动补算。
func TestUnlockTriggersRecompute(t *testing.T) {
	engine := New()
	st := seedForTest()
	engine.Run(st)

	for i := range st.Hypotheses {
		switch st.Hypotheses[i].Key {
		case "unit_price":
			st.Hypotheses[i].Value = fptr(95)
		case "revenue":
			st.Hypotheses[i].Locked = false
			st.Hypotheses[i].PendingRecompute = true
		}
	}
	report := engine.Run(st)
	var revenue *float64
	for i := range report.Hypotheses {
		if report.Hypotheses[i].Key == "revenue" {
			revenue = report.Hypotheses[i].Value
		}
	}
	if revenue == nil || *revenue != 1.38 {
		t.Fatalf("解锁后应重算为 1.38，得到 %v", revenue)
	}
}

// TestCascadePropagation 验证多级依赖的级联重算。
func TestCascadePropagation(t *testing.T) {
	engine := New()
	st := seedForTest()
	engine.Run(st)

	for i := range st.Hypotheses {
		if st.Hypotheses[i].Key == "gdp_growth" {
			st.Hypotheses[i].Value = fptr(6.0)
		}
	}
	report := engine.Run(st)
	values := map[string]float64{}
	for _, h := range report.Hypotheses {
		if h.Value != nil {
			values[h.Key] = *h.Value
		}
	}
	if values["market_size"] != 104.94 {
		t.Fatalf("market_size 级联重算错误: %v", values["market_size"])
	}
	if values["market_share"] == 0 {
		t.Fatalf("market_share 应随下游级联更新")
	}
}

// TestMissingAndDeviation 验证缺失与偏离历史检查。
func TestMissingAndDeviation(t *testing.T) {
	engine := New()
	st := seedForTest()
	report := engine.Run(st)

	kinds := map[model.Kind]bool{}
	for _, issue := range report.Issues {
		kinds[issue.Kind] = true
	}
	if !kinds[model.KindMissing] || !kinds[model.KindConflict] || !kinds[model.KindDeviation] {
		t.Fatalf("应同时出现缺失/冲突/偏离问题，实际 %v", kinds)
	}
}

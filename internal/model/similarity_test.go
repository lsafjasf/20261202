package model

import (
	"math"
	"testing"
)

func TestTokensMixedScripts(t *testing.T) {
	got := tokens("Fix login page 登录页面 bug")
	wantSubs := []string{"fix", "login", "page", "b:login_page", "u:登", "u:录", "b:登录", "bug"}
	set := map[string]bool{}
	for _, tok := range got {
		set[tok] = true
	}
	for _, w := range wantSubs {
		if !set[w] {
			t.Fatalf("token %q missing from %v", w, got)
		}
	}
}

func TestJaccard(t *testing.T) {
	a := map[string]bool{"x": true, "y": true}
	b := map[string]bool{"y": true, "z": true}
	if got := Jaccard(a, b); math.Abs(got-1.0/3.0) > 1e-9 {
		t.Fatalf("Jaccard = %v, want 1/3", got)
	}
	if Jaccard(map[string]bool{}, b) != 0 {
		t.Fatal("empty set Jaccard must be 0")
	}
}

func TestScoreDuplicatePairs(t *testing.T) {
	duplicates := [][4]string{
		{"续费支付网关服务合同", "当前支付网关授权即将到期，需要和供应商确认续费价格并完成合同签署。",
			"支付网关合同续费对接", "支付网关服务授权下个月到期，需联系供应商确认续费报价、走合同签署流程。"},
		{"更新官网博客发布流程文档", "把新的内容审核与排版规范补充到博客发布流程文档。",
			"博客发布流程文档更新", "更新官网博客发布流程文档，加入最新的内容审核与排版规范。"},
		{"Fix login page mobile layout bug", "The login button overflows on small screens.",
			"Login page layout bug on mobile devices", "On mobile viewports the login button is cut off."},
		{"准备季度安全审计材料", "整理访问控制清单、漏洞扫描报告和整改记录。",
			"安全审计材料整理与提交", "汇总访问控制清单和漏洞扫描整改记录，作为季度安全审计材料提交。"},
	}
	for i, p := range duplicates {
		_, _, total := Score(p[0], p[1], p[2], p[3])
		if !IsDuplicate(total) {
			t.Errorf("duplicate pair %d score %.3f below threshold %.2f", i+1, total, MatchThreshold)
		}
	}
}

func TestScoreUnrelatedPairs(t *testing.T) {
	unrelated := [][4]string{
		{"安排团队年度团建活动", "调研两个团建场地并统计参与人数。",
			"升级 CI 构建节点到新版运行时", "在灰度节点验证新版运行时的构建兼容性。"},
		{"续费支付网关服务合同", "当前支付网关授权即将到期。",
			"准备季度安全审计材料", "整理访问控制清单、漏洞扫描报告。"},
		{"更新官网博客发布流程文档", "把新的内容审核规范补充到文档。",
			"Fix login page mobile layout bug", "The login button overflows on small screens."},
	}
	for i, p := range unrelated {
		_, _, total := Score(p[0], p[1], p[2], p[3])
		if IsDuplicate(total) {
			t.Errorf("unrelated pair %d score %.3f above threshold %.2f", i+1, total, MatchThreshold)
		}
	}
}

func TestSharedKeywords(t *testing.T) {
	keys := SharedKeywords("支付网关合同续费", "支付网关合同签署", 5)
	if len(keys) == 0 {
		t.Fatal("expected shared keywords")
	}
	found := false
	for _, k := range keys {
		if k == "支付" || k == "合同" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected core keyword in %v", keys)
	}
}

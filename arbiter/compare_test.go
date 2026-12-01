package main

import "testing"

func TestParseClaims(t *testing.T) {
	raw := "【helios 2.4.1 第 1 轮响应】\n摘要：测试摘要\n\n事实清单：\n" +
		"- TS-01 | 当前温度 | 38.2 摄氏度\n- TS-01 | 告警状态 | 告警中\n\n陈述：\n正文\n"
	claims := parseClaims(raw, RolePrimary)
	if len(claims) != 2 {
		t.Fatalf("期望解析出 2 条主张，实际 %d", len(claims))
	}
	if claims[0].Subject != "TS-01" || claims[0].Predicate != "当前温度" || claims[0].Object != "38.2 摄氏度" {
		t.Fatalf("首条主张解析错误: %+v", claims[0])
	}
	if claims[1].Source != RolePrimary || claims[1].ID != "primary-c2" {
		t.Fatalf("来源或 ID 标记错误: %+v", claims[1])
	}
	if got := parseSummary(raw); got != "测试摘要" {
		t.Fatalf("摘要解析错误: %q", got)
	}
}

func TestCompareResponses(t *testing.T) {
	primary := &ModelResponse{Claims: []FactClaim{
		{ID: "p1", Subject: "TS-01", Predicate: "阈值", Object: "35 摄氏度", Source: RolePrimary},
		{ID: "p2", Subject: "TS-01", Predicate: "温度", Object: "38.2", Source: RolePrimary},
		{ID: "p3", Subject: "TS-01", Predicate: "来源", Object: "网关A", Source: RolePrimary},
	}}
	backup := &ModelResponse{Claims: []FactClaim{
		{ID: "b1", Subject: "TS-01", Predicate: "阈值", Object: "35 摄氏度", Source: RoleBackup},
		{ID: "b2", Subject: "TS-01", Predicate: "温度", Object: "36.6", Source: RoleBackup},
		{ID: "b3", Subject: "TS-01", Predicate: "备注", Object: "仅备用方提供", Source: RoleBackup},
	}}

	entries := compareResponses(primary, backup, nil)
	if len(entries) != 4 {
		t.Fatalf("期望 4 条比对条目，实际 %d", len(entries))
	}

	byKey := map[string]ComparisonEntry{}
	for _, e := range entries {
		byKey[e.Key] = e
	}
	if byKey["ts-01|阈值"].Status != ClaimAgree {
		t.Fatal("等值主张应标记为 agree")
	}
	if byKey["ts-01|温度"].Status != ClaimConflict {
		t.Fatal("不同结论应标记为 conflict")
	}
	for _, k := range []string{"ts-01|来源", "ts-01|备注"} {
		if byKey[k].Status != ClaimMissing {
			t.Fatalf("单方主张 %s 应标记为 missing", k)
		}
	}

	agree, conflict, missing := summarizeCounts(entries)
	if agree != 1 || conflict != 1 || missing != 2 {
		t.Fatalf("计数错误: agree=%d conflict=%d missing=%d", agree, conflict, missing)
	}
}

func TestCompareRetainsAdoption(t *testing.T) {
	previous := []ComparisonEntry{{
		Key: "ts-01|温度", Subject: "TS-01", Predicate: "温度",
		Status: ClaimConflict, Adopted: RoleBackup,
	}}
	primary := &ModelResponse{Claims: []FactClaim{
		{Subject: "TS-01", Predicate: "温度", Object: "36.6", Source: RolePrimary},
	}}
	backup := &ModelResponse{Claims: []FactClaim{
		{Subject: "TS-01", Predicate: "温度", Object: "36.6", Source: RoleBackup},
	}}
	entries := compareResponses(primary, backup, previous)
	if entries[0].Status != ClaimAgree {
		t.Fatal("重答后结论一致应转为 agree")
	}
	if entries[0].Adopted != RoleBackup {
		t.Fatal("重答后应保留既有采纳选择")
	}
}

func TestMockScenarioRounds(t *testing.T) {
	sc := pickScenario("temperature")
	first := callMockModel(sc, RolePrimary, 1)
	second := callMockModel(sc, RolePrimary, 2)
	if first.Claims[0].Object == second.Claims[0].Object {
		t.Fatal("温度场景第二轮应给出修正后的读数")
	}
	if second.Round != 2 || second.CostUSD <= 0 || second.TokensIn <= 0 {
		t.Fatalf("第二轮响应元数据异常: %+v", second)
	}
	if len(parseClaims(second.RawText, RolePrimary)) != len(second.Claims) {
		t.Fatal("原文解析主张数应与 Schema 主张数一致")
	}
}

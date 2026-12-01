package main

import (
	"fmt"
	"strings"
	"time"
)

// parseClaims 从模型原文的“事实清单”区块抽取事实主张，
// 使两个模型的输出都被归一到同一个 Schema 后再做比对。
func parseClaims(raw string, source Role) []FactClaim {
	var claims []FactClaim
	inBlock := false
	idx := 0
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "事实清单：" {
			inBlock = true
			continue
		}
		if inBlock {
			if trimmed == "" {
				break
			}
			if !strings.HasPrefix(trimmed, "- ") {
				break
			}
			parts := strings.Split(strings.TrimPrefix(trimmed, "- "), "|")
			if len(parts) != 3 {
				continue
			}
			idx++
			claims = append(claims, FactClaim{
				ID:        fmt.Sprintf("%s-c%d", source, idx),
				Subject:   strings.TrimSpace(parts[0]),
				Predicate: strings.TrimSpace(parts[1]),
				Object:    strings.TrimSpace(parts[2]),
				Source:    source,
			})
		}
	}
	return claims
}

// parseSummary 提取原文中的摘要行。
func parseSummary(raw string) string {
	const prefix = "摘要："
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

// estimateTokens 是本地 mock 的粗略 token 估算，仅用于演示成本核算。
func estimateTokens(text string) int {
	n := len([]rune(text))
	if n < 8 {
		return n
	}
	return n/2 + 4
}

// callMockModel 模拟一次模型调用：生成原文，再按统一 Schema 解析并计算成本。
func callMockModel(sc scenario, role Role, round int) ModelResponse {
	info := modelCatalog[role]
	turn := turnFor(roleTurns(sc, role), round)
	raw := renderRawText(turn, info, round)

	tokensIn := estimateTokens(sc.Prompt) + 16*round
	tokensOut := estimateTokens(raw)
	cost := float64(tokensIn)/1000*info.InRate + float64(tokensOut)/1000*info.OutRate

	return ModelResponse{
		Round:      round,
		Role:       role,
		Model:      info.Model,
		Version:    info.Version,
		RawText:    raw,
		Summary:    parseSummary(raw),
		Claims:     parseClaims(raw, role),
		TokensIn:   tokensIn,
		TokensOut:  tokensOut,
		CostUSD:    roundCost(cost),
		LatencyMS:  int64(120 + round*37 + len(role)*55),
		AnsweredAt: time.Now().UTC(),
	}
}

func roleTurns(sc scenario, role Role) []mockTurn {
	if role == RolePrimary {
		return sc.Primary
	}
	return sc.Backup
}

func roundCost(v float64) float64 {
	return float64(int(v*1e6+0.5)) / 1e6
}

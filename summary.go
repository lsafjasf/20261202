package main

import (
	"fmt"
	"sort"
	"time"
)

type SummaryConfig struct {
	RequiredSamples int
	ModelDecisions  int
	DimensionVotes  int
}

func defaultSummaryConfig() SummaryConfig {
	return SummaryConfig{
		RequiredSamples: 12,
		ModelDecisions:  3,
		DimensionVotes:  8,
	}
}

func BuildSummary(library *Library, store *Store, config SummaryConfig) Summary {
	latest := store.Latest()
	retained := store.RetainedCount()
	summary := Summary{
		SampleSize:     len(latest),
		RetainedTotal:  retained,
		Deduplicated:   max(0, retained-len(latest)),
		DatasetVersion: library.DatasetVersion(),
		GeneratedAt:    time.Now().UTC(),
		Threshold: SummaryThreshold{
			TotalSamples:    config.RequiredSamples,
			ModelDecisions:  config.ModelDecisions,
			DimensionVotes:  config.DimensionVotes,
			RequiredSamples: config.RequiredSamples,
		},
	}

	models := make(map[string]*ModelSummary)
	dimensionA := make(map[string]int)
	dimensionB := make(map[string]int)
	dimensionTie := make(map[string]int)
	dimensionModelWins := make(map[string]map[string]int)
	for _, key := range dimensionOrder {
		dimensionModelWins[key] = make(map[string]int)
	}

	modelFor := func(responseID string) string {
		model, ok := library.ResponseModel(responseID)
		if !ok {
			return "未知方案"
		}
		return model.Alias
	}
	ensureModel := func(alias string) *ModelSummary {
		if models[alias] == nil {
			models[alias] = &ModelSummary{
				Alias:         alias,
				Status:        "insufficient",
				DimensionWins: make(map[string]int),
			}
			for _, key := range dimensionOrder {
				models[alias].DimensionWins[key] = 0
			}
		}
		return models[alias]
	}

	for _, eval := range latest {
		leftAlias := modelFor(eval.LeftResponseID)
		rightAlias := modelFor(eval.RightResponseID)
		left := ensureModel(leftAlias)
		right := ensureModel(rightAlias)
		left.Decisions++
		right.Decisions++

		switch eval.Preference {
		case SideA:
			left.Wins++
			right.Losses++
		case SideB:
			right.Wins++
			left.Losses++
		default:
			left.Ties++
			right.Ties++
		}
		for _, key := range dimensionOrder {
			switch eval.Dimensions[key] {
			case SideA:
				dimensionA[key]++
				dimensionModelWins[key][leftAlias]++
			case SideB:
				dimensionB[key]++
				dimensionModelWins[key][rightAlias]++
			case SideTie, SideSkip:
				dimensionTie[key]++
			}
		}
	}

	totalSufficient := summary.SampleSize >= config.RequiredSamples
	if totalSufficient {
		summary.Status = "ready"
	} else {
		summary.Status = "insufficient"
	}

	for _, model := range models {
		if totalSufficient && model.Decisions >= config.ModelDecisions {
			model.Status = "sufficient"
			rate := float64(model.Wins) / float64(model.Decisions)
			model.WinRate = &rate
		}
	}
	summary.Models = make([]ModelSummary, 0, len(models))
	for _, model := range models {
		summary.Models = append(summary.Models, *model)
	}
	sort.Slice(summary.Models, func(i, j int) bool {
		left, right := summary.Models[i], summary.Models[j]
		if summary.Status == "ready" && left.WinRate != nil && right.WinRate != nil && *left.WinRate != *right.WinRate {
			return *left.WinRate > *right.WinRate
		}
		return left.Alias < right.Alias
	})

	if summary.Status == "ready" {
		summary.Leader = chooseLeader(summary.Models)
		if summary.Leader == nil {
			summary.Status = "inconclusive"
			summary.Conclusion = fmt.Sprintf(
				"有效样本已达到 %d 条，但匿名方案之间尚未形成明确领先。",
				summary.SampleSize,
			)
		} else {
			summary.Conclusion = fmt.Sprintf(
				"%s 在 %d 条去重样本中领先，胜率 %.0f%%；来源保持隐藏。",
				summary.Leader.Alias,
				summary.SampleSize,
				*summary.Leader.WinRate*100,
			)
		}
	} else {
		summary.Conclusion = fmt.Sprintf(
			"样本不足（%d/%d 条有效判断），暂不产生胜负结论。",
			summary.SampleSize,
			config.RequiredSamples,
		)
	}

	sortedKeys := append([]string(nil), dimensionOrder...)
	for _, key := range sortedKeys {
		decided := dimensionA[key] + dimensionB[key]
		dim := DimensionSummary{
			Key:       key,
			Label:     dimensionMeta[key].Label,
			Decisions: decided,
			AReplies:  dimensionA[key],
			BReplies:  dimensionB[key],
			Ties:      dimensionTie[key],
		}
		if !totalSufficient || decided < config.DimensionVotes {
			dim.Status = "insufficient"
		} else {
			dim.Status = "ready"
			leader, rate := dimensionLeader(dimensionModelWins[key], models, config.ModelDecisions)
			if leader == "" {
				dim.Status = "inconclusive"
			} else {
				dim.Leader = leader
				dim.LeaderRate = &rate
			}
		}
		summary.Dimensions = append(summary.Dimensions, dim)
	}
	return summary
}

func chooseLeader(models []ModelSummary) *ModelSummary {
	eligible := make([]ModelSummary, 0, len(models))
	for _, model := range models {
		if model.Status == "sufficient" && model.WinRate != nil {
			eligible = append(eligible, model)
		}
	}
	if len(eligible) < 2 {
		return nil
	}
	sort.Slice(eligible, func(i, j int) bool {
		if *eligible[i].WinRate != *eligible[j].WinRate {
			return *eligible[i].WinRate > *eligible[j].WinRate
		}
		return eligible[i].Decisions > eligible[j].Decisions
	})
	if *eligible[0].WinRate == *eligible[1].WinRate {
		return nil
	}
	leader := eligible[0]
	return &leader
}

func dimensionLeader(wins map[string]int, models map[string]*ModelSummary, minDecisions int) (string, float64) {
	type candidate struct {
		alias string
		rate  float64
		wins  int
	}
	candidates := make([]candidate, 0, len(models))
	for alias, model := range models {
		if model.Decisions < minDecisions {
			continue
		}
		candidates = append(candidates, candidate{
			alias: alias,
			rate:  float64(wins[alias]) / float64(model.Decisions),
			wins:  wins[alias],
		})
	}
	if len(candidates) < 2 {
		return "", 0
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rate != candidates[j].rate {
			return candidates[i].rate > candidates[j].rate
		}
		return candidates[i].wins > candidates[j].wins
	})
	if candidates[0].rate == candidates[1].rate {
		return "", 0
	}
	return candidates[0].alias, candidates[0].rate
}

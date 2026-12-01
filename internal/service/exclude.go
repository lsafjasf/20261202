package service

import (
	"fmt"
	"time"

	"metriccaliber/internal/analyzer"
	"metriccaliber/internal/model"
	"metriccaliber/internal/store"
)

// ExcludeRequest 将某条变化或某个受影响产物标记为误报。
type ExcludeRequest struct {
	ChangeID string `json:"changeId"`
	// Target 为 field 时按 Field 定位字段 diff；为 impact 时按 AssetID 定位受影响产物。
	Target  string `json:"target"`
	Key     string `json:"key"`
	Exclude bool   `json:"exclude"`
	Reason  string `json:"reason"`
}

// Exclude 处理误报排除/恢复，并重新计算补数时间段与 mock 解释。
func (s *Service) Exclude(req ExcludeRequest) (*model.Change, error) {
	change, err := s.db.GetChange(req.ChangeID)
	if err != nil {
		return nil, err
	}
	if change.Status != model.StatusAnalyzing {
		return nil, fmt.Errorf("变更单已确认，不能再调整误报标记")
	}
	switch req.Target {
	case "field":
		matched := false
		for i := range change.Diffs {
			if change.Diffs[i].Field == req.Key {
				change.Diffs[i].Excluded = req.Exclude
				change.Diffs[i].ExcludeReason = ""
				if req.Exclude {
					change.Diffs[i].ExcludeReason = req.Reason
				}
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("未找到字段 %s", req.Key)
		}
	case "impact":
		matched := false
		for i := range change.Impacts {
			if change.Impacts[i].AssetID == req.Key {
				change.Impacts[i].Excluded = req.Exclude
				change.Impacts[i].ExcludeReason = ""
				if req.Exclude {
					change.Impacts[i].ExcludeReason = req.Reason
				}
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("未找到受影响产物 %s", req.Key)
		}
	default:
		return nil, fmt.Errorf("target 必须是 field 或 impact")
	}

	s.reanalyze(change)
	change.UpdatedAt = time.Now().UTC()
	if err := s.db.SaveChangeAndTask(change, nil); err != nil {
		return nil, err
	}
	return change, nil
}

// reanalyze 在误报排除后重算解释、补数与影响清单中的补数时间段。
func (s *Service) reanalyze(change *model.Change) {
	metric, err := s.db.GetMetric(change.MetricID)
	if err != nil {
		return
	}
	old := store.CurrentMetricVersion(metric)
	change.Explanations = analyzer.MockExplain(metric.Name, old, change.Draft, change.Diffs)

	rebuilt := analyzer.BuildImpacts(s.db.ListAssets(), metric.ID, change.Diffs, change.Draft.EffectiveAt)
	byID := map[string]model.ImpactItem{}
	for _, item := range rebuilt {
		byID[item.AssetID] = item
	}
	for i := range change.Impacts {
		fresh, ok := byID[change.Impacts[i].AssetID]
		if !ok {
			continue
		}
		excluded := change.Impacts[i].Excluded
		reason := change.Impacts[i].ExcludeReason
		change.Impacts[i] = fresh
		change.Impacts[i].Excluded = excluded
		change.Impacts[i].ExcludeReason = reason
	}
}

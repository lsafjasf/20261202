package service

import (
	"fmt"
	"time"

	"metriccaliber/internal/model"
)

// Confirm 确认变更单：写入指标新版本，向所有引用该指标的产物传播，
// 已发布产物保留旧口径快照并标记待重新发布，最后生成复核任务。
func (s *Service) Confirm(changeID string) (*model.Change, *model.ReviewTask, error) {
	change, err := s.db.GetChange(changeID)
	if err != nil {
		return nil, nil, err
	}
	if change.Status != model.StatusAnalyzing {
		return nil, nil, fmt.Errorf("变更单当前状态为 %s，不能重复确认", change.Status)
	}
	metric, err := s.db.GetMetric(change.MetricID)
	if err != nil {
		return nil, nil, err
	}

	newVersion := metric.CurrentVersion + 1
	metric.Versions = append(metric.Versions, model.MetricVersion{
		Version:     newVersion,
		Formula:     change.Draft.Formula,
		Scope:       change.Draft.Scope,
		TimeWindow:  change.Draft.TimeWindow,
		Description: change.Draft.Description,
		Owner:       change.Draft.Owner,
		CreatedAt:   time.Now().UTC(),
		Note:        change.Draft.Note,
	})
	metric.CurrentVersion = newVersion
	if err := s.db.SaveMetric(metric); err != nil {
		return nil, nil, err
	}

	s.propagate(metric.ID, newVersion)

	task := s.buildReviewTask(change, newVersion)
	change.NewVersion = newVersion
	change.Status = model.StatusReviewing
	change.ReviewTaskID = task.ID
	change.UpdatedAt = time.Now().UTC()
	if err := s.db.SaveChangeAndTask(change, task); err != nil {
		return nil, nil, err
	}
	return change, task, nil
}

// propagate 将新版本传播给所有引用产物：
// 未发布产物直接跟随新版本；已发布产物保留旧快照，仅标记待重新发布。
func (s *Service) propagate(metricID string, newVersion int) {
	for _, asset := range s.db.ListAssets() {
		ref := false
		for _, r := range asset.MetricRefs {
			if r == metricID {
				ref = true
				break
			}
		}
		if !ref {
			continue
		}
		if asset.Published {
			// 旧口径快照（SnapshotVersion）保持不变。
			asset.PendingRepublish = true
		} else if asset.SnapshotVersion == nil {
			asset.SnapshotVersion = map[string]int{}
		}
		if !asset.Published {
			asset.SnapshotVersion[metricID] = newVersion
		}
		s.db.SaveAsset(asset)
	}
}

func (s *Service) buildReviewTask(change *model.Change, newVersion int) *model.ReviewTask {
	assignees := map[string]bool{}
	backfills := make([]model.BackfillRange, 0)
	checkpoints := []string{
		fmt.Sprintf("核对 %s v%d 与 v%d 的公式、统计范围、时间窗差异", change.MetricName, newVersion, change.OldVersion),
		"验证补数后历史数据的完整性与一致性",
	}
	for _, impact := range change.Impacts {
		if impact.Excluded {
			continue
		}
		assignees[impact.Owner] = true
		if impact.Backfill != nil {
			backfills = append(backfills, *impact.Backfill)
		}
	}
	if len(backfills) > 0 {
		checkpoints = append(checkpoints, "确认所有受影响产物在补数时间段内完成重算")
	}
	publishedHeld := 0
	for _, impact := range change.Impacts {
		if impact.Published && !impact.Excluded {
			publishedHeld++
		}
	}
	if publishedHeld > 0 {
		checkpoints = append(checkpoints,
			fmt.Sprintf("跟进 %d 个已发布产物的重新发布（当前保留旧口径快照）", publishedHeld))
	}

	people := make([]string, 0, len(assignees))
	for name := range assignees {
		people = append(people, name)
	}
	return &model.ReviewTask{
		ID:          s.db.NextID("RT"),
		ChangeID:    change.ID,
		MetricID:    change.MetricID,
		MetricName:  change.MetricName,
		Title:       fmt.Sprintf("复核：%s 口径升级至 v%d", change.MetricName, newVersion),
		Status:      model.StatusReviewing,
		Assignees:   people,
		Backfills:   dedupeBackfills(backfills),
		Checkpoints: checkpoints,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
}

func dedupeBackfills(in []model.BackfillRange) []model.BackfillRange {
	seen := map[string]bool{}
	out := make([]model.BackfillRange, 0, len(in))
	for _, b := range in {
		key := b.Start + "|" + b.End
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	return out
}

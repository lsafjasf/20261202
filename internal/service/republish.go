package service

import (
	"fmt"
	"time"

	"metriccaliber/internal/model"
	"metriccaliber/internal/store"
)

// ErrNotFound 透传存储层的未找到错误。
var ErrNotFound = store.ErrNotFound

// Republish 重新发布产物：把口径快照升级到各指标当前版本，
// 清除待重新发布标记。旧快照在指标版本历史中仍可追溯。
func (s *Service) Republish(assetID string) (*model.Asset, error) {
	var target *model.Asset
	for _, a := range s.db.ListAssets() {
		if a.ID == assetID {
			target = a
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("%w: asset %s", ErrNotFound, assetID)
	}
	if target.SnapshotVersion == nil {
		target.SnapshotVersion = map[string]int{}
	}
	for _, metricID := range target.MetricRefs {
		metric, err := s.db.GetMetric(metricID)
		if err != nil {
			return nil, err
		}
		target.SnapshotVersion[metricID] = metric.CurrentVersion
	}
	target.PendingRepublish = false
	target.Published = true
	target.LastPublishedAt = time.Now().UTC().Format(time.RFC3339)
	s.db.SaveAsset(target)
	return target, nil
}

// CompleteReviewTask 将复核任务标记为通过，同时把关联变更单置为 approved。
func (s *Service) CompleteReviewTask(taskID string) (*model.ReviewTask, error) {
	var found *model.ReviewTask
	for _, t := range s.db.ListReviewTasks() {
		if t.ID == taskID {
			found = t
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("%w: review task %s", ErrNotFound, taskID)
	}
	found.Status = model.StatusApproved
	found.DoneAt = time.Now().UTC().Format(time.RFC3339)

	change, err := s.db.GetChange(found.ChangeID)
	if err == nil {
		change.Status = model.StatusApproved
		change.UpdatedAt = time.Now().UTC()
		_ = s.db.SaveChangeAndTask(change, nil)
	}
	if err := s.db.SaveReviewTask(found); err != nil {
		return nil, err
	}
	return found, nil
}

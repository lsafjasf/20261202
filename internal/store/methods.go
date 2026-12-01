package store

import (
	"fmt"
	"strconv"
	"strings"

	"metriccaliber/internal/model"
)

// NextID 生成形如 PREFIX-0007 的递增 ID。
func (db *DB) NextID(prefix string) string {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.Seq[prefix]++
	return fmt.Sprintf("%s-%04d", prefix, db.Seq[prefix])
}

// SeedSeq 根据已有 ID 的最大数字初始化各前缀计数器，避免 ID 冲突。
func (db *DB) SeedSeq() {
	db.mu.Lock()
	defer db.mu.Unlock()
	bump := func(id string) {
		parts := strings.Split(id, "-")
		if len(parts) != 2 {
			return
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			return
		}
		if n > db.Seq[parts[0]] {
			db.Seq[parts[0]] = n
		}
	}
	for _, m := range db.Metrics {
		bump(m.ID)
	}
	for _, a := range db.Assets {
		bump(a.ID)
	}
	_ = db.saveLocked()
}

func (db *DB) ListMetrics() []*model.Metric {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*model.Metric, len(db.Metrics))
	copy(out, db.Metrics)
	return out
}

func (db *DB) GetMetric(id string) (*model.Metric, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	for _, m := range db.Metrics {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%w: metric %s", ErrNotFound, id)
}

func (db *DB) SaveMetric(m *model.Metric) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	for i, existing := range db.Metrics {
		if existing.ID == m.ID {
			db.Metrics[i] = m
			return db.saveLocked()
		}
	}
	db.Metrics = append(db.Metrics, m)
	return db.saveLocked()
}

func (db *DB) ListAssets() []*model.Asset {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*model.Asset, len(db.Assets))
	copy(out, db.Assets)
	return out
}

func (db *DB) SaveAsset(a *model.Asset) {
	db.mu.Lock()
	defer db.mu.Unlock()
	for i, existing := range db.Assets {
		if existing.ID == a.ID {
			db.Assets[i] = a
			return
		}
	}
	db.Assets = append(db.Assets, a)
}

func (db *DB) ListChanges() []*model.Change {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*model.Change, len(db.Changes))
	copy(out, db.Changes)
	return out
}

func (db *DB) GetChange(id string) (*model.Change, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	for _, c := range db.Changes {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("%w: change %s", ErrNotFound, id)
}

// SaveChangeAndTask 在一个写事务内更新变更单并可选写入复核任务。
func (db *DB) SaveChangeAndTask(c *model.Change, task *model.ReviewTask) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	found := false
	for i, existing := range db.Changes {
		if existing.ID == c.ID {
			db.Changes[i] = c
			found = true
			break
		}
	}
	if !found {
		db.Changes = append(db.Changes, c)
	}
	if task != nil {
		db.ReviewTasks = append(db.ReviewTasks, task)
	}
	return db.saveLocked()
}

func (db *DB) ListReviewTasks() []*model.ReviewTask {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*model.ReviewTask, len(db.ReviewTasks))
	copy(out, db.ReviewTasks)
	return out
}

// SaveReviewTask 更新已有复核任务并落盘。
func (db *DB) SaveReviewTask(t *model.ReviewTask) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	for i, existing := range db.ReviewTasks {
		if existing.ID == t.ID {
			db.ReviewTasks[i] = t
			return db.saveLocked()
		}
	}
	db.ReviewTasks = append(db.ReviewTasks, t)
	return db.saveLocked()
}

// CurrentMetricVersion 返回指标当前版本的口径快照。
func CurrentMetricVersion(m *model.Metric) model.MetricVersion {
	for _, v := range m.Versions {
		if v.Version == m.CurrentVersion {
			return v
		}
	}
	return m.Versions[len(m.Versions)-1]
}

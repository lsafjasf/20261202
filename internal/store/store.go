package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"metriccaliber/internal/model"
)

// ErrNotFound 在目标记录不存在时返回。
var ErrNotFound = errors.New("record not found")

// DB 是落盘到单个 JSON 文件的内存数据库，所有操作由互斥锁保护。
type DB struct {
	mu          sync.RWMutex
	path        string
	Metrics     []*model.Metric     `json:"metrics"`
	Assets      []*model.Asset      `json:"assets"`
	Changes     []*model.Change     `json:"changes"`
	ReviewTasks []*model.ReviewTask `json:"reviewTasks"`
	Seq         map[string]int      `json:"seq"`
}

// Load 读取数据文件；文件不存在时返回空库。
func Load(path string) (*DB, error) {
	db := &DB{path: path, Seq: map[string]int{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return db, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return db, nil
	}
	if err := json.Unmarshal(raw, db); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if db.Seq == nil {
		db.Seq = map[string]int{}
	}
	return db, nil
}

// saveLocked 将当前数据原子写入磁盘（先写临时文件再 rename）。
func (db *DB) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(db.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	tmp := db.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, db.path)
}

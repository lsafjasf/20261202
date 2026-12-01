package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"briefgen/internal/model"
)

var ErrNotFound = errors.New("record not found")

type DB struct {
	Materials []model.Material `json:"materials"`
	Briefings []model.Briefing `json:"briefings"`
	Tasks     []model.Task     `json:"tasks"`
	Seq       int64            `json:"seq"`
}

type Store struct {
	mu   sync.Mutex
	path string
	db   DB
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, "data.json")
	s := &Store{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	if len(s.db.Materials) == 0 {
		s.db.Materials = seedMaterials()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, &s.db)
}

func (s *Store) persistLocked() error {
	raw, err := json.MarshalIndent(&s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) NextID(prefix string) string {
	s.db.Seq++
	return fmt.Sprintf("%s_%d", prefix, s.db.Seq)
}

func (s *Store) WithLock(fn func(db *DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.db); err != nil {
		return err
	}
	return s.persistLocked()
}

func (s *Store) Read(fn func(db *DB)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.db)
}

func findMaterial(db *DB, id string) *model.Material {
	for i := range db.Materials {
		if db.Materials[i].ID == id {
			return &db.Materials[i]
		}
	}
	return nil
}

func findBriefing(db *DB, id string) *model.Briefing {
	for i := range db.Briefings {
		if db.Briefings[i].ID == id {
			return &db.Briefings[i]
		}
	}
	return nil
}

func findTask(db *DB, id string) *model.Task {
	for i := range db.Tasks {
		if db.Tasks[i].ID == id {
			return &db.Tasks[i]
		}
	}
	return nil
}

func seedMaterials() []model.Material {
	now := time.Now().UTC()
	return []model.Material{
		{
			ID:             "mat_seed_1",
			Title:          "产品路线图 2026",
			Summary:        "面向内部的年度产品规划，覆盖搜索、内容平台与数据能力的季度目标。",
			Tags:           []string{"产品", "路线图", "规划"},
			Status:         model.MaterialActive,
			CurrentVersion: "v1.0",
			Versions: []model.MaterialVersion{
				{Version: "v1.0", Note: "初始发布", CreatedAt: now},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:             "mat_seed_2",
			Title:          "编辑工作流手册",
			Summary:        "选题、撰稿、审核与发布的标准流程，含待写任务的协作规范。",
			Tags:           []string{"编辑", "流程", "规范"},
			Status:         model.MaterialActive,
			CurrentVersion: "v2.1",
			Versions: []model.MaterialVersion{
				{Version: "v1.0", Note: "初始发布", CreatedAt: now.Add(-72 * time.Hour)},
				{Version: "v2.1", Note: "补充任务合并规则", CreatedAt: now},
			},
			CreatedAt: now.Add(-72 * time.Hour),
			UpdatedAt: now,
		},
		{
			ID:             "mat_seed_3",
			Title:          "行业趋势季度报告",
			Summary:        "内容平台行业季度趋势数据与竞品动态分析。",
			Tags:           []string{"行业", "趋势", "数据"},
			Status:         model.MaterialActive,
			CurrentVersion: "v3.0",
			Versions: []model.MaterialVersion{
				{Version: "v3.0", Note: "Q3 更新", CreatedAt: now},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:             "mat_seed_4",
			Title:          "旧版品牌指南（停用）",
			Summary:        "2024 年品牌口径资料，已被新指南取代。",
			Tags:           []string{"品牌", "历史"},
			Status:         model.MaterialArchived,
			CurrentVersion: "v1.0",
			Versions: []model.MaterialVersion{
				{Version: "v1.0", Note: "历史版本", CreatedAt: now.Add(-24 * time.Hour)},
			},
			CreatedAt: now.Add(-24 * time.Hour),
			UpdatedAt: now,
		},
	}
}

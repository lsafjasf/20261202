package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store struct {
	mu   sync.RWMutex
	path string
	data Workspace
	now  func() time.Time
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = defaultWorkspace(s.now())
		if err := s.persist(s.data); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read data file: %w", err)
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("decode data file: %w", err)
	}
	if s.data.SchemaVersion == 0 {
		s.data.SchemaVersion = schemaVersion
	}
	if s.data.Questions == nil {
		s.data.Questions = []Question{}
	}
	if s.data.Job.Competencies == nil {
		s.data.Job.Competencies = []Competency{}
	}
	return s, nil
}

func (s *Store) Snapshot() Workspace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copy, err := cloneWorkspace(s.data)
	if err != nil {
		return s.data
	}
	return copy
}

func (s *Store) Update(fn func(*Workspace) error) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	working, err := cloneWorkspace(s.data)
	if err != nil {
		return Workspace{}, err
	}
	if err := fn(&working); err != nil {
		return Workspace{}, err
	}
	if working.Questions == nil {
		working.Questions = []Question{}
	}
	if err := s.persist(working); err != nil {
		return Workspace{}, err
	}
	s.data = working
	return cloneWorkspace(working)
}

func (s *Store) persist(data Workspace) error {
	if s.path == "" {
		return errors.New("store path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(data); err != nil {
		return fmt.Errorf("encode data: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".interview-data-*.json")
	if err != nil {
		return fmt.Errorf("create temp data file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return fmt.Errorf("write data: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync data: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close data: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace data file: %w", err)
	}
	return nil
}

func cloneWorkspace(src Workspace) (Workspace, error) {
	raw, err := json.Marshal(src)
	if err != nil {
		return Workspace{}, err
	}
	var dst Workspace
	if err := json.Unmarshal(raw, &dst); err != nil {
		return Workspace{}, err
	}
	return dst, nil
}

func defaultWorkspace(now time.Time) Workspace {
	return Workspace{
		SchemaVersion: schemaVersion,
		Job: Job{
			ID:      "job_product_manager",
			Title:   "产品经理",
			Version: 1,
			Competencies: []Competency{
				{ID: "comp_insight", Name: "用户洞察", Description: "从用户反馈和研究中识别真实需求与机会"},
				{ID: "comp_problem", Name: "复杂问题解决", Description: "拆解模糊问题，比较方案并推动验证"},
				{ID: "comp_collaboration", Name: "跨团队协作", Description: "在没有直接汇报关系时对齐目标并推动落地"},
				{ID: "comp_data", Name: "数据分析", Description: "用指标和证据定位问题、评估决策质量"},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		CandidateExperience: "",
		Questions:           []Question{},
	}
}

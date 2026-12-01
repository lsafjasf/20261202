// Package store 负责把服务状态以 JSON 文件持久化到磁盘。
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"hypocheck/internal/model"
)

// Store 管理 state.json 与 reports 目录，所有写操作串行化。
type Store struct {
	mu    sync.Mutex
	dir   string
	state *model.State
}

// Open 打开数据目录；state.json 不存在时写入种子状态。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "reports"), 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.state = model.SeedState()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &s.state); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// State 返回当前状态的深拷贝。
func (s *Store) State() model.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneState(s.state)
}

// SaveState 整体替换假设表与假设说明。
func (s *Store) SaveState(hyps []model.Hypothesis, note string) (model.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Hypotheses = cloneHyps(hyps)
	s.state.CurrentNote = note
	s.state.UpdatedAt = nowTime()
	err := s.persistLocked()
	return cloneState(s.state), err
}

// UpdateHypothesis 局部更新一条假设。
func (s *Store) UpdateHypothesis(h model.Hypothesis) (model.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Hypotheses {
		if s.state.Hypotheses[i].Key == h.Key {
			s.state.Hypotheses[i] = h
			s.state.UpdatedAt = nowTime()
			err := s.persistLocked()
			return cloneState(s.state), err
		}
	}
	return model.State{}, os.ErrNotExist
}

// AddHypothesis 追加一条假设（key 不能重复）。
func (s *Store) AddHypothesis(h model.Hypothesis) (model.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.state.Hypotheses {
		if existing.Key == h.Key {
			return model.State{}, errors.New("假设 key 已存在: " + h.Key)
		}
	}
	s.state.Hypotheses = append(s.state.Hypotheses, h)
	s.state.UpdatedAt = nowTime()
	err := s.persistLocked()
	return cloneState(s.state), err
}

// SaveReport 保存检查报告并登记摘要。
func (s *Store) SaveReport(r *model.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := atomicWriteJSON(filepath.Join(s.dir, "reports", r.ID+".json"), r); err != nil {
		return err
	}
	s.state.Reports = append([]model.ReportMeta{{
		ID:         r.ID,
		CreatedAt:  r.CreatedAt,
		IssueCount: r.IssueCount,
		ErrorCount: r.ErrorCount,
	}}, s.state.Reports...)
	s.state.UpdatedAt = nowTime()
	return s.persistLocked()
}

// Report 读取一份历史报告。
func (s *Store) Report(id string) (*model.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.dir, "reports", id+".json"))
	if err != nil {
		return nil, err
	}
	var r model.Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) persistLocked() error {
	return atomicWriteJSON(filepath.Join(s.dir, "state.json"), s.state)
}

func atomicWriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func cloneState(src *model.State) model.State {
	reports := src.Reports
	if reports == nil {
		reports = []model.ReportMeta{}
	}
	return model.State{
		Hypotheses:  cloneHyps(src.Hypotheses),
		CurrentNote: src.CurrentNote,
		UpdatedAt:   src.UpdatedAt,
		Reports:     reports,
	}
}

func cloneHyps(src []model.Hypothesis) []model.Hypothesis {
	out := make([]model.Hypothesis, len(src))
	for i, h := range src {
		h.Upstream = orEmpty(h.Upstream)
		h.StaleFrom = orEmpty(h.StaleFrom)
		if h.Value != nil {
			v := *h.Value
			h.Value = &v
		}
		if h.CheckedValue != nil {
			v := *h.CheckedValue
			h.CheckedValue = &v
		}
		out[i] = h
	}
	return out
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return append([]string{}, s...)
}

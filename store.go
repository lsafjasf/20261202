package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

//go:embed data/seed.json
var seedFS embed.FS

// ErrNotFound 表示目标记录 / 版本不存在。
var ErrNotFound = errors.New("记录不存在")

// Store 把全部状态持久化到 data 目录下的 state.json，
// 内存中持一份 State，所有变更经互斥锁串行化并原子落盘。
type Store struct {
	mu    sync.Mutex
	dir   string
	state *State
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// LoadSeed 读取内嵌的 data/seed.json。
func LoadSeed() (*SeedFile, error) {
	raw, err := seedFS.ReadFile("data/seed.json")
	if err != nil {
		return nil, fmt.Errorf("读取内嵌种子失败: %w", err)
	}
	var seed SeedFile
	if err := json.Unmarshal(raw, &seed); err != nil {
		return nil, fmt.Errorf("解析 seed.json 失败: %w", err)
	}
	return &seed, nil
}

const stateFileName = "state.json"

// Open 加载 state.json；文件不存在时返回 nil（由调用方初始化）。
func (s *Store) Open() (*State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, stateFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("state.json 已损坏: %w", err)
	}
	if st.Records == nil {
		st.Records = map[string]*VarianceRecord{}
	}
	if st.Audits == nil {
		st.Audits = []AuditEvent{}
	}
	s.state = &st
	return cloneState(&st), nil
}

// Replace 替换内存状态并立即落盘（用于初始化 / 重置）。
func (s *Store) Replace(st *State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = st
	return s.saveLocked()
}

// Snapshot 返回当前状态的深拷贝，供只读响应使用。
func (s *Store) Snapshot() *State {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return &State{Records: map[string]*VarianceRecord{}, Audits: []AuditEvent{}}
	}
	return cloneState(s.state)
}

// Mutate 在锁内执行变更函数并原子保存；返回变更后的深拷贝。
func (s *Store) Mutate(fn func(*State) error) (*State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return nil, errors.New("状态尚未初始化")
	}
	if err := fn(s.state); err != nil {
		return nil, err
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return cloneState(s.state), nil
}

// saveLocked 以 tmp + rename 方式原子写入 state.json。
func (s *Store) saveLocked() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, stateFileName+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, stateFileName))
}

// ResetFromSeed 用种子重建状态并重算差异。
func (s *Store) ResetFromSeed(model Analyzer) (*State, *RecomputeReport, error) {
	seed, err := LoadSeed()
	if err != nil {
		return nil, nil, err
	}
	st := seed.ToState()
	rep := Reconcile(st, model)
	AddAudit(st, "system", "system.reset", "", "已重置为种子数据并按初始预算版本 / 实际快照重算差异")
	if err := s.Replace(st); err != nil {
		return nil, nil, err
	}
	return s.Snapshot(), rep, nil
}

// cloneState 通过 JSON 往返得到深拷贝，避免响应编码与并发变更共享指针。
func cloneState(in *State) *State {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var out State
	if err := json.Unmarshal(raw, &out); err != nil {
		return in
	}
	if out.Records == nil {
		out.Records = map[string]*VarianceRecord{}
	}
	if out.Audits == nil {
		out.Audits = []AuditEvent{}
	}
	return &out
}

func newID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

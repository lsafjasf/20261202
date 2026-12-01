// Package store 负责把工作区状态持久化为 JSON 文件，并追加 Mock 模型调用日志。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"formhelp/internal/model"
)

// StateFile 是主状态文件名；CallsFile 是 Mock 调用 JSONL 日志。
const (
	StateFile = "state.json"
	CallsFile = "model-calls.jsonl"
)

// Store 是 JSON 文件支持的线程安全存储。
type Store struct {
	mu        sync.RWMutex
	dir       string
	statePath string
	callsPath string
	state     *model.State
	calls     []model.ModelCall
}

// Open 打开/初始化数据目录。若 state.json 不存在则返回 ErrNotFound，
// 由调用方决定是否写入种子数据。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", dir, err)
	}
	s := &Store{
		dir:       dir,
		statePath: filepath.Join(dir, StateFile),
		callsPath: filepath.Join(dir, CallsFile),
	}
	raw, err := os.ReadFile(s.statePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("读取状态文件: %w", err)
	}
	st := &model.State{}
	if err := json.Unmarshal(raw, st); err != nil {
		return nil, fmt.Errorf("解析状态文件: %w", err)
	}
	if st.Fields == nil {
		st.Fields = []*model.Field{}
	}
	if st.Events == nil {
		st.Events = []model.Event{}
	}
	s.state = st
	if err := s.loadCalls(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadCalls() error {
	raw, err := os.ReadFile(s.callsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, line := range splitLines(string(raw)) {
		if line == "" {
			continue
		}
		var call model.ModelCall
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			return fmt.Errorf("解析模型调用日志: %w", err)
		}
		s.calls = append(s.calls, call)
	}
	return nil
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// HasState 报告 state.json 是否已经存在。
func (s *Store) HasState() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state != nil
}

// Replace 用给定状态覆盖存储（用于首次播种与重置）。
func (s *Store) Replace(st *model.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = st
	return s.persistLocked()
}

// Snapshot 返回状态的深拷贝，供只读序列化使用。
func (s *Store) Snapshot() *model.State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state == nil {
		return &model.State{Fields: []*model.Field{}, Events: []model.Event{}}
	}
	return cloneState(s.state)
}

// Mutate 在锁内修改状态并原子落盘。fn 返回错误时不保存。
func (s *Store) Mutate(fn func(st *model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		s.state = &model.State{Fields: []*model.Field{}, Events: []model.Event{}}
	}
	if err := fn(s.state); err != nil {
		return err
	}
	s.state.UpdatedAt = time.Now()
	s.state.Version++
	return s.persistLocked()
}

// AppendModelCall 追加一条 Mock 模型调用到内存与 JSONL 文件。
func (s *Store) AppendModelCall(call model.ModelCall) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
	line, err := json.Marshal(call)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.callsPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("打开模型日志: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("写入模型日志: %w", err)
	}
	return nil
}

// ModelCalls 返回模型调用记录的副本（最新在后）。
func (s *Store) ModelCalls() []model.ModelCall {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ModelCall, len(s.calls))
	copy(out, s.calls)
	return out
}

// ResetModelCalls 清空内存中的模型调用记录并截断 JSONL 日志（重置工作区时使用）。
func (s *Store) ResetModelCalls() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = nil
	return os.Truncate(s.callsPath, 0)
}

func (s *Store) persistLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化状态: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时状态: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("设置权限: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	if err := os.Rename(tmpName, s.statePath); err != nil {
		return fmt.Errorf("原子替换状态文件: %w", err)
	}
	return nil
}

func cloneState(in *model.State) *model.State {
	raw, _ := json.Marshal(in)
	out := &model.State{}
	_ = json.Unmarshal(raw, out)
	if out.Fields == nil {
		out.Fields = []*model.Field{}
	}
	if out.Events == nil {
		out.Events = []model.Event{}
	}
	return out
}

// NewID 生成带前缀的顺序 ID。
func NewID(st *model.State, prefix string) string {
	st.Seq++
	return fmt.Sprintf("%s%d", prefix, st.Seq)
}

// AddEvent 追加一条审计事件。
func AddEvent(st *model.State, typ, target, summary string, detail map[string]any) model.Event {
	ev := model.Event{
		ID:      NewID(st, "e"),
		At:      time.Now(),
		Type:    typ,
		Target:  target,
		Summary: summary,
		Detail:  detail,
	}
	st.Events = append(st.Events, ev)
	if len(st.Events) > 500 {
		st.Events = st.Events[len(st.Events)-500:]
	}
	return ev
}

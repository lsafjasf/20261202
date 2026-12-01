package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"groupcompare/internal/model"
)

// Store 用单个 JSON 文件保存全部状态，读写均经过互斥锁保护。
type Store struct {
	mu   sync.RWMutex
	path string
	data *model.PersistedState
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "state.json")}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		s.data = seedState()
		return s.persist()
	}
	if err != nil {
		return err
	}
	var st model.PersistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", s.path, err)
	}
	if st.Groups == nil || st.Comparisons == nil || st.Metrics.Points == nil {
		return fmt.Errorf("状态文件缺少必要字段")
	}
	s.data = &st
	return nil
}

// persist 必须在持有写锁时调用。先写临时文件再原子替换，避免半截 JSON。
func (s *Store) persist() error {
	s.data.SavedAt = model.Now()
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// CriteriaHash 根据口径与条件生成稳定哈希。
func CriteriaHash(segment model.Segment, criteria string) string {
	sum := sha256.Sum256([]byte(string(segment) + "|" + criteria))
	return hex.EncodeToString(sum[:])[:12]
}

func (s *Store) Read(fn func(st *model.PersistedState)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.data)
}

// Mutate 在写锁内执行修改并落盘；返回错误时状态不会写入磁盘。
func (s *Store) Mutate(fn func(st *model.PersistedState) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.data); err != nil {
		return err
	}
	return s.persist()
}

func (s *Store) NextID(prefix string) string {
	s.data.Seq++
	return fmt.Sprintf("%s_%d", prefix, s.data.Seq)
}

// SortedGroups 返回按名称排序的群组，方便前端稳定展示。
func SortedGroups(st *model.PersistedState) []model.Group {
	out := make([]model.Group, 0, len(st.Groups))
	for _, g := range st.Groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func SortedComparisons(st *model.PersistedState) []*model.Comparison {
	out := make([]*model.Comparison, 0, len(st.Comparisons))
	for _, c := range st.Comparisons {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"triage/internal/model"
	"triage/internal/seed"
)

var (
	ErrNotFound      = errors.New("记录不存在")
	ErrLocked        = errors.New("队列已被其他处理人锁定")
	ErrQueueFull     = errors.New("受理队列容量已满")
	ErrInvalidInput  = errors.New("请求参数不合法")
	ErrInvalidStatus = errors.New("当前状态不允许该操作")
)

const LockTTL = 90 * time.Second

// ClassifyFunc 由上层注入 mock 模型，避免 store 依赖具体模型实现。
type ClassifyFunc func(title, content string, teams []model.Team) model.Suggestion

type Store struct {
	mu       sync.Mutex
	path     string
	data     model.Data
	classify ClassifyFunc
}

func New(path string, classify ClassifyFunc) (*Store, error) {
	s := &Store{path: path, classify: classify}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = model.Data{Teams: seed.Teams(), Requests: []model.Request{}, NextID: 1}
		return s.persistLocked()
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return fmt.Errorf("解析数据文件失败: %w", err)
	}
	if len(s.data.Teams) == 0 {
		s.data.Teams = seed.Teams()
	}
	if s.data.Requests == nil {
		s.data.Requests = []model.Request{}
	}
	if s.data.NextID == 0 {
		s.data.NextID = 1
	}
	return nil
}

// 临时文件 + rename 保证 JSON 文件写入原子性，避免并发读到半截文件。
func (s *Store) persistLocked() error {
	s.data.PersistedAt = time.Now()
	raw, err := json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".data.tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) nextID(prefix string) string {
	id := s.data.NextID
	s.data.NextID++
	return fmt.Sprintf("%s-%04d", prefix, id)
}

func (s *Store) team(id string) (model.Team, bool) {
	for _, t := range s.data.Teams {
		if t.ID == id {
			return t, true
		}
	}
	return model.Team{}, false
}

func (s *Store) requestIndex(id string) int {
	for i := range s.data.Requests {
		if s.data.Requests[i].ID == id {
			return i
		}
	}
	return -1
}

// 容量统计只计算占用队列状态的请求，且在同一把锁内完成。
func (s *Store) usageLocked(teamID string) int {
	used := 0
	for _, r := range s.data.Requests {
		if r.TeamID == teamID && model.OccupiesQueue(r.Status) {
			used++
		}
	}
	return used
}

func (s *Store) ensureLockLocked(r *model.Request, operator string) error {
	now := time.Now()
	if r.Lock.Valid(now) && r.Lock.Holder != operator {
		return fmt.Errorf("%w：%s 正在处理", ErrLocked, r.Lock.Holder)
	}
	r.Lock = &model.Lock{Holder: operator, Acquired: now, Expires: now.Add(LockTTL)}
	return nil
}

func cloneTeam(t model.Team) model.Team {
	t.Keywords = append([]string(nil), t.Keywords...)
	t.Materials = append([]string(nil), t.Materials...)
	return t
}

func cloneRequest(r model.Request) model.Request {
	r.Materials = append([]model.Material(nil), r.Materials...)
	r.History = append([]model.HistoryEntry(nil), r.History...)
	return r
}

func norm(s string) string { return strings.TrimSpace(s) }

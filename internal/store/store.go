package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"reqbreak/internal/model"
)

// ErrNotFound 表示目标任务或冲突不存在。
var ErrNotFound = errors.New("not found")

// Store 基于单个 JSON 文件持久化工作区，所有修改走原子替换。
type Store struct {
	mu   sync.Mutex
	path string
	ws   model.Workspace
}

// Open 打开数据文件；文件不存在时返回空工作区。
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.ws = model.Workspace{}
			return s, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.ws); err != nil {
		return nil, err
	}
	return s, nil
}

// Snapshot 返回工作区的深拷贝，调用方可安全读取。
func (s *Store) Snapshot() model.Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.ws)
}

// Path 返回持久化 JSON 文件路径。
func (s *Store) Path() string {
	return s.path
}

// Update 在锁内执行修改函数，成功后原子落盘。
func (s *Store) Update(fn func(ws *model.Workspace) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	working := clone(s.ws)
	if err := fn(&working); err != nil {
		return err
	}
	if err := s.persist(&working); err != nil {
		return err
	}
	s.ws = working
	return nil
}

// NextSeq 在修改事务内分配自增 ID。
func NextSeq(ws *model.Workspace) int {
	ws.Seq++
	return ws.Seq
}

func (s *Store) persist(ws *model.Workspace) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func clone(ws model.Workspace) model.Workspace {
	data, err := json.Marshal(ws)
	if err != nil {
		panic(err)
	}
	var out model.Workspace
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}

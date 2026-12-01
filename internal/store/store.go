package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"feedback2card/internal/models"
)

var ErrNotFound = errors.New("record not found")

// Database 是落盘 JSON 的根结构。
type Database struct {
	Feedbacks []models.Feedback `json:"feedbacks"`
	Cards     []models.ReqCard  `json:"cards"`
}

// Store 基于 JSON 文件实现持久化，进程内用读写锁保证并发安全。
type Store struct {
	mu   sync.RWMutex
	path string
	db   *Database
}

// Open 打开数据文件；文件不存在时写入种子数据。
func Open(path string) (*Store, error) {
	s := &Store{path: path, db: &Database{}}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if jerr := json.Unmarshal(raw, s.db); jerr != nil {
			return nil, fmt.Errorf("parse %s: %w", path, jerr)
		}
	case os.IsNotExist(err):
		s.db = seedDatabase()
		if serr := s.persist(); serr != nil {
			return nil, serr
		}
	default:
		return nil, err
	}
	return s, nil
}

// persist 必须在持有写锁时调用；先写临时文件再 rename，保证原子性。
func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func newID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, timeNow().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}

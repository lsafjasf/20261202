package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileStore 以单个 JSON 文件保存全部状态，写操作串行化。
type FileStore struct {
	mu   sync.Mutex
	path string
	data Store
}

func OpenStore(path string) (*FileStore, error) {
	fs := &FileStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		fs.data = Store{Interviews: []Interview{}}
		return fs, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &fs.data); err != nil {
		return nil, fmt.Errorf("解析状态文件失败: %w", err)
	}
	return fs, nil
}

func (fs *FileStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(fs.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(fs.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := fs.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, fs.path)
}

func (fs *FileStore) snapshot() Store {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.data
}

// Update 在持锁状态下修改数据并落盘。
func (fs *FileStore) Update(fn func(*Store) error) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if err := fn(&fs.data); err != nil {
		return err
	}
	return fs.saveLocked()
}

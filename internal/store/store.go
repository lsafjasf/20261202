package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"newsletter/internal/model"
)

var ErrNotFound = errors.New("store: data file not found")

// Store 负责把内容持久化到单个 JSON 文件。
type Store struct {
	path string
}

func New(path string) *Store {
	return &Store{path: path}
}

// Load 读取 JSON 文件；文件不存在时返回 ErrNotFound，由服务层负责播种。
func (s *Store) Load() (*model.StoreFile, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var file model.StoreFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	return &file, nil
}

// Save 以临时文件 + rename 的方式原子写入，避免半写状态。
func (s *Store) Save(file *model.StoreFile) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

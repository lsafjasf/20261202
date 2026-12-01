package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"skillgap/internal/types"
)

// Store 负责 state.json 的并发安全读写与版本管理。
type Store struct {
	mu   sync.Mutex
	path string
	data types.State
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "state.json")}
	raw, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("解析 %s 失败: %w", s.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		s.data = types.State{CurrentVersion: 0, Versions: []types.VersionRecord{}, Reports: []types.Report{}}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

// persistLocked 原子写入：先写临时文件再 rename，避免半写状态。
func (s *Store) persistLocked() error {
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

// Snapshot 返回当前状态的深拷贝，供无锁读取使用。
func (s *Store) Snapshot() types.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := json.Marshal(s.data)
	var out types.State
	_ = json.Unmarshal(raw, &out)
	if out.Versions == nil {
		out.Versions = []types.VersionRecord{}
	}
	if out.Reports == nil {
		out.Reports = []types.Report{}
	}
	return out
}

// CurrentData 返回当前版本的岗位要求与成员技能；无版本时返回错误。
func (s *Store) CurrentData() (types.VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.CurrentVersion == 0 || len(s.data.Versions) == 0 {
		return types.VersionRecord{}, errors.New("尚未导入任何数据")
	}
	return s.data.Versions[len(s.data.Versions)-1], nil
}

// Version 按版本号读取历史版本。
func (s *Store) Version(v int) (types.VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.data.Versions {
		if rec.Version == v {
			return rec, nil
		}
	}
	return types.VersionRecord{}, fmt.Errorf("版本 %d 不存在", v)
}

// SaveVersion 落盘一次导入，生成新版本并计算与上一版本的变更映射。
func (s *Store) SaveVersion(payload types.ImportPayload, importedAt string) (types.VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	newVersion := s.data.CurrentVersion + 1
	var prevReqs []types.JobRequirement
	var prevMembers []types.Member
	if len(s.data.Versions) > 0 {
		prev := s.data.Versions[len(s.data.Versions)-1]
		prevReqs = prev.Requirements
		prevMembers = prev.Members
	}
	changes := diffVersions(prevReqs, payload.Requirements, prevMembers, payload.Members)

	rec := types.VersionRecord{
		Version:          newVersion,
		Source:           payload.Source,
		ImportedAt:       importedAt,
		RequirementCount: len(payload.Requirements),
		MemberCount:      len(payload.Members),
		Changes:          changes,
		Requirements:     payload.Requirements,
		Members:          payload.Members,
	}
	s.data.Versions = append(s.data.Versions, rec)
	s.data.CurrentVersion = newVersion
	if err := s.persistLocked(); err != nil {
		return types.VersionRecord{}, err
	}
	return rec, nil
}

// SaveReport 保存报告快照。
func (s *Store) SaveReport(r types.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Reports = append(s.data.Reports, r)
	return s.persistLocked()
}

// Report 按 ID 读取历史报告。
func (s *Store) Report(id string) (types.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.data.Reports {
		if r.ID == id {
			return r, nil
		}
	}
	return types.Report{}, fmt.Errorf("报告 %s 不存在", id)
}

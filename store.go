package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	mu      sync.Mutex
	path    string
	Records map[string]*Record `json:"records"`
	seq     int
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, Records: map[string]*Record{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse store: %w", err)
	}
	if s.Records == nil {
		s.Records = map[string]*Record{}
	}
	for id := range s.Records {
		var n int
		if _, err := fmt.Sscanf(id, "rec-%d", &n); err == nil && n > s.seq {
			s.seq = n
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func now() string { return time.Now().Format(time.RFC3339) }

func (s *Store) nextIDLocked(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%06d", prefix, s.seq)
}

// Create 保存新记录（版本 1）。
func (s *Store) Create(r *Record, actor string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = s.nextIDLocked("rec")
	r.Version = 1
	r.Status = StatusActive
	r.CreatedAt = now()
	r.UpdatedAt = r.CreatedAt
	for i := range r.Viewpoints {
		if r.Viewpoints[i].ID == "" {
			r.Viewpoints[i].ID = s.nextIDLocked("vp")
		}
		r.Viewpoints[i].Source = r.ID
	}
	r.History = append(r.History, HistoryEntry{
		At: r.CreatedAt, Type: "created", Actor: actor, Note: "创建记录", Version: 1,
	})
	s.Records[r.ID] = r
	return r, s.saveLocked()
}

func (s *Store) Get(id string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.Records[id]
	if !ok {
		return nil, ErrNotFound
	}
	return r, nil
}

// List 按主题与状态过滤，按更新时间倒序。
func (s *Store) List(topic, status string) []*Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Record
	for _, r := range s.Records {
		if topic != "" && r.Topic != topic {
			continue
		}
		if status != "" && r.Status != status {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func (s *Store) Topics() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	var out []string
	for _, r := range s.Records {
		if !seen[r.Topic] {
			seen[r.Topic] = true
			out = append(out, r.Topic)
		}
	}
	sort.Strings(out)
	return out
}

// Update 原地编辑当前有效版本的内容。
func (s *Store) Update(id string, next *Record, actor, note string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.Records[id]
	if !ok {
		return nil, ErrNotFound
	}
	if cur.Status != StatusActive {
		return nil, errors.New("该版本已被废止，不能原地编辑，请使用修订产生新版本")
	}
	next.ID = cur.ID
	next.Version = cur.Version
	next.Status = cur.Status
	next.ParentID = cur.ParentID
	next.CreatedAt = cur.CreatedAt
	next.UpdatedAt = now()
	for i := range next.Viewpoints {
		if next.Viewpoints[i].ID == "" {
			next.Viewpoints[i].ID = s.nextIDLocked("vp")
			next.Viewpoints[i].Source = cur.ID
		}
	}
	next.History = append(cur.History, HistoryEntry{
		At: next.UpdatedAt, Type: "edited", Actor: actor, Note: note, Version: cur.Version,
	})
	s.Records[id] = next
	return next, s.saveLocked()
}

// Revise 由后续会议废止/修订旧决定：旧版本标记 superseded，
// 产生 v+1 新版本并串联 ParentID；旧版本观点（含异议）全部带入新版本，
// 保证沿革与提出人不丢失。
func (s *Store) Revise(id string, next *Record, actor, note string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.Records[id]
	if !ok {
		return nil, ErrNotFound
	}
	if cur.Status != StatusActive {
		return nil, errors.New("只能修订当前有效版本")
	}
	cur.Status = StatusSuperseded
	cur.UpdatedAt = now()
	cur.History = append(cur.History, HistoryEntry{
		At: cur.UpdatedAt, Type: "superseded", Actor: actor, Note: note, Version: cur.Version,
	})

	next.ID = s.nextIDLocked("rec")
	next.Topic = cur.Topic
	next.Version = cur.Version + 1
	next.Status = StatusActive
	next.ParentID = cur.ID
	next.CreatedAt = now()
	next.UpdatedAt = next.CreatedAt
	// 继承旧版本观点：已存在于 next 中的（按 ID）保留，其余追加，异议不丢失。
	seen := map[string]bool{}
	for _, vp := range next.Viewpoints {
		seen[vp.ID] = true
	}
	for _, vp := range cur.Viewpoints {
		if !seen[vp.ID] {
			next.Viewpoints = append(next.Viewpoints, vp)
		}
	}
	for i := range next.Viewpoints {
		if next.Viewpoints[i].ID == "" {
			next.Viewpoints[i].ID = s.nextIDLocked("vp")
			next.Viewpoints[i].Source = next.ID
		}
	}
	next.History = append(next.History, HistoryEntry{
		At: next.CreatedAt, Type: "revised", Actor: actor, Note: note, Version: next.Version,
	})
	s.Records[next.ID] = next
	return next, s.saveLocked()
}

// Merged 合并同一议题的全部版本：决定沿革按版本升序，
// 观点按 提出人+内容 去重后取全集，异议单独列出，绝不丢弃。
func (s *Store) Merged(topic string) (*MergedTopic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := &MergedTopic{Topic: topic}
	for _, r := range s.Records {
		if r.Topic == topic {
			m.Versions = append(m.Versions, *r)
		}
	}
	if len(m.Versions) == 0 {
		return nil, ErrNotFound
	}
	sort.Slice(m.Versions, func(i, j int) bool { return m.Versions[i].Version < m.Versions[j].Version })
	seen := map[string]bool{}
	for _, r := range m.Versions {
		for _, vp := range r.Viewpoints {
			key := vp.Proposer + "|" + vp.Content
			if seen[key] {
				continue
			}
			seen[key] = true
			m.Viewpoints = append(m.Viewpoints, vp)
			if vp.Stance == StanceOppose {
				m.Dissents = append(m.Dissents, vp)
			}
		}
	}
	return m, nil
}

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxAuditEvents = 500

// Store 管理缓存条目与审计日志，JSON 文件持久化。
type Store struct {
	mu        sync.RWMutex
	dir       string
	cachePath string
	auditPath string
	entries   map[string]*CacheEntry
	order     []string
	audits    []AuditEvent
}

// New 打开（或初始化）数据目录下的 JSON 存储。
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:       dir,
		cachePath: filepath.Join(dir, "cache.json"),
		auditPath: filepath.Join(dir, "audit.json"),
		entries:   map[string]*CacheEntry{},
	}
	if err := s.loadCache(); err != nil {
		return nil, err
	}
	if err := s.loadAudit(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadCache() error {
	data, err := os.ReadFile(s.cachePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var list []*CacheEntry
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	for _, e := range list {
		if _, ok := s.entries[e.ID]; ok {
			continue
		}
		s.entries[e.ID] = e
		s.order = append(s.order, e.ID)
	}
	return nil
}

func (s *Store) loadAudit() error {
	data, err := os.ReadFile(s.auditPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &s.audits)
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// snapshotCache 在调用方持锁时生成有序快照。
func (s *Store) snapshotCache() []*CacheEntry {
	list := make([]*CacheEntry, 0, len(s.order))
	for _, id := range s.order {
		if e, ok := s.entries[id]; ok {
			cp := *e
			list = append(list, &cp)
		}
	}
	return list
}

func (s *Store) persistCacheLocked() error {
	return writeJSONAtomic(s.cachePath, s.snapshotCache())
}

func (s *Store) persistAuditLocked() error {
	return writeJSONAtomic(s.auditPath, s.audits)
}

// ListEntries 返回缓存条目快照（按写入顺序）。
func (s *Store) ListEntries() []*CacheEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotCache()
}

// GetEntry 读取单条缓存。
func (s *Store) GetEntry(id string) (*CacheEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[id]
	if !ok {
		return nil, false
	}
	cp := *e
	return &cp, true
}

// PutEntry 写入新条目并持久化。
func (s *Store) PutEntry(e *CacheEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[e.ID]; !ok {
		s.order = append(s.order, e.ID)
	}
	cp := *e
	s.entries[e.ID] = &cp
	return s.persistCacheLocked()
}

// RecordHit 更新命中计数与最近命中时间。
func (s *Store) RecordHit(id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok {
		return fmt.Errorf("cache entry %s not found", id)
	}
	e.Hits++
	e.LastHitAt = at
	return s.persistCacheLocked()
}

// Remove 按 ID 批量删除，返回实际删除数量。
func (s *Store) Remove(ids []string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	next := s.order[:0]
	removed := 0
	for _, id := range s.order {
		if drop[id] {
			delete(s.entries, id)
			removed++
			continue
		}
		next = append(next, id)
	}
	s.order = append([]string(nil), next...)
	if removed == 0 {
		return 0, nil
	}
	return removed, s.persistCacheLocked()
}

// AppendAudit 追加审计事件，超出上限时丢弃最旧事件。
func (s *Store) AppendAudit(ev AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, ev)
	if len(s.audits) > maxAuditEvents {
		s.audits = s.audits[len(s.audits)-maxAuditEvents:]
	}
	return s.persistAuditLocked()
}

// ListAudits 返回倒序审计事件，可选租户过滤。
func (s *Store) ListAudits(tenantID string, limit int) []AuditEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AuditEvent, 0, len(s.audits))
	for i := len(s.audits) - 1; i >= 0; i-- {
		ev := s.audits[i]
		if tenantID != "" && ev.TenantID != tenantID {
			continue
		}
		out = append(out, ev)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// SortedScopes 返回去重排序后的权限范围，保证比较稳定。
func SortedScopes(scopes []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		sc = strings.TrimSpace(sc)
		if sc == "" || seen[sc] {
			continue
		}
		seen[sc] = true
		out = append(out, sc)
	}
	sort.Strings(out)
	return out
}

// IsSubset 判断 a 是否为 b 的子集。
func IsSubset(a, b []string) bool {
	set := map[string]bool{}
	for _, v := range b {
		set[v] = true
	}
	for _, v := range a {
		if !set[v] {
			return false
		}
	}
	return true
}

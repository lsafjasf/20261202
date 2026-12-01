package main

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

// staleAfter 定义证据过期阈值:超过该时间的证据标记为过期。
const staleAfter = 7 * 24 * time.Hour

// 风险等级,数值越大越严重。
var levelRank = map[string]int{"low": 1, "medium": 2, "high": 3}

// Signal 是一条风险信号,来自任务更新或会议摘要。
// 当不同来源给出冲突等级时,所有信号并列保留,不互相覆盖。
type Signal struct {
	Source   string    `json:"source"` // task_update | meeting_summary
	Ref      string    `json:"ref"`    // 来源标识,如任务 ID 或会议名称
	Level    string    `json:"level"`  // low | medium | high
	Evidence string    `json:"evidence"`
	At       time.Time `json:"at"`
}

// Stale 判断该信号的证据是否已过期。
func (s Signal) Stale(now time.Time) bool {
	return now.Sub(s.At) > staleAfter
}

// Risk 是看板中的一项风险。
type Risk struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Category       string    `json:"category"` // delay | dependency | resource
	Signals        []Signal  `json:"signals"`
	Level          string    `json:"level"` // 取所有信号中的最高等级
	Suggestion     string    `json:"suggestion"`
	Status         string    `json:"status"` // open | confirmed | ignored
	Owner          string    `json:"owner"`
	NeedsReconfirm bool      `json:"needsReconfirm"` // 负责人变更后等待重新确认
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// HasConflict 表示不同信号给出了不一致的等级。
func (r *Risk) HasConflict() bool {
	seen := map[string]bool{}
	for _, s := range r.Signals {
		seen[s.Level] = true
	}
	return len(seen) > 1
}

// HasStale 表示存在已过期的证据。
func (r *Risk) HasStale(now time.Time) bool {
	for _, s := range r.Signals {
		if s.Stale(now) {
			return true
		}
	}
	return false
}

// Store 是基于 JSON 文件的风险存储。
type Store struct {
	mu    sync.Mutex
	path  string
	Risks []*Risk `json:"risks"`
	seq   int
}

func LoadStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, fmt.Errorf("解析存储文件失败: %w", err)
		}
	}
	for _, r := range s.Risks {
		var n int
		if _, err := fmt.Sscanf(r.ID, "R-%d", &n); err == nil && n > s.seq {
			s.seq = n
		}
	}
	return s, nil
}

// save 将状态落盘(调用方需已持有锁)。先写临时文件再替换,避免半截文件。
func (s *Store) save() error {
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

func (s *Store) nextID() string {
	s.seq++
	return fmt.Sprintf("R-%03d", s.seq)
}

func (s *Store) findLocked(id string) *Risk {
	for _, r := range s.Risks {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// sameRisk 判断两条识别结果是否指向同一风险:
// 类别相同,且标题(可能因截断带省略号)互为前缀。
func sameRisk(a, b string) bool {
	na := strings.TrimSuffix(a, "…")
	nb := strings.TrimSuffix(b, "…")
	shorter, longer := na, nb
	if len([]rune(shorter)) > len([]rune(longer)) {
		shorter, longer = longer, shorter
	}
	return len([]rune(shorter)) >= 8 && strings.HasPrefix(longer, shorter)
}

// Upsert 将 mock 模型识别出的风险合并进存储:
// 同一风险追加新信号(并列保留),否则新建。
func (s *Store) Upsert(found []Risk) ([]*Risk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	out := make([]*Risk, 0, len(found))
	for i := range found {
		f := found[i]
		var target *Risk
		for _, r := range s.Risks {
			if r.Category == f.Category && r.Status != "ignored" && sameRisk(r.Title, f.Title) {
				target = r
				break
			}
		}
		if target == nil {
			f.ID = s.nextID()
			f.Status = "open"
			f.CreatedAt = now
			f.UpdatedAt = now
			nr := f
			s.Risks = append(s.Risks, &nr)
			target = &nr
		} else {
			target.Signals = append(target.Signals, f.Signals...)
			target.Suggestion = f.Suggestion
			target.UpdatedAt = now
			// 新证据出现时需要重新评估,已确认的回到待确认。
			if target.Status == "confirmed" {
				target.Status = "open"
				target.NeedsReconfirm = true
			}
		}
		target.Level = highestLevel(target.Signals)
		out = append(out, target)
	}
	return out, s.save()
}

func highestLevel(signals []Signal) string {
	best := "low"
	for _, s := range signals {
		if levelRank[s.Level] > levelRank[best] {
			best = s.Level
		}
	}
	return best
}

// List 返回按更新时间倒序的风险副本。
func (s *Store) List() []*Risk {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Risk, len(s.Risks))
	copy(out, s.Risks)
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

var ErrNotFound = errors.New("风险不存在")

// SetStatus 确认或忽略风险。
func (s *Store) SetStatus(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.findLocked(id)
	if r == nil {
		return ErrNotFound
	}
	r.Status = status
	r.NeedsReconfirm = false
	r.UpdatedAt = time.Now()
	return s.save()
}

// Assign 指派负责人。负责人发生变化时,风险回到待确认状态,
// 需要项目经理对新负责人重新确认。
func (s *Store) Assign(id, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.findLocked(id)
	if r == nil {
		return ErrNotFound
	}
	if r.Owner != owner {
		r.Owner = owner
		r.Status = "open"
		r.NeedsReconfirm = true
	}
	r.UpdatedAt = time.Now()
	return s.save()
}

package store

import (
	"fmt"
	"time"

	"triage/internal/model"
)

// timeNow 包级变量，测试中可替换为可控时钟。
var timeNow = time.Now

func (s *Store) teamName(id string) string {
	if t, ok := s.team(id); ok {
		return t.Name
	}
	return id
}

func confidenceText(c float64) string {
	return fmt.Sprintf("%.0f%%", c*100)
}

func (s *Store) appendHistory(r *model.Request, e model.HistoryEntry) {
	if e.At.IsZero() {
		e.At = timeNow()
	}
	r.History = append(r.History, e)
}

// DataPathForTest 返回数据文件路径，仅供测试验证持久化。
func (s *Store) DataPathForTest() string { return s.path }

// Package store persists application data as JSON files.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"weeklyreport/internal/model"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("record not found")

const (
	tasksFile    = "tasks.json"
	meetingsFile = "meetings.json"
	risksFile    = "risks.json"
	reportsFile  = "reports.json"
)

// Store is a JSON-file backed data store safe for concurrent use.
type Store struct {
	dir string
	mu  sync.RWMutex

	tasks    []model.Task
	meetings []model.Meeting
	risks    []model.Risk
	reports  map[string]model.Report

	taskSeq    int
	meetingSeq int
	riskSeq    int
	reportSeq  int
}

// New opens (or seeds) a store rooted at dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	store := &Store{dir: dir, reports: map[string]model.Report{}}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := readJSON(filepath.Join(s.dir, tasksFile), &s.tasks); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, meetingsFile), &s.meetings); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, risksFile), &s.risks); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, reportsFile), &s.reports); err != nil {
		return err
	}
	if s.reports == nil {
		s.reports = map[string]model.Report{}
	}

	// First run: seed demo data so the page is usable immediately.
	if len(s.tasks) == 0 && len(s.meetings) == 0 && len(s.risks) == 0 && len(s.reports) == 0 {
		s.seed()
		return s.persistLocked()
	}

	s.renumberSequences()
	return nil
}

// readJSON treats a missing file as an empty collection.
func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// writeJSON writes via a temp file plus rename so readers never see a
// partially written file.
func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("commit %s: %w", path, err)
	}
	return nil
}

func (s *Store) persistLocked() error {
	if err := writeJSON(filepath.Join(s.dir, tasksFile), s.tasks); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, meetingsFile), s.meetings); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, risksFile), s.risks); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, reportsFile), s.reports); err != nil {
		return err
	}
	return nil
}

func (s *Store) renumberSequences() {
	s.taskSeq = maxID("task-", s.tasks, func(task model.Task) string { return task.ID })
	s.meetingSeq = maxID("meeting-", s.meetings, func(meeting model.Meeting) string { return meeting.ID })
	s.riskSeq = maxID("risk-", s.risks, func(risk model.Risk) string { return risk.ID })
	s.reportSeq = 0
	for _, report := range s.reports {
		if numeric := idSuffix("report-", report.ID); numeric > s.reportSeq {
			s.reportSeq = numeric
		}
	}
}

// maxID returns the largest numeric id suffix among items.
func maxID[T any](prefix string, items []T, idOf func(T) string) int {
	biggest := 0
	for _, item := range items {
		if numeric := idSuffix(prefix, idOf(item)); numeric > biggest {
			biggest = numeric
		}
	}
	return biggest
}

// idSuffix parses "prefix-42" into 42; anything else yields 0.
func idSuffix(prefix, id string) int {
	rest, ok := strings.CutPrefix(id, prefix)
	if !ok {
		return 0
	}
	numeric, err := strconv.Atoi(rest)
	if err != nil {
		return 0
	}
	return numeric
}

// sortedReportIDs returns report IDs in creation order.
func sortedReportIDs(reports map[string]model.Report) []string {
	ids := make([]string, 0, len(reports))
	for id := range reports {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return reports[ids[i]].CreatedAt < reports[ids[j]].CreatedAt
	})
	return ids
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrConflict     = errors.New("revision conflict")
	ErrRevisionGone = errors.New("revision not found")
)

type Store struct {
	mu   sync.RWMutex
	path string
	data StoreData
}

func OpenStore(path string) (*Store, error) {
	store := &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		store.data = seedData()
		if err := store.persistLocked(); err != nil {
			return nil, err
		}
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &store.data); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	if store.data.Draft == nil && len(store.data.Revisions) > 0 {
		current := store.currentLocked()
		if current != nil {
			graph := CloneGraph(current.Graph)
			store.data.Draft = &graph
		}
	}
	return store, nil
}

func (s *Store) State() StoreData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneStoreData(s.data)
}

func (s *Store) Extract(source SourceInput, extractor *MockExtractor) (Graph, ExtractionRun, Diff, error) {
	graph, warnings, duration := extractor.Extract(source)
	s.mu.Lock()
	defer s.mu.Unlock()

	run := ExtractionRun{
		ID:        fmt.Sprintf("run-%d", time.Now().UnixNano()),
		Model:     extractor.Name,
		CreatedAt: time.Now().UTC(),
		Duration:  duration.Milliseconds(),
		Warnings:  warnings,
		Source:    source,
	}
	current := s.currentLocked()
	fromLabel := "空工作区"
	diff := BuildDiff(Graph{}, graph, fromLabel, "工作区")
	if current != nil {
		diff = BuildDiff(current.Graph, graph, current.Label, "工作区")
	}
	s.data.Draft = &graph
	s.data.Inputs = source
	s.data.ExtractionRuns = append(s.data.ExtractionRuns, run)
	if len(s.data.ExtractionRuns) > 20 {
		s.data.ExtractionRuns = s.data.ExtractionRuns[len(s.data.ExtractionRuns)-20:]
	}
	s.data.UpdatedAt = time.Now().UTC()
	if err := s.persistLocked(); err != nil {
		return Graph{}, run, diff, err
	}
	return graph, run, diff, nil
}

type SaveResult struct {
	Revision  *Revision
	Diff      *Diff
	Blockers  []Blocker
	Unchanged bool
}

func (s *Store) SaveGraph(baseRevisionID string, graph Graph) (SaveResult, error) {
	if err := ValidateGraph(graph); err != nil {
		return SaveResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	current := s.currentLocked()
	if current == nil {
		return SaveResult{}, ErrRevisionGone
	}
	base := s.revisionLocked(baseRevisionID)
	if base == nil {
		base = current
	}
	if base.ID != current.ID {
		return SaveResult{}, ErrConflict
	}
	draftCopy := CloneGraph(graph)
	s.data.Draft = &draftCopy
	s.data.UpdatedAt = time.Now().UTC()

	diff := BuildDiff(base.Graph, graph, base.Label, "工作区")
	blockers := validateSaveBlockers(base.Graph, graph)
	if len(blockers) > 0 {
		_ = s.persistLocked()
		return SaveResult{Blockers: blockers, Diff: &diff}, nil
	}
	if !HasDiff(diff) {
		_ = s.persistLocked()
		return SaveResult{Revision: current, Diff: &diff, Unchanged: true}, nil
	}

	version := 1
	for _, revision := range s.data.Revisions {
		if revision.Version >= version {
			version = revision.Version + 1
		}
	}
	revision := Revision{
		ID:        fmt.Sprintf("rev-%d", time.Now().UnixNano()),
		Version:   version,
		Label:     fmt.Sprintf("v%d", version),
		ParentID:  base.ID,
		CreatedAt: time.Now().UTC(),
		Summary:   summarizeDiff(diff),
		Source:    s.data.Inputs,
		Graph:     CloneGraph(graph),
	}
	s.data.Revisions = append(s.data.Revisions, revision)
	s.data.CurrentRevision = revision.ID
	s.data.Draft = &draftCopy
	if err := s.persistLocked(); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Revision: &revision, Diff: &diff}, nil
}

func validateSaveBlockers(base, next Graph) []Blocker {
	blockers := []Blocker{}
	cycleTasks, cycleEdges := FindCycle(next)
	if len(cycleTasks) > 0 {
		byID := tasksByID(next.Tasks)
		codes := make([]string, 0, len(cycleTasks))
		for _, id := range cycleTasks {
			if task, ok := byID[id]; ok {
				codes = append(codes, task.Code)
			}
		}
		blockers = append(blockers, Blocker{
			Type:       "cycle",
			Message:    "依赖关系形成循环，当前工作区不能保存为新版本",
			Cycle:      codes,
			CycleEdges: cycleEdges,
		})
	}

	diff := BuildDiff(base, next, "base", "workspace")
	if len(diff.TasksAdded)+len(diff.TasksRemoved)+len(diff.TasksChanged) > 0 {
		changed := make([]TaskRef, 0, len(diff.TasksChanged))
		for _, change := range diff.TasksChanged {
			changed = append(changed, change.After)
		}
		blockers = append(blockers, Blocker{
			Type:         "task_replacement",
			Message:      "任务集合或任务身份发生变化，不能直接覆盖当前版本",
			AddedTasks:   diff.TasksAdded,
			RemovedTasks: diff.TasksRemoved,
			ChangedTasks: changed,
		})
	}
	return blockers
}

func summarizeDiff(diff Diff) string {
	parts := []string{}
	if n := len(diff.DependenciesAdded); n > 0 {
		parts = append(parts, fmt.Sprintf("补充 %d 条依赖", n))
	}
	if n := len(diff.DependenciesRemoved); n > 0 {
		parts = append(parts, fmt.Sprintf("移除 %d 条依赖", n))
	}
	if n := len(diff.DependenciesChanged); n > 0 {
		parts = append(parts, fmt.Sprintf("调整 %d 条依赖", n))
	}
	if diff.LayoutChanged {
		parts = append(parts, "调整节点布局")
	}
	if len(parts) == 0 {
		return "保存工作区快照"
	}
	summary := parts[0]
	for i := 1; i < len(parts); i++ {
		summary += "，" + parts[i]
	}
	return summary
}

func (s *Store) Revision(id string) (Revision, *Diff, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	revision := s.revisionLocked(id)
	if revision == nil {
		return Revision{}, nil, false
	}
	result := cloneRevision(*revision)
	if revision.ParentID != "" {
		if parent := s.revisionLocked(revision.ParentID); parent != nil {
			diff := BuildDiff(parent.Graph, revision.Graph, parent.Label, revision.Label)
			return result, &diff, true
		}
	}
	return result, nil, true
}

func (s *Store) History() []RevisionSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]RevisionSummary, 0, len(s.data.Revisions))
	for i := len(s.data.Revisions) - 1; i >= 0; i-- {
		revision := s.data.Revisions[i]
		result = append(result, RevisionSummary{
			ID:          revision.ID,
			Version:     revision.Version,
			Label:       revision.Label,
			ParentID:    revision.ParentID,
			CreatedAt:   revision.CreatedAt,
			Summary:     revision.Summary,
			TaskCount:   len(revision.Graph.Tasks),
			EdgeCount:   len(revision.Graph.Dependencies),
			Requirement: revision.Source.Requirement,
		})
	}
	return result
}

func (s *Store) currentLocked() *Revision {
	return s.revisionLocked(s.data.CurrentRevision)
}

func (s *Store) revisionLocked(id string) *Revision {
	if id == "" {
		return nil
	}
	for i := range s.data.Revisions {
		if s.data.Revisions[i].ID == id {
			return &s.data.Revisions[i]
		}
	}
	return nil
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(temp, s.path)
}

func cloneStoreData(data StoreData) StoreData {
	clone := data
	clone.Revisions = make([]Revision, len(data.Revisions))
	for i, revision := range data.Revisions {
		clone.Revisions[i] = cloneRevision(revision)
	}
	clone.ExtractionRuns = append([]ExtractionRun(nil), data.ExtractionRuns...)
	if data.Draft != nil {
		draft := CloneGraph(*data.Draft)
		clone.Draft = &draft
	}
	return clone
}

func cloneRevision(revision Revision) Revision {
	revision.Graph = CloneGraph(revision.Graph)
	return revision
}

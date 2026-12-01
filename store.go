package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Store struct {
	mu     sync.Mutex
	path   string
	engine *Engine
	state  *State
}

type Mutation struct {
	Trigger string
	Reason  string
	Actor   string
}

func OpenStore(path string, now func() time.Time) (*Store, error) {
	s := &Store{
		path:   path,
		engine: NewEngine(now),
	}
	state, err := loadState(path)
	if err != nil {
		return nil, err
	}
	if state == nil {
		state = seedState(s.engine.Now())
		if err := s.writeState(state); err != nil {
			return nil, err
		}
	}
	if state.Derived == nil {
		state.Derived = make(map[string]*Derived)
	}
	s.state = state
	if err := s.sweepDueLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func loadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	return &state, nil
}

func (s *Store) writeState(state *State) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temporary state: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("commit state: %w", err)
	}
	return nil
}

func (s *Store) Snapshot() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.sweepDueLocked(); err != nil {
		return State{}, err
	}
	return *cloneState(s.state), nil
}

func (s *Store) Mutate(m Mutation, fn func(*State, time.Time) ([]string, error)) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutateLocked(m, fn)
}

func (s *Store) mutateLocked(m Mutation, fn func(*State, time.Time) ([]string, error)) (State, error) {
	now := s.engine.Now()
	working := cloneState(s.state)
	seeds, err := fn(working, now)
	if err != nil {
		return State{}, err
	}
	if len(seeds) == 0 {
		return State{}, errors.New("mutation returned no affected seeds")
	}

	start := time.Now()
	affected := Recalculate(working, seeds, now)
	working.Revision++
	for i := range working.Events {
		if working.Events[i].Revision == 0 {
			working.Events[i].Revision = working.Revision
		}
	}
	working.UpdatedAt = now
	working.Recalcs = append(working.Recalcs, RecalcRun{
		ID:         fmt.Sprintf("RC-%d", working.Revision),
		At:         now,
		Trigger:    m.Trigger,
		Reason:     m.Reason,
		Seeds:      uniqueSorted(seeds),
		Affected:   affected,
		Revision:   working.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	trimHistory(working)
	if err := s.writeState(working); err != nil {
		return State{}, err
	}
	s.state = working
	return *cloneState(working), nil
}

func (s *Store) sweepDueLocked() error {
	if s.state == nil {
		return nil
	}
	now := s.engine.Now()
	var seeds []string
	for _, action := range s.state.Actions {
		if action.Status == actionDone || action.Status == actionSuperseded {
			continue
		}
		fresh := deriveAction(action, now)
		current := s.state.Derived[action.ID]
		if current == nil || current.Health != fresh.Health || current.Overdue != fresh.Overdue {
			seeds = append(seeds, action.ID)
		}
	}
	for _, task := range s.state.FollowUps {
		if task.Status == taskDone || task.Status == taskCancelled || task.Status == taskSuperseded {
			continue
		}
		fresh := deriveFollowUp(task, now)
		current := s.state.Derived[task.ID]
		if current == nil || current.Health != fresh.Health || current.Overdue != fresh.Overdue {
			seeds = append(seeds, task.ID)
		}
	}
	if len(seeds) == 0 {
		return nil
	}
	_, err := s.mutateLocked(Mutation{
		Trigger: "date_sweep",
		Reason:  "按截止日期重算逾期与临期状态",
		Actor:   "scheduler",
	}, func(st *State, _ time.Time) ([]string, error) {
		return seeds, nil
	})
	return err
}

func cloneState(st *State) *State {
	data, err := json.Marshal(st)
	if err != nil {
		panic(err)
	}
	var clone State
	if err := json.Unmarshal(data, &clone); err != nil {
		panic(err)
	}
	if clone.Derived == nil {
		clone.Derived = make(map[string]*Derived)
	}
	return &clone
}

func trimHistory(st *State) {
	const maxEvents = 500
	const maxRecalcs = 80
	if len(st.Events) > maxEvents {
		st.Events = append([]Event(nil), st.Events[len(st.Events)-maxEvents:]...)
	}
	if len(st.Recalcs) > maxRecalcs {
		st.Recalcs = append([]RecalcRun(nil), st.Recalcs[len(st.Recalcs)-maxRecalcs:]...)
	}
}

func uniqueSorted(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sortStrings(out)
	return out
}

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func nextID(st *State, prefix string) string {
	max := 0
	consider := func(id string) {
		if !strings.HasPrefix(id, prefix+"-") {
			return
		}
		n, err := strconv.Atoi(strings.TrimPrefix(id, prefix+"-"))
		if err == nil && n > max {
			max = n
		}
	}
	for _, d := range st.Decisions {
		consider(d.ID)
	}
	for _, a := range st.Actions {
		consider(a.ID)
	}
	for _, t := range st.FollowUps {
		consider(t.ID)
	}
	for _, a := range st.Actions {
		for _, evidence := range a.Evidence {
			consider(evidence.ID)
		}
	}
	return fmt.Sprintf("%s-%03d", prefix, max+1)
}

func appendEvent(st *State, now time.Time, kind, entityType, entityID, actor, summary, detail string) {
	st.Events = append(st.Events, Event{
		ID:         fmt.Sprintf("EVT-%d-%d", now.UnixNano(), len(st.Events)+1),
		At:         now,
		Kind:       kind,
		EntityType: entityType,
		EntityID:   entityID,
		Actor:      actor,
		Summary:    summary,
		Detail:     detail,
	})
}

func actionStatusChange(st *State, action *Action, to, actor, reason string, now time.Time) bool {
	if action.Status == to {
		return false
	}
	action.StatusHistory = append(action.StatusHistory, StatusChange{
		From: action.Status, To: to, At: now, Actor: actor, Reason: reason,
	})
	action.Status = to
	action.UpdatedAt = now
	if to == actionDone {
		completed := now
		action.CompletedAt = &completed
	} else {
		action.CompletedAt = nil
	}
	return true
}

func decisionStatusChange(st *State, decision *Decision, to, actor, reason string, now time.Time) bool {
	if decision.Status == to {
		return false
	}
	decision.StatusHistory = append(decision.StatusHistory, StatusChange{
		From: decision.Status, To: to, At: now, Actor: actor, Reason: reason,
	})
	decision.Status = to
	decision.UpdatedAt = now
	return true
}

func followUpStatusChange(task *FollowUp, to, actor, reason string, now time.Time) bool {
	if task.Status == to {
		return false
	}
	task.StatusHistory = append(task.StatusHistory, StatusChange{
		From: task.Status, To: to, At: now, Actor: actor, Reason: reason,
	})
	task.Status = to
	task.UpdatedAt = now
	return true
}

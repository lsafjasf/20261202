package delegation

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

const modelName = "Local Mock · ResponsibilityRank v2"

var (
	ErrTaskNotFound    = errors.New("task not found")
	ErrRecordNotFound  = errors.New("delegation record not found")
	ErrMemberNotFound  = errors.New("member not found")
	ErrManagerNotFound = errors.New("manager not found")
	ErrInvalidAction   = errors.New("invalid action")
)

type ConflictError struct {
	Code       string      `json:"code"`
	Message    string      `json:"message"`
	Task       *Task       `json:"task,omitempty"`
	Member     *Member     `json:"member,omitempty"`
	Suggestion *Suggestion `json:"suggestion,omitempty"`
}

func (e *ConflictError) Error() string {
	return e.Message
}

type DelegateRequest struct {
	Action                string `json:"action"`
	ActorID               string `json:"actorId"`
	CandidateID           string `json:"candidateId"`
	ExpectedTaskVersion   int    `json:"expectedTaskVersion"`
	ExpectedStateRevision int64  `json:"expectedStateRevision"`
	Note                  string `json:"note"`
}

type UndoRequest struct {
	ActorID string `json:"actorId"`
	Note    string `json:"note"`
}

type MemberRoleRequest struct {
	ActorID               string   `json:"actorId"`
	Responsibilities      []string `json:"responsibilities"`
	ExpectedMemberVersion int      `json:"expectedMemberVersion"`
}

type MemberLoadRequest struct {
	ActorID               string `json:"actorId"`
	RecentTasks           int    `json:"recentTasks"`
	ActiveTasks           int    `json:"activeTasks"`
	ExpectedMemberVersion int    `json:"expectedMemberVersion"`
}

type Bootstrap struct {
	StateRevision int64        `json:"stateRevision"`
	ServerTime    string       `json:"serverTime"`
	Managers      []Manager    `json:"managers"`
	Members       []Member     `json:"members"`
	Tasks         []Task       `json:"tasks"`
	Delegations   []Delegation `json:"delegations"`
	Events        []Event      `json:"events"`
	Metrics       Metrics      `json:"metrics"`
}

type DelegationResult struct {
	Delegation    Delegation `json:"delegation"`
	Task          Task       `json:"task"`
	StateRevision int64      `json:"stateRevision"`
	Member        *Member    `json:"member,omitempty"`
}

type Service struct {
	mu    sync.Mutex
	path  string
	state State
	now   func() time.Time
}

func NewService(path string) (*Service, error) {
	s := &Service{path: path, now: time.Now}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := s.loadSeed(); err != nil {
			return nil, err
		}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read data file: %w", err)
	}
	if err := json.Unmarshal(raw, &s.state); err != nil {
		return nil, fmt.Errorf("decode data file: %w", err)
	}
	if err := validateState(&s.state); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *Service) loadSeed() error {
	var state State
	if err := json.Unmarshal(seedJSON, &state); err != nil {
		return fmt.Errorf("decode seed: %w", err)
	}
	if err := validateState(&state); err != nil {
		return fmt.Errorf("validate seed: %w", err)
	}
	s.state = state
	return nil
}

func validateState(state *State) error {
	if state.Revision <= 0 {
		return errors.New("state revision must be positive")
	}
	ids := make(map[string]bool)
	for _, task := range state.Tasks {
		if task.ID == "" || task.Version <= 0 {
			return fmt.Errorf("task %q has invalid id or version", task.Code)
		}
		if ids[task.ID] {
			return fmt.Errorf("duplicate task id %q", task.ID)
		}
		ids[task.ID] = true
	}
	return nil
}

func (s *Service) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Service) Bootstrap() Bootstrap {
	s.mu.Lock()
	defer s.mu.Unlock()
	delegations := append([]Delegation(nil), s.state.Delegations...)
	sortDelegations(delegations)
	return Bootstrap{
		StateRevision: s.state.Revision,
		ServerTime:    s.stamp(),
		Managers:      append([]Manager(nil), s.state.Managers...),
		Members:       append([]Member(nil), s.state.Members...),
		Tasks:         append([]Task(nil), s.state.Tasks...),
		Delegations:   delegations,
		Events:        append([]Event(nil), s.state.Events...),
		Metrics:       s.metricsLocked(),
	}
}

func (s *Service) metricsLocked() Metrics {
	now := s.now()
	today := now.Format("2006-01-02")
	m := Metrics{ConflictPrevented: s.state.ConflictPrevented}
	for _, task := range s.state.Tasks {
		if task.Status == "pending" {
			m.PendingTasks++
			if task.Priority == "P0" || task.Priority == "P1" {
				m.UrgentTasks++
			}
		}
	}
	for _, record := range s.state.Delegations {
		recordTime, err := time.Parse(time.RFC3339, record.CreatedAt)
		if err != nil || recordTime.In(now.Location()).Format("2006-01-02") != today {
			continue
		}
		switch record.Action {
		case "accept", "reassign":
			m.DelegatedToday++
		case "cancel":
			m.CancelledToday++
		}
	}
	for _, record := range s.state.Delegations {
		if record.Status == "undone" {
			m.UndoneRecords++
		}
	}
	return m
}

func (s *Service) stamp() string {
	return s.now().Format(time.RFC3339)
}

func (s *Service) managerLocked(id string) (Manager, error) {
	for _, manager := range s.state.Managers {
		if manager.ID == id {
			return manager, nil
		}
	}
	return Manager{}, ErrManagerNotFound
}

func (s *Service) taskIndexLocked(id string) int {
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == id || s.state.Tasks[i].Code == id {
			return i
		}
	}
	return -1
}

func (s *Service) memberIndexLocked(id string) int {
	for i := range s.state.Members {
		if s.state.Members[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Service) recordConflictLocked(code, message string, task *Task, member *Member, suggestion *Suggestion) error {
	s.state.ConflictPrevented++
	_ = s.saveLocked()
	return &ConflictError{
		Code:       code,
		Message:    message,
		Task:       task,
		Member:     member,
		Suggestion: suggestion,
	}
}

func cloneTask(task Task) *Task {
	copyTask := task
	copyTask.Skills = append([]string(nil), task.Skills...)
	return &copyTask
}

func cloneMember(member Member) *Member {
	copyMember := member
	copyMember.Responsibilities = append([]string(nil), member.Responsibilities...)
	copyMember.Skills = append([]string(nil), member.Skills...)
	return &copyMember
}

func cloneSuggestion(suggestion Suggestion) *Suggestion {
	clone := suggestion
	clone.Task = *cloneTask(suggestion.Task)
	clone.Candidates = append([]Candidate(nil), suggestion.Candidates...)
	for i := range clone.Candidates {
		clone.Candidates[i].MatchedResponsibilities = append([]string(nil), suggestion.Candidates[i].MatchedResponsibilities...)
		clone.Candidates[i].MatchedSkills = append([]string(nil), suggestion.Candidates[i].MatchedSkills...)
		clone.Candidates[i].Reasons = append([]string(nil), suggestion.Candidates[i].Reasons...)
	}
	return &clone
}

func sortDelegations(records []Delegation) {
	sort.SliceStable(records, func(i, j int) bool {
		left, leftErr := time.Parse(time.RFC3339, records[i].CreatedAt)
		right, rightErr := time.Parse(time.RFC3339, records[j].CreatedAt)
		if leftErr == nil && rightErr == nil {
			return left.After(right)
		}
		return records[i].CreatedAt > records[j].CreatedAt
	})
}

package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"proofread/internal/proofread"
)

const schemaVersion = 1

type Data struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Document      proofread.Document  `json:"document"`
	Issues        []proofread.Issue   `json:"issues"`
	Archived      []proofread.Issue   `json:"archived,omitempty"`
	CheckRun      *proofread.CheckRun `json:"checkRun,omitempty"`
	UpdatedAt     string              `json:"updatedAt"`
}

type Store struct {
	mu    sync.Mutex
	path  string
	data  Data
	model proofread.Model
}

func Open(path string, model proofread.Model) (*Store, error) {
	s := &Store{path: path, model: model}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = Data{
			SchemaVersion: schemaVersion,
			Document:      seedDocument(),
			UpdatedAt:     proofread.Now(),
		}
		if err := s.runCheckLocked(); err != nil {
			return nil, err
		}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("store file %s is empty", path)
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	if s.data.SchemaVersion == 0 {
		s.data.SchemaVersion = schemaVersion
	}
	if s.data.Document.ID == "" {
		s.data.Document.ID = "doc_winter_release"
	}
	if s.data.Document.Text == "" && s.data.Document.Title == "" {
		s.data.Document = seedDocument()
	}
	if s.data.CheckRun == nil {
		if err := s.runCheckLocked(); err != nil {
			return nil, err
		}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Report() proofread.Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reportLocked()
}

func (s *Store) Document() proofread.Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Document
}

func (s *Store) SetDocument(title, text string) (proofread.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	if title != "" && title != s.data.Document.Title {
		s.data.Document.Title = title
		changed = true
	}
	if text != s.data.Document.Text {
		s.data.Document.Text = text
		changed = true
	}
	if changed {
		s.data.Document.Version++
		s.data.Document.UpdatedAt = proofread.Now()
		s.data.UpdatedAt = proofread.Now()
		if err := s.saveLocked(); err != nil {
			return proofread.Report{}, err
		}
	}
	return s.reportLocked(), nil
}

func (s *Store) Check(text string) (proofread.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if text != s.data.Document.Text {
		s.data.Document.Text = text
		s.data.Document.Version++
		s.data.Document.UpdatedAt = proofread.Now()
	}
	if err := s.runCheckLocked(); err != nil {
		return proofread.Report{}, err
	}
	if err := s.saveLocked(); err != nil {
		return proofread.Report{}, err
	}
	return s.reportLocked(), nil
}

func (s *Store) Reset() (proofread.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = Data{
		SchemaVersion: schemaVersion,
		Document:      seedDocument(),
		UpdatedAt:     proofread.Now(),
	}
	if err := s.runCheckLocked(); err != nil {
		return proofread.Report{}, err
	}
	if err := s.saveLocked(); err != nil {
		return proofread.Report{}, err
	}
	return s.reportLocked(), nil
}

func (s *Store) Action(issueID, action, note string) (proofread.Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i := range s.data.Issues {
		if s.data.Issues[i].ID == issueID {
			index = i
			break
		}
	}
	if index < 0 {
		return proofread.Issue{}, os.ErrNotExist
	}
	issue := &s.data.Issues[index]
	now := proofread.Now()
	actor := s.data.Document.Author
	if actor == "" {
		actor = "作者"
	}

	switch action {
	case "accept":
		issue.Status = proofread.StatusAccepted
		appendHistory(issue, proofread.HistoryEvent{
			At: now, Actor: actor, Action: "accept", RuleID: issue.Rules[0].RuleID,
			Summary: fmt.Sprintf("接受主规则「%s」的校对建议。", issue.Title),
		})
	case "ignore":
		issue.Status = proofread.StatusIgnored
		appendHistory(issue, proofread.HistoryEvent{
			At: now, Actor: actor, Action: "ignore", RuleID: issue.Rules[0].RuleID,
			Summary: "作者忽略该问题，保留原文。",
		})
	case "reopen":
		issue.Status = proofread.StatusOpen
		appendHistory(issue, proofread.HistoryEvent{
			At: now, Actor: actor, Action: "reopen", RuleID: issue.Rules[0].RuleID,
			Summary: "作者重新打开该问题，待再次处理。",
		})
	case "note":
		note = strings.TrimSpace(note)
		if note == "" {
			return proofread.Issue{}, fmt.Errorf("note cannot be empty")
		}
		issue.Note = note
		appendHistory(issue, proofread.HistoryEvent{
			At: now, Actor: actor, Action: "note", Note: note,
			Summary: "作者添加备注。",
		})
	default:
		return proofread.Issue{}, fmt.Errorf("unsupported action %q", action)
	}
	issue.UpdatedAt = now
	s.data.UpdatedAt = now
	if err := s.saveLocked(); err != nil {
		return proofread.Issue{}, err
	}
	return *issue, nil
}

func (s *Store) runCheckLocked() error {
	started := time.Now()
	text := s.data.Document.Text
	findings := s.model.Analyze(text)
	issues := proofread.MergeFindings(text, findings)
	issues = preserveIssueHistory(issues, s.data.Issues)
	s.archiveMissingLocked(issues)
	s.data.Issues = issues
	s.data.CheckRun = &proofread.CheckRun{
		ID:               newID("chk"),
		Model:            s.model.Info().Name,
		StartedAt:        started.UTC().Format(time.RFC3339Nano),
		FinishedAt:       proofread.Now(),
		DurationMS:       time.Since(started).Milliseconds(),
		RuleCount:        len(proofread.RuleCatalog),
		RawFindingCount:  len(findings),
		MergedIssueCount: len(issues),
	}
	s.data.UpdatedAt = proofread.Now()
	return nil
}

func (s *Store) archiveMissingLocked(current []proofread.Issue) {
	currentIDs := make(map[string]bool, len(current))
	for _, issue := range current {
		currentIDs[issue.ID] = true
	}
	for _, old := range s.data.Issues {
		if currentIDs[old.ID] {
			continue
		}
		if len(old.History) == 0 || old.History[len(old.History)-1].Action != "archived" {
			old.History = append(old.History, proofread.HistoryEvent{
				ID: newID("evt"), At: proofread.Now(), Actor: "系统", Action: "archived",
				Summary: "重新校对后该问题不再出现，已移入历史归档。",
			})
		}
		replaced := false
		for i := range s.data.Archived {
			if s.data.Archived[i].ID == old.ID {
				s.data.Archived[i] = old
				replaced = true
				break
			}
		}
		if !replaced {
			s.data.Archived = append(s.data.Archived, old)
		}
	}
	if len(s.data.Archived) > 300 {
		s.data.Archived = s.data.Archived[len(s.data.Archived)-300:]
	}
}

func preserveIssueHistory(current, previous []proofread.Issue) []proofread.Issue {
	byID := make(map[string]proofread.Issue, len(previous))
	for _, issue := range previous {
		byID[issue.ID] = issue
	}
	for i := range current {
		old, ok := byID[current[i].ID]
		if !ok {
			continue
		}
		current[i].Status = old.Status
		current[i].Note = old.Note
		current[i].CreatedAt = old.CreatedAt
		current[i].History = append([]proofread.HistoryEvent(nil), old.History...)
		if proofread.RuleSignature(old.Rules) != proofread.RuleSignature(current[i].Rules) {
			event := current[i].History[0]
			event.ID = newID("evt")
			event.At = proofread.Now()
			event.Summary = "重新校对后规则命中发生变化，已更新问题内容并保留此前处理记录。"
			current[i].History = append(current[i].History, event)
		}
		current[i].UpdatedAt = proofread.Now()
	}
	return current
}

func appendHistory(issue *proofread.Issue, event proofread.HistoryEvent) {
	event.ID = newID("evt")
	issue.History = append(issue.History, event)
}

func (s *Store) reportLocked() proofread.Report {
	issues := cloneIssues(s.data.Issues)
	stats := proofread.BuildStats(issues)
	report := proofread.Report{
		Document:   s.data.Document,
		Issues:     issues,
		Stats:      stats,
		Categories: proofread.Categories,
		Rules:      proofread.RuleCatalog,
		Model:      s.model.Info(),
	}
	if s.data.CheckRun != nil {
		run := *s.data.CheckRun
		report.CheckRun = &run
	}
	return report
}

func cloneIssues(src []proofread.Issue) []proofread.Issue {
	out := make([]proofread.Issue, len(src))
	for i, issue := range src {
		out[i] = issue
		out[i].Rules = append([]proofread.Finding(nil), issue.Rules...)
		out[i].History = append([]proofread.HistoryEvent(nil), issue.History...)
	}
	return out
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

func newID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

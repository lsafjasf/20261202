package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
)

const (
	maxImportRunes   = 120_000
	maxSummaryRunes  = 20_000
	maxMaterialTitle = 160
	maxReasonRunes   = 1_000
)

type ImportRequest struct {
	Title       string `json:"title"`
	SessionDate string `json:"sessionDate"`
	ChapterHint string `json:"chapterHint"`
	Text        string `json:"text"`
}

type ImportOutcome struct {
	ImportID      string    `json:"importId"`
	VersionCount  int       `json:"versionCount"`
	NewConceptIDs []string  `json:"newConceptIds"`
	ConflictCount int       `json:"conflictCount"`
	SavedAt       time.Time `json:"savedAt"`
}

type Service struct {
	mu    sync.Mutex
	store *Store
	state *State
	now   func() time.Time
	model MockModel
}

func NewService(store *Store) (*Service, error) {
	state, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &Service{
		store: store,
		state: state,
		now:   func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Service) View() StateView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return buildView(s.state)
}

func (s *Service) Import(req ImportRequest) (StateView, ImportOutcome, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return StateView{}, ImportOutcome{}, fmt.Errorf("%w: 课堂记录不能为空", ErrInvalid)
	}
	if utf8.RuneCountInString(text) > maxImportRunes {
		return StateView{}, ImportOutcome{}, fmt.Errorf("%w: 课堂记录不能超过 %d 字", ErrInvalid, maxImportRunes)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	working, err := cloneState(s.state)
	if err != nil {
		return StateView{}, ImportOutcome{}, err
	}
	now := s.now()
	draft := s.model.Analyze(text)
	if len(draft.Concepts) == 0 {
		return StateView{}, ImportOutcome{}, fmt.Errorf("%w: 模型没有识别出概念", ErrInvalid)
	}
	if hint := strings.TrimSpace(req.ChapterHint); hint != "" {
		for index := range draft.Concepts {
			if draft.Concepts[index].Chapter == "" || draft.Concepts[index].Chapter == "未分章" {
				draft.Concepts[index].Chapter = hint
			}
		}
	}

	record := ImportRecord{
		ID:           newID("import"),
		Title:        importTitle(req.Title, now),
		SessionDate:  strings.TrimSpace(req.SessionDate),
		ChapterHint:  strings.TrimSpace(req.ChapterHint),
		RawText:      text,
		Model:        MockModelName,
		ModelVersion: MockModelVersion,
		CreatedAt:    now,
		ConceptIDs:   []string{},
	}

	newIDs, conflicts := mergeDraft(working, draft, &record, now)
	record.ConflictCount = conflicts
	working.Imports = append(working.Imports, record)
	working.UpdatedAt = now

	if err := s.store.Save(working); err != nil {
		return StateView{}, ImportOutcome{}, err
	}
	s.state = working

	view := buildView(working)
	return view, ImportOutcome{
		ImportID:      record.ID,
		VersionCount:  len(draft.Concepts),
		NewConceptIDs: newIDs,
		ConflictCount: conflicts,
		SavedAt:       now,
	}, nil
}

func (s *Service) UpdateSummary(conceptID, summary string) (StateView, error) {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return StateView{}, fmt.Errorf("%w: 摘要不能为空", ErrInvalid)
	}
	if utf8.RuneCountInString(summary) > maxSummaryRunes {
		return StateView{}, fmt.Errorf("%w: 摘要不能超过 %d 字", ErrInvalid, maxSummaryRunes)
	}

	return s.mutate(func(state *State, now time.Time) error {
		concept := findConcept(state, conceptID)
		if concept == nil {
			return fmt.Errorf("%w: 概念不存在", ErrNotFound)
		}
		if concept.Summary == summary {
			return nil
		}
		concept.SummaryHistory = append(concept.SummaryHistory, SummaryEdit{
			Previous: concept.Summary,
			Next:     summary,
			EditedAt: now,
		})
		concept.Summary = summary
		concept.SummaryOrigin = "manual"
		concept.SummaryEditedAt = &now
		concept.UpdatedAt = now
		return nil
	})
}

func (s *Service) SetHighlight(conceptID string, active bool, reason string) (StateView, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		return StateView{}, fmt.Errorf("%w: 原因不能超过 %d 字", ErrInvalid, maxReasonRunes)
	}

	return s.mutate(func(state *State, now time.Time) error {
		concept := findConcept(state, conceptID)
		if concept == nil {
			return fmt.Errorf("%w: 概念不存在", ErrNotFound)
		}
		if concept.Highlighted == active {
			return nil
		}
		action := "unmarked"
		if active {
			action = "marked"
		}
		concept.Highlighted = active
		concept.HighlightAudit = append(concept.HighlightAudit, HighlightAudit{
			ID:        newID("audit"),
			Action:    action,
			Reason:    reason,
			CreatedAt: now,
		})
		concept.UpdatedAt = now
		return nil
	})
}

func (s *Service) AddMaterial(title, kind, url, citation, chapter string) (StateView, Material, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StateView{}, Material{}, fmt.Errorf("%w: 资料标题不能为空", ErrInvalid)
	}
	if utf8.RuneCountInString(title) > maxMaterialTitle {
		return StateView{}, Material{}, fmt.Errorf("%w: 资料标题过长", ErrInvalid)
	}

	var created Material
	view, err := s.mutate(func(state *State, now time.Time) error {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			kind = "课程资料"
		}
		created = Material{
			ID:        newID("material"),
			Title:     title,
			Kind:      kind,
			URL:       strings.TrimSpace(url),
			Citation:  strings.TrimSpace(citation),
			Chapter:   strings.TrimSpace(chapter),
			CreatedAt: now,
		}
		state.Materials = append(state.Materials, created)
		return nil
	})
	return view, created, err
}

func (s *Service) SetMaterialLink(conceptID, materialID string, linked bool) (StateView, error) {
	return s.mutate(func(state *State, now time.Time) error {
		concept := findConcept(state, conceptID)
		if concept == nil {
			return fmt.Errorf("%w: 概念不存在", ErrNotFound)
		}
		if findMaterial(state, materialID) == nil {
			return fmt.Errorf("%w: 课程资料不存在", ErrNotFound)
		}

		for index := range concept.MaterialLinks {
			if concept.MaterialLinks[index].MaterialID != materialID {
				continue
			}
			link := &concept.MaterialLinks[index]
			if link.Active == linked {
				return nil
			}
			link.Active = linked
			if linked {
				link.LinkedAt = now
				link.UnlinkedAt = nil
			} else {
				link.UnlinkedAt = &now
			}
			concept.UpdatedAt = now
			return nil
		}
		if !linked {
			return nil
		}
		concept.MaterialLinks = append(concept.MaterialLinks, MaterialLink{
			MaterialID: materialID,
			Active:     true,
			LinkedAt:   now,
		})
		concept.UpdatedAt = now
		return nil
	})
}

func (s *Service) SetChecklistDone(conceptID, itemID string, done bool) (StateView, error) {
	return s.mutate(func(state *State, now time.Time) error {
		concept := findConcept(state, conceptID)
		if concept == nil {
			return fmt.Errorf("%w: 概念不存在", ErrNotFound)
		}
		for index := range concept.Checklist {
			item := &concept.Checklist[index]
			if item.ID != itemID {
				continue
			}
			if item.Done == done {
				return nil
			}
			item.Done = done
			if done {
				item.CompletedAt = &now
			} else {
				item.CompletedAt = nil
			}
			concept.UpdatedAt = now
			return nil
		}
		return fmt.Errorf("%w: 复习项不存在", ErrNotFound)
	})
}

func (s *Service) RenameCourse(name string) (StateView, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return StateView{}, fmt.Errorf("%w: 课程名称需为 1-80 字", ErrInvalid)
	}
	return s.mutate(func(state *State, now time.Time) error {
		state.Course.Name = name
		return nil
	})
}

func (s *Service) AcknowledgeConflict(conceptID, conflictID string) (StateView, error) {
	return s.mutate(func(state *State, now time.Time) error {
		concept := findConcept(state, conceptID)
		if concept == nil {
			return fmt.Errorf("%w: 概念不存在", ErrNotFound)
		}
		for index := range concept.Conflicts {
			conflict := &concept.Conflicts[index]
			if conflict.ID != conflictID {
				continue
			}
			if conflict.AcknowledgedAt == nil {
				conflict.AcknowledgedAt = &now
				concept.UpdatedAt = now
			}
			return nil
		}
		return fmt.Errorf("%w: 冲突不存在", ErrNotFound)
	})
}

func (s *Service) mutate(fn func(*State, time.Time) error) (StateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	working, err := cloneState(s.state)
	if err != nil {
		return StateView{}, err
	}
	now := s.now()
	if err := fn(working, now); err != nil {
		return StateView{}, err
	}
	working.UpdatedAt = now
	if err := s.store.Save(working); err != nil {
		return StateView{}, err
	}
	s.state = working
	return buildView(working), nil
}

func cloneState(state *State) (*State, error) {
	data, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("clone state: %w", err)
	}
	var clone State
	if err := json.Unmarshal(data, &clone); err != nil {
		return nil, fmt.Errorf("clone state: %w", err)
	}
	return &clone, nil
}

func findConcept(state *State, id string) *Concept {
	for _, concept := range state.Concepts {
		if concept.ID == id {
			return concept
		}
	}
	return nil
}

func findMaterial(state *State, id string) *Material {
	for index := range state.Materials {
		if state.Materials[index].ID == id {
			return &state.Materials[index]
		}
	}
	return nil
}

func importTitle(value string, now time.Time) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "课堂记录 " + now.In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02 15:04")
	}
	runes := []rune(value)
	if len(runes) > 120 {
		value = string(runes[:120])
	}
	return value
}

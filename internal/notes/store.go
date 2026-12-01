package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Store struct {
	path string
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Load() (*State, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return newState(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	normalizeState(&state)
	return &state, nil
}

func (s *Store) Save(state *State) error {
	if state == nil {
		return errors.New("state is nil")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".notes-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("protect temporary state: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func newState() *State {
	return &State{
		SchemaVersion: SchemaVersion,
		Course: Course{
			ID:   newID("course"),
			Name: "我的课程",
		},
		Imports:   []ImportRecord{},
		Concepts:  []*Concept{},
		Materials: []Material{},
	}
}

func normalizeState(state *State) {
	if state.SchemaVersion == 0 {
		state.SchemaVersion = SchemaVersion
	}
	if state.Course.ID == "" {
		state.Course.ID = newID("course")
	}
	if state.Course.Name == "" {
		state.Course.Name = "我的课程"
	}
	if state.Imports == nil {
		state.Imports = []ImportRecord{}
	}
	if state.Concepts == nil {
		state.Concepts = []*Concept{}
	}
	if state.Materials == nil {
		state.Materials = []Material{}
	}
	for _, concept := range state.Concepts {
		normalizeConcept(concept)
	}
}

func normalizeConcept(concept *Concept) {
	if concept == nil {
		return
	}
	if concept.Versions == nil {
		concept.Versions = []ConceptVersion{}
	}
	if concept.SummaryHistory == nil {
		concept.SummaryHistory = []SummaryEdit{}
	}
	if concept.Examples == nil {
		concept.Examples = []ContentItem{}
	}
	if concept.ReviewQuestions == nil {
		concept.ReviewQuestions = []ContentItem{}
	}
	if concept.Checklist == nil {
		concept.Checklist = []ChecklistItem{}
	}
	if concept.Sources == nil {
		concept.Sources = []Source{}
	}
	if concept.MaterialLinks == nil {
		concept.MaterialLinks = []MaterialLink{}
	}
	if concept.Conflicts == nil {
		concept.Conflicts = []Conflict{}
	}
	if concept.HighlightAudit == nil {
		concept.HighlightAudit = []HighlightAudit{}
	}
}

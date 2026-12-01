// Package store persists agendas as indented JSON files under <dataDir>/agendas.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"meeting-agenda/internal/agenda"
)

// ErrNotFound is returned when an agenda id has no JSON file.
var ErrNotFound = errors.New("agenda not found")

// Store is a mutex-protected JSON file store.
type Store struct {
	dir string
	mu  sync.RWMutex
}

// New creates the store directory layout.
func New(dataDir string) (*Store, error) {
	agendaDir := filepath.Join(dataDir, "agendas")
	if err := os.MkdirAll(agendaDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir %q: %w", agendaDir, err)
	}
	return &Store{dir: agendaDir}, nil
}

func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-' || r == '_':
		default:
			return false
		}
	}
	return true
}

func (s *Store) path(id string) (string, error) {
	if !validID(id) {
		return "", fmt.Errorf("invalid agenda id %q", id)
	}
	return filepath.Join(s.dir, id+".json"), nil
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "ag_" + time.Now().Format("20060102T150405") + "_" + hex.EncodeToString(b)
}

// Save upserts an agenda as JSON. The first save assigns an id; subsequent
// saves keep CreatedAt and increment Version. Writes are atomic via
// temp-file + rename so a failed write never corrupts the previous state.
func (s *Store) Save(a *agenda.Agenda) (*agenda.Agenda, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Format(time.RFC3339)
	if strings.TrimSpace(a.ID) == "" {
		a.ID = newID()
		a.CreatedAt = now
		a.Version = 1
	} else {
		p, err := s.path(a.ID)
		if err != nil {
			return nil, err
		}
		if existing, err := s.readLocked(p); err == nil {
			a.CreatedAt = existing.CreatedAt
			a.Version = existing.Version + 1
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		} else {
			a.CreatedAt = now
			a.Version = 1
		}
	}
	a.UpdatedAt = now
	a.SavedAt = now

	p, err := s.path(a.ID)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ".tmp-"+a.ID+"-*.json")
	if err != nil {
		return nil, fmt.Errorf("create temp state file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("write temp state: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpName, p); err != nil {
		return nil, fmt.Errorf("commit JSON state: %w", err)
	}
	return a, nil
}

func (s *Store) readLocked(p string) (*agenda.Agenda, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var a agenda.Agenda
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	return &a, nil
}

// Get loads one agenda.
func (s *Store) Get(id string) (*agenda.Agenda, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, err := s.path(id)
	if err != nil {
		return nil, err
	}
	return s.readLocked(p)
}

// List returns saved agenda summaries, newest updated first.
func (s *Store) List() ([]agenda.Summary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	summaries := make([]agenda.Summary, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".tmp-") {
			continue
		}
		a, err := s.readLocked(filepath.Join(s.dir, e.Name()))
		if err != nil {
			continue // skip unreadable state files rather than fail the list
		}
		summaries = append(summaries, agenda.Summary{
			ID:          a.ID,
			Title:       a.Title,
			GoalID:      a.GoalID,
			GoalLabel:   a.GoalLabel,
			TotalMin:    a.TotalMin,
			PlannedMin:  a.PlannedMin,
			OvertimeMin: a.OvertimeMin,
			ItemCount:   len(a.Items),
			SavedAt:     a.SavedAt,
			UpdatedAt:   a.UpdatedAt,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt > summaries[j].UpdatedAt
	})
	return summaries, nil
}

// Delete removes an agenda JSON file.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

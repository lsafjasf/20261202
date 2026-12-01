// Package store persists the application state as a single JSON document and
// appends every audit event as JSON Lines. Writes are atomic (temp file +
// rename) and guarded by a mutex.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"goalflow/internal/domain"
)

// Store is a file-backed repository.
type Store struct {
	path      string
	auditPath string
	mu        sync.Mutex
	db        domain.DB
}

// ErrNotFound is returned when an entity does not exist.
var ErrNotFound = errors.New("not found")

// Open loads (or creates) the JSON store at dataDir/store.json.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		path:      filepath.Join(dataDir, "store.json"),
		auditPath: filepath.Join(dataDir, "audit.jsonl"),
	}
	raw, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.db); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.path, err)
		}
		if s.db.Seq == nil {
			s.db.Seq = map[string]int{}
		}
	case errors.Is(err, os.ErrNotExist):
		s.db = domain.DB{Seq: map[string]int{}}
	default:
		return nil, fmt.Errorf("read store: %w", err)
	}
	return s, nil
}

// DBPath returns the JSON document path (for diagnostics/UI).
func (s *Store) DBPath() string { return s.path }

// AuditPath returns the append-only audit log path.
func (s *Store) AuditPath() string { return s.auditPath }

// Read runs fn against a copy-safe view of the database. The callback must
// not retain pointers into the DB after it returns.
func (s *Store) Read(fn func(*domain.DB)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.db)
}

// Update runs fn against the live DB and persists it atomically when fn
// returns nil. If fn returns an error, no write happens.
func (s *Store) Update(fn func(*domain.DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.db); err != nil {
		return err
	}
	return s.persistLocked()
}

// Replace overwrites the whole document (used by reset/seeding).
func (s *Store) Replace(db domain.DB) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if db.Seq == nil {
		db.Seq = map[string]int{}
	}
	s.db = db
	return s.persistLocked()
}

// AppendAudit appends one event line to the JSONL audit trail.
func (s *Store) AppendAudit(ev domain.ChangeEvent) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.auditPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReadAudit returns all audit JSONL events (newest first is not guaranteed;
// callers sort as needed).
func (s *Store) ReadAudit() ([]domain.ChangeEvent, error) {
	raw, err := os.ReadFile(s.auditPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.ChangeEvent
	for _, line := range splitLines(raw) {
		if len(line) == 0 {
			continue
		}
		var ev domain.ChangeEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		out = append(out, ev)
	}
	return out, nil
}

// ResetAudit truncates the audit log (used by demo reset).
func (s *Store) ResetAudit() error {
	return os.WriteFile(s.auditPath, nil, 0o644)
}

// NextID allocates a prefixed sequential id, e.g. NextID(db, "evt") -> "evt-1".
func NextID(db *domain.DB, prefix string) string {
	db.Seq[prefix]++
	return fmt.Sprintf("%s-%d", prefix, db.Seq[prefix])
}

func (s *Store) persistLocked() error {
	raw, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return nil
}

func splitLines(b []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			lines = append(lines, b[start:i])
			start = i + 1
		}
	}
	if start < len(b) {
		lines = append(lines, b[start:])
	}
	return lines
}

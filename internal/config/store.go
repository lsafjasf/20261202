package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Store loads and persists prompt configuration from plain JSON files.
type Store struct {
	mu       sync.RWMutex
	dataDir  string
	registry *Registry
	configs  map[string]*LocaleConfig
	changes  []ChangeRecord
}

func NewStore(dataDir string) (*Store, error) {
	s := &Store{
		dataDir: dataDir,
		configs: map[string]*LocaleConfig{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	registryBytes, err := os.ReadFile(filepath.Join(s.dataDir, "registry.json"))
	if err != nil {
		return fmt.Errorf("read registry: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(registryBytes, &reg); err != nil {
		return fmt.Errorf("parse registry: %w", err)
	}
	s.registry = &reg

	localeDir := filepath.Join(s.dataDir, "locales")
	entries, err := os.ReadDir(localeDir)
	if err != nil {
		return fmt.Errorf("read locales dir: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(localeDir, entry.Name()))
		if err != nil {
			return err
		}
		var cfg LocaleConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		s.configs[cfg.Locale] = &cfg
	}

	changePath := filepath.Join(s.dataDir, "changes.json")
	if raw, err := os.ReadFile(changePath); err == nil {
		if err := json.Unmarshal(raw, &s.changes); err != nil {
			return fmt.Errorf("parse changes: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Store) Registry() *Registry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.registry
	return &cp
}

func (s *Store) Config(locale string) (*LocaleConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.configs[locale]
	if !ok {
		return nil, false
	}
	cp := *cfg
	return &cp, true
}

func (s *Store) AvailableLocales() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.configs))
	for locale := range s.configs {
		out = append(out, locale)
	}
	sort.Strings(out)
	return out
}

// SaveConfig writes a whole locale version atomically (write then rename) and
// bumps the version.
func (s *Store) SaveConfig(cfg *LocaleConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.configs[cfg.Locale]; ok {
		cfg.Version = existing.Version + 1
	} else if cfg.Version == 0 {
		cfg.Version = 1
	}
	if err := writeJSON(filepath.Join(s.dataDir, "locales", cfg.Locale+".json"), cfg); err != nil {
		return err
	}
	stored := *cfg
	s.configs[cfg.Locale] = &stored
	return nil
}

func (s *Store) AppendChange(record ChangeRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changes = append(s.changes, record)
	return writeJSON(filepath.Join(s.dataDir, "changes.json"), s.changes)
}

func (s *Store) Changes() []ChangeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ChangeRecord, len(s.changes))
	copy(out, s.changes)
	return out
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

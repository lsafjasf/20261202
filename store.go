package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store persists all state to JSON files under dir.
// A single mutex guards tenants, logs and audit events.
type Store struct {
	mu      sync.Mutex
	dir     string
	tenants map[string]*Tenant
	logs    []CallLog
	audit   []AuditEvent
}

type diskState struct {
	Tenants map[string]*Tenant `json:"tenants"`
	Logs    []CallLog          `json:"logs"`
	Audit   []AuditEvent       `json:"audit"`
}

func openStore(dir string) (*Store, error) {
	s := &Store{dir: dir, tenants: map[string]*Tenant{}}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "store.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var st diskState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("corrupt store.json: %w", err)
	}
	if st.Tenants != nil {
		s.tenants = st.Tenants
	}
	s.logs = st.Logs
	s.audit = st.Audit
	return s, nil
}

// saveLocked writes the full state atomically (tmp file + rename).
func (s *Store) saveLocked() error {
	st := diskState{Tenants: s.tenants, Logs: s.logs, Audit: s.audit}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "store.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "store.json"))
}

func newID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func newSecret(tenantID string, version int) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("sk-%s-v%d-%s", tenantID, version, hex.EncodeToString(b[:]))
}

// fingerprint is the only key material ever shown to ops or tenants.
func fingerprint(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return "sha256:" + hex.EncodeToString(sum[:])[:12]
}

func (s *Store) tenant(id string) *Tenant { return s.tenants[id] }

func (s *Store) tenantIDs() []string {
	ids := make([]string, 0, len(s.tenants))
	for id := range s.tenants {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// findKey locates a tenant by exact secret match (server-side auth only).
func (s *Store) findKey(secret string) (*Tenant, *KeyVersion) {
	for _, t := range s.tenants {
		for i := range t.Keys {
			if t.Keys[i].Secret == secret {
				return t, &t.Keys[i]
			}
		}
	}
	return nil, nil
}

func (s *Store) appendLog(l CallLog) {
	s.logs = append(s.logs, l)
}

func (s *Store) appendAudit(ev AuditEvent) {
	if ev.ID == "" {
		ev.ID = newID("aud")
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	s.audit = append(s.audit, ev)
}

func (s *Store) logsFor(tenantID string) []CallLog {
	var out []CallLog
	for _, l := range s.logs {
		if l.TenantID == tenantID {
			out = append(out, l)
		}
	}
	return out
}

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"invoiceaudit/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// Store persists all data in a single JSON file. A mutex serializes mutations;
// every mutation is followed by an atomic rename-based write so the file is
// never observed half-written.
type Store struct {
	mu   sync.RWMutex
	path string
	data domain.StoreData
}

func New(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		s.data = seedData()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

func seedData() domain.StoreData {
	now := time.Now().UTC()
	expiry := now.AddDate(1, 0, 0).Format("2006-01-02")
	return domain.StoreData{
		Suppliers: []domain.Supplier{
			{ID: "S001", Name: "云岭科技有限公司", Aliases: []string{"云岭科技", "云岭"}, Status: "active", DailyLimit: 5000, ContractExpiry: expiry, Version: 1, UpdatedAt: now},
			{ID: "S002", Name: "北辰办公用品公司", Aliases: []string{"北辰办公", "北辰"}, Status: "active", DailyLimit: 2000, ContractExpiry: expiry, Version: 1, UpdatedAt: now},
			{ID: "S003", Name: "星河差旅服务", Aliases: []string{"星河差旅"}, Status: "suspended", DailyLimit: 8000, ContractExpiry: expiry, Version: 1, UpdatedAt: now},
		},
		Policies: []domain.Policy{
			{ID: "P001", Version: 1, MinAmount: 1, MaxAmount: 10000, AllowedDateDays: 90, Notes: "初始政策：发票金额 1-10000 元，开票日期需在 90 天内。", UpdatedAt: now},
		},
		Counters: domain.Counters{Supplier: 3, Policy: 1},
	}
}

func (s *Store) persistLocked() error {
	s.data.Normalize()
	raw, err := json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Mutate runs fn under the write lock and persists afterwards when no error.
func (s *Store) Mutate(fn func(*domain.StoreData) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(&s.data)
	if err != nil {
		return err
	}
	var restored domain.StoreData
	if err := json.Unmarshal(raw, &restored); err != nil {
		return err
	}
	if err := fn(&s.data); err != nil {
		s.data = restored
		return err
	}
	if err := s.persistLocked(); err != nil {
		s.data = restored
		return err
	}
	return nil
}

// View runs fn under the read lock. The data must not be modified.
func (s *Store) View(fn func(*domain.StoreData)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(&s.data)
}

// Snapshot returns a deep copy so callers can use the data after releasing the lock.
func (s *Store) Snapshot() domain.StoreData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, _ := json.Marshal(&s.data)
	var out domain.StoreData
	_ = json.Unmarshal(raw, &out)
	out.Normalize()
	return out
}

func (s *Store) NextInvoiceID() string {
	s.data.Counters.Invoice++
	return fmt.Sprintf("INV-%04d", s.data.Counters.Invoice)
}

func (s *Store) NextIssueID() string {
	s.data.Counters.Issue++
	return fmt.Sprintf("ISS-%04d", s.data.Counters.Issue)
}

func (s *Store) NextReviewID() string {
	s.data.Counters.Review++
	return fmt.Sprintf("REV-%04d", s.data.Counters.Review)
}

func (s *Store) NextSupplierID() string {
	s.data.Counters.Supplier++
	return fmt.Sprintf("S%03d", s.data.Counters.Supplier)
}

func (s *Store) NextPolicyID() string {
	s.data.Counters.Policy++
	return fmt.Sprintf("P%03d", s.data.Counters.Policy)
}

func FindInvoice(d *domain.StoreData, id string) (*domain.Invoice, error) {
	for i := range d.Invoices {
		if d.Invoices[i].ID == id {
			return &d.Invoices[i], nil
		}
	}
	return nil, fmt.Errorf("%w: invoice %s", ErrNotFound, id)
}

func CurrentPolicy(d *domain.StoreData) domain.Policy {
	return d.Policies[len(d.Policies)-1]
}

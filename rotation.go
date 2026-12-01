package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// RotationResult reports the outcome of one tenant's rotation attempt.
type RotationResult struct {
	TenantID   string `json:"tenantId"`
	OK         bool   `json:"ok"`
	RolledBack bool   `json:"rolledBack"`
	NewVersion int    `json:"newVersion,omitempty"`
	OldVersion int    `json:"oldVersion,omitempty"`
	Error      string `json:"error,omitempty"`
}

var (
	ErrNoActiveKey  = errors.New("tenant has no active key")
	ErrNoBackupKey  = errors.New("no previous key version to recover")
	ErrKeyNotActive = errors.New("key is not active")
)

// validateRegions checks that BOTH the new and the old key versions are
// accepted in every region, in parallel. The old version must stay valid
// so in-flight tasks can finish during the drain window.
func validateRegions(gw *MockGateway, regions []string, newKey, oldKey *KeyVersion) error {
	type res struct {
		region string
		err    error
	}
	ch := make(chan res, len(regions)*2)
	for _, region := range regions {
		for _, k := range []*KeyVersion{newKey, oldKey} {
			if k == nil {
				continue
			}
			go func(region string, k *KeyVersion) {
				ch <- res{region, gw.ValidateKey(region, k.Secret, k.Version)}
			}(region, k)
		}
	}
	checks := len(regions)
	if oldKey != nil {
		checks *= 2
	}
	var errs []string
	for i := 0; i < checks; i++ {
		r := <-ch
		if r.err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", r.region, r.err))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// rotateTenant performs a full rotation for one tenant:
//  1. mint a new key version
//  2. validate new+old versions across all regions in parallel
//  3. commit: new becomes active, old becomes retiring (drains in-flight)
//
// On any validation failure the tenant is rolled back locally:
// the candidate is revoked and the old key stays active. Other tenants
// are never touched.
func rotateTenant(s *Store, gw *MockGateway, tenantID, actor string) RotationResult {
	s.mu.Lock()
	t := s.tenant(tenantID)
	if t == nil {
		s.mu.Unlock()
		return RotationResult{TenantID: tenantID, Error: "unknown tenant"}
	}
	old := t.activeKey()
	if old == nil {
		s.mu.Unlock()
		return RotationResult{TenantID: tenantID, Error: ErrNoActiveKey.Error()}
	}
	newKey := KeyVersion{
		Version:   old.Version + 1,
		Secret:    newSecret(tenantID, old.Version+1),
		Status:    KeyRevoked, // stays revoked until validation passes
		CreatedAt: time.Now(),
	}
	t.Keys = append(t.Keys, newKey)
	regions := append([]string(nil), t.Regions...)
	oldCopy := *old
	s.mu.Unlock()

	err := validateRegions(gw, regions, &newKey, &oldCopy)

	s.mu.Lock()
	defer s.mu.Unlock()
	t = s.tenant(tenantID)
	old = t.activeKey()
	res := RotationResult{TenantID: tenantID, NewVersion: newKey.Version}
	if old != nil {
		res.OldVersion = old.Version
	}
	if err != nil {
		// Per-tenant rollback: revoke the candidate, keep old active.
		if k := t.keyByVersion(newKey.Version); k != nil {
			k.Status = KeyRevoked
		}
		res.RolledBack = true
		res.Error = err.Error()
		s.appendAudit(AuditEvent{
			Actor: actor, TenantID: tenantID, Action: "rotate_failed",
			Detail: fmt.Sprintf("validation failed, rolled back v%d: %v", newKey.Version, err),
		})
		_ = s.saveLocked()
		return res
	}
	// Commit: new active immediately, old retires and drains in-flight work.
	now := time.Now()
	if old != nil {
		old.Status = KeyRetiring
		old.RetiredAt = &now
	}
	if k := t.keyByVersion(newKey.Version); k != nil {
		k.Status = KeyActive
	}
	res.OK = true
	s.appendAudit(AuditEvent{
		Actor: actor, TenantID: tenantID, Action: "rotate",
		Detail: fmt.Sprintf("v%d active, v%d retiring (in-flight=%d)", newKey.Version, res.OldVersion, old.InFlightSafe()),
	})
	_ = s.saveLocked()
	return res
}

func (k *KeyVersion) InFlightSafe() int {
	if k == nil {
		return 0
	}
	return k.InFlight
}

// rollbackTenant restores the most recent non-active key version for
// recovery only: it becomes active again and the broken version is
// revoked. Historical requests are never re-opened; call logs are
// immutable and untouched.
func rollbackTenant(s *Store, tenantID, actor string) RotationResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tenant(tenantID)
	if t == nil {
		return RotationResult{TenantID: tenantID, Error: "unknown tenant"}
	}
	cur := t.activeKey()
	var prev *KeyVersion
	for i := range t.Keys {
		k := &t.Keys[i]
		if k.Status == KeyActive {
			continue
		}
		if prev == nil || k.Version > prev.Version {
			prev = k
		}
	}
	if prev == nil {
		return RotationResult{TenantID: tenantID, Error: ErrNoBackupKey.Error()}
	}
	res := RotationResult{TenantID: tenantID, OK: true, NewVersion: prev.Version}
	if cur != nil {
		res.OldVersion = cur.Version
		cur.Status = KeyRevoked
	}
	prev.Status = KeyActive
	prev.RetiredAt = nil
	s.appendAudit(AuditEvent{
		Actor: actor, TenantID: tenantID, Action: "rollback",
		Detail: fmt.Sprintf("recovered v%d (revoked v%d); history not re-opened", prev.Version, res.OldVersion),
	})
	_ = s.saveLocked()
	return res
}

// rotateBatch rotates many tenants concurrently. A failure in one tenant
// rolls back only that tenant and never expands the blast radius.
func rotateBatch(s *Store, gw *MockGateway, tenantIDs []string, actor string) []RotationResult {
	results := make([]RotationResult, len(tenantIDs))
	var wg sync.WaitGroup
	for i, id := range tenantIDs {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			results[i] = rotateTenant(s, gw, id, actor)
		}(i, id)
	}
	wg.Wait()
	return results
}

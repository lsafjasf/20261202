package main

import "time"

// Key lifecycle statuses.
const (
	KeyActive   = "active"   // authenticates new requests
	KeyRetiring = "retiring" // drained: only in-flight requests may finish
	KeyRevoked  = "revoked"  // unusable
)

// KeyVersion is one generation of a tenant's API key.
// Secret is server-side only and is never serialized to clients.
type KeyVersion struct {
	Version   int        `json:"version"`
	Secret    string     `json:"secret"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"createdAt"`
	RetiredAt *time.Time `json:"retiredAt,omitempty"`
	InFlight  int        `json:"inFlight"`
}

// Tenant holds per-tenant isolated configuration.
type Tenant struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Regions []string     `json:"regions"`
	Models  []string     `json:"models"` // model whitelist
	Keys    []KeyVersion `json:"keys"`
}

// activeKey returns the key version that authenticates new requests.
func (t *Tenant) activeKey() *KeyVersion {
	for i := range t.Keys {
		if t.Keys[i].Status == KeyActive {
			return &t.Keys[i]
		}
	}
	return nil
}

func (t *Tenant) keyByVersion(v int) *KeyVersion {
	for i := range t.Keys {
		if t.Keys[i].Version == v {
			return &t.Keys[i]
		}
	}
	return nil
}

func (t *Tenant) modelAllowed(model string) bool {
	for _, m := range t.Models {
		if m == model {
			return true
		}
	}
	return false
}

// CallLog is an immutable per-tenant invocation record.
type CallLog struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenantId"`
	Region         string    `json:"region"`
	Model          string    `json:"model"`
	KeyVersion     int       `json:"keyVersion"`
	KeyFingerprint string    `json:"keyFingerprint"`
	Status         string    `json:"status"` // ok | error
	Detail         string    `json:"detail,omitempty"`
	StartedAt      time.Time `json:"startedAt"`
	FinishedAt     time.Time `json:"finishedAt"`
}

// AuditEvent is an append-only record of key lifecycle operations.
type AuditEvent struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	Actor    string    `json:"actor"` // ops | system
	TenantID string    `json:"tenantId"`
	Action   string    `json:"action"` // rotate | rollback | validate | rotate_failed
	Detail   string    `json:"detail"`
}

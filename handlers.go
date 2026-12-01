package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type Server struct {
	store    *Store
	gw       *MockGateway
	opsToken string
}

// keyView is the masked representation of a key version. The secret
// never leaves the server; ops and tenants only see the fingerprint.
type keyView struct {
	Version     int        `json:"version"`
	Fingerprint string     `json:"fingerprint"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	RetiredAt   *time.Time `json:"retiredAt,omitempty"`
	InFlight    int        `json:"inFlight"`
}

type tenantView struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Regions []string  `json:"regions"`
	Models  []string  `json:"models"`
	Keys    []keyView `json:"keys"`
}

func maskTenant(t *Tenant) tenantView {
	v := tenantView{ID: t.ID, Name: t.Name, Regions: t.Regions, Models: t.Models}
	for _, k := range t.Keys {
		v.Keys = append(v.Keys, keyView{
			Version: k.Version, Fingerprint: fingerprint(k.Secret),
			Status: k.Status, CreatedAt: k.CreatedAt,
			RetiredAt: k.RetiredAt, InFlight: k.InFlight,
		})
	}
	return v
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// authTenant resolves the caller's tenant from X-API-Key. The key must be
// the active version; retiring keys only serve already-leased requests.
func (s *Server) authTenant(r *http.Request) (*Tenant, error) {
	secret := r.Header.Get("X-API-Key")
	if secret == "" {
		return nil, errors.New("missing X-API-Key")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t, k := s.store.findKey(secret)
	if t == nil {
		return nil, errors.New("invalid API key")
	}
	if k.Status != KeyActive {
		return nil, ErrKeyNotActive
	}
	return t, nil
}

func (s *Server) authOps(r *http.Request) bool {
	return r.Header.Get("X-Ops-Token") == s.opsToken && s.opsToken != ""
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat", s.handleChat)
	mux.HandleFunc("GET /tenant/config", s.handleTenantConfig)
	mux.HandleFunc("GET /tenant/logs", s.handleTenantLogs)
	mux.HandleFunc("GET /ops/tenants", s.handleOpsTenants)
	mux.HandleFunc("GET /ops/tenants/{id}/logs", s.handleOpsTenantLogs)
	mux.HandleFunc("POST /ops/tenants/{id}/rotate", s.handleOpsRotateOne)
	mux.HandleFunc("POST /ops/tenants/{id}/rollback", s.handleOpsRollback)
	mux.HandleFunc("POST /ops/rotate", s.handleOpsRotateBatch)
	mux.HandleFunc("GET /ops/audit", s.handleOpsAudit)
	mux.HandleFunc("GET /ops/regions", s.handleOpsRegions)
	mux.HandleFunc("POST /ops/regions/{name}/toggle", s.handleOpsRegionToggle)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	return mux
}

type chatRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Region string `json:"region"`
}

// handleChat runs a model call. The key version is leased for the whole
// call, so a request that started before a rotation finishes on the old
// version even after it retires.
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	secret := r.Header.Get("X-API-Key")
	s.store.mu.Lock()
	t, k := s.store.findKey(secret)
	if t == nil {
		s.store.mu.Unlock()
		writeErr(w, http.StatusUnauthorized, "invalid API key")
		return
	}
	if k.Status != KeyActive {
		s.store.mu.Unlock()
		writeErr(w, http.StatusUnauthorized, "key version not active; rotate client to current key")
		return
	}
	if !t.modelAllowed(req.Model) {
		s.store.mu.Unlock()
		writeErr(w, http.StatusForbidden, "model not in tenant whitelist")
		return
	}
	region := req.Region
	if region == "" && len(t.Regions) > 0 {
		region = t.Regions[0]
	}
	kv := k.Version
	fp := fingerprint(k.Secret)
	k.InFlight++ // lease: survives rotation of this key
	s.store.mu.Unlock()

	started := time.Now()
	text, callErr := s.gw.Complete(region, req.Model, req.Prompt)

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if k2 := t.keyByVersion(kv); k2 != nil && k2.InFlight > 0 {
		k2.InFlight--
	}
	log := CallLog{
		ID: newID("call"), TenantID: t.ID, Region: region, Model: req.Model,
		KeyVersion: kv, KeyFingerprint: fp,
		StartedAt: started, FinishedAt: time.Now(),
	}
	if callErr != nil {
		log.Status, log.Detail = "error", callErr.Error()
	} else {
		log.Status = "ok"
	}
	s.store.appendLog(log)
	_ = s.store.saveLocked()
	if callErr != nil {
		writeErr(w, http.StatusBadGateway, callErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"completion": text, "keyVersion": kv, "region": region,
	})
}

// handleTenantConfig returns ONLY the caller's own tenant config, masked.
func (s *Server) handleTenantConfig(w http.ResponseWriter, r *http.Request) {
	t, err := s.authTenant(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, maskTenant(s.store.tenant(t.ID)))
}

// handleTenantLogs returns ONLY the caller's own call logs.
func (s *Server) handleTenantLogs(w http.ResponseWriter, r *http.Request) {
	t, err := s.authTenant(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, s.store.logsFor(t.ID))
}

func (s *Server) requireOps(w http.ResponseWriter, r *http.Request) bool {
	if !s.authOps(r) {
		writeErr(w, http.StatusUnauthorized, "invalid ops token")
		return false
	}
	return true
}

// handleOpsTenants lists every tenant with masked key fingerprints only.
func (s *Server) handleOpsTenants(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := []tenantView{}
	for _, id := range s.store.tenantIDs() {
		out = append(out, maskTenant(s.store.tenant(id)))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleOpsTenantLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, s.store.logsFor(r.PathValue("id")))
}

func (s *Server) handleOpsRotateOne(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	res := rotateTenant(s.store, s.gw, r.PathValue("id"), "ops")
	if !res.OK {
		writeJSON(w, http.StatusConflict, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOpsRollback(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	res := rollbackTenant(s.store, r.PathValue("id"), "ops")
	if !res.OK {
		writeJSON(w, http.StatusConflict, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleOpsRotateBatch rotates all (or selected) tenants concurrently;
// per-tenant failures are isolated and reported individually.
func (s *Server) handleOpsRotateBatch(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	var body struct {
		Tenants []string `json:"tenants"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.store.mu.Lock()
	if len(body.Tenants) == 0 {
		body.Tenants = s.store.tenantIDs()
	}
	s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, rotateBatch(s.store, s.gw, body.Tenants, "ops"))
}

func (s *Server) handleOpsAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, s.store.audit)
}

func (s *Server) handleOpsRegions(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, s.gw.regionStatus())
}

func (s *Server) handleOpsRegionToggle(w http.ResponseWriter, r *http.Request) {
	if !s.requireOps(w, r) {
		return
	}
	name := r.PathValue("name")
	down := !s.gw.regionStatus()[name]
	s.gw.SetRegionDown(name, down)
	writeJSON(w, http.StatusOK, map[string]bool{"down": down})
}

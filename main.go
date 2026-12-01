package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// seed creates demo tenants on first boot and writes the initial secrets
// to data/initial-keys.json (operator handoff only; never served by HTTP).
func seed(s *Store) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tenants) > 0 {
		return nil
	}
	type seedTenant struct {
		id, name string
		regions  []string
		models   []string
	}
	seeds := []seedTenant{
		{"alpha", "Alpha Corp", []string{"cn-east", "cn-north"}, []string{"mock-small", "mock-large"}},
		{"beta", "Beta Ltd", []string{"cn-east", "eu-west"}, []string{"mock-small"}},
	}
	initial := map[string]string{}
	for _, st := range seeds {
		secret := newSecret(st.id, 1)
		s.tenants[st.id] = &Tenant{
			ID: st.id, Name: st.name, Regions: st.regions, Models: st.models,
			Keys: []KeyVersion{{
				Version: 1, Secret: secret, Status: KeyActive, CreatedAt: time.Now(),
			}},
		}
		initial[st.id] = secret
		s.appendAudit(AuditEvent{
			Actor: "system", TenantID: st.id, Action: "seed",
			Detail: "initial key v1 issued",
		})
	}
	if err := s.saveLocked(); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(initial, "", "  ")
	path := filepath.Join(s.dir, "initial-keys.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	log.Printf("seeded %d tenants; initial keys written to %s", len(seeds), path)
	return nil
}

func main() {
	dataDir := envOr("DATA_DIR", "data")
	addr := envOr("ADDR", ":8080")
	opsToken := envOr("OPS_TOKEN", "ops-dev-token")

	store, err := openStore(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := seed(store); err != nil {
		log.Fatal(err)
	}
	gw := NewMockGateway([]string{"cn-east", "cn-north", "eu-west"})
	srv := &Server{store: store, gw: gw, opsToken: opsToken}

	fmt.Printf("listening on %s (ops token: %s)\n", addr, opsToken)
	log.Fatal(http.ListenAndServe(addr, srv.routes()))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

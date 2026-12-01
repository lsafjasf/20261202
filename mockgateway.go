package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// MockGateway simulates a per-region model provider.
// It validates key versions and produces fake completions.
type MockGateway struct {
	mu         sync.Mutex
	regionDown map[string]bool // failure injection per region
}

func NewMockGateway(regions []string) *MockGateway {
	return &MockGateway{regionDown: map[string]bool{}}
}

// SetRegionDown toggles a simulated regional outage (for demos/tests).
func (g *MockGateway) SetRegionDown(region string, down bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.regionDown[region] = down
}

func (g *MockGateway) regionStatus() map[string]bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := map[string]bool{}
	for r, d := range g.regionDown {
		out[r] = d
	}
	return out
}

func (g *MockGateway) checkRegion(region string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.regionDown[region] {
		return fmt.Errorf("region %s unavailable", region)
	}
	return nil
}

// ValidateKey simulates the provider accepting a key version in a region.
func (g *MockGateway) ValidateKey(region, secret string, version int) error {
	if err := g.checkRegion(region); err != nil {
		return err
	}
	if !strings.HasPrefix(secret, "sk-") {
		return errors.New("malformed key")
	}
	return nil
}

// Complete simulates a model invocation in a region.
func (g *MockGateway) Complete(region, model, prompt string) (string, error) {
	if err := g.checkRegion(region); err != nil {
		return "", err
	}
	time.Sleep(30 * time.Millisecond) // simulate latency
	return fmt.Sprintf("[%s/%s] mock completion for: %s", region, model, truncate(prompt, 48)), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

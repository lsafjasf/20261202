package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"handbook/internal/domain"
)

func Load(path string) (domain.Policy, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("read policy: %w", err)
	}

	var p domain.Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return domain.Policy{}, fmt.Errorf("decode policy: %w", err)
	}
	if err := validate(p); err != nil {
		return domain.Policy{}, err
	}

	sum := sha256.Sum256(raw)
	p.Digest = hex.EncodeToString(sum[:])
	return p, nil
}

func validate(p domain.Policy) error {
	if strings.TrimSpace(p.Title) == "" {
		return errors.New("policy title is required")
	}
	if strings.TrimSpace(p.Version) == "" {
		return errors.New("policy version is required")
	}
	if len(p.EmploymentTypes) == 0 || len(p.WorkLocations) == 0 {
		return errors.New("policy must define employment types and work locations")
	}
	if len(p.Clauses) == 0 {
		return errors.New("policy must contain at least one clause")
	}

	seen := make(map[string]struct{}, len(p.Clauses))
	for _, clause := range p.Clauses {
		if strings.TrimSpace(clause.ID) == "" || strings.TrimSpace(clause.Title) == "" {
			return errors.New("every clause needs an id and title")
		}
		if _, ok := seen[clause.ID]; ok {
			return fmt.Errorf("duplicate clause id %q", clause.ID)
		}
		seen[clause.ID] = struct{}{}
		if strings.TrimSpace(clause.Chapter) == "" || strings.TrimSpace(clause.Article) == "" {
			return fmt.Errorf("clause %q needs chapter and article location", clause.ID)
		}
		if clause.Page < 1 {
			return fmt.Errorf("clause %q needs a positive page number", clause.ID)
		}
	}
	return nil
}

func HasEmploymentType(p domain.Policy, value string) bool {
	return containsOption(p.EmploymentTypes, value)
}

func HasWorkLocation(p domain.Policy, value string) bool {
	return containsOption(p.WorkLocations, value)
}

func NormalizeEmploymentType(p domain.Policy, value string) (string, bool) {
	return normalizeOption(p.EmploymentTypes, value)
}

func NormalizeWorkLocation(p domain.Policy, value string) (string, bool) {
	return normalizeOption(p.WorkLocations, value)
}

func containsOption(options []domain.Option, value string) bool {
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

func normalizeOption(options []domain.Option, value string) (string, bool) {
	value = strings.TrimSpace(value)
	for _, option := range options {
		if strings.EqualFold(option.Value, value) || option.Label == value {
			return option.Value, true
		}
	}
	for _, option := range options {
		if strings.TrimSuffix(option.Label, "员工") == value {
			return option.Value, true
		}
	}
	return "", false
}

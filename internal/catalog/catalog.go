package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"account-capability-control/internal/domain"
)

type Catalog struct {
	Raw    domain.Catalog
	plans  map[string]domain.Plan
	models map[string]domain.Model
	tools  map[string]domain.Tool
}

func Load(path string) (*Catalog, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	var raw domain.Catalog
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode catalog: %w", err)
	}
	if raw.Version == "" || raw.Currency == "" {
		return nil, errors.New("catalog version and currency are required")
	}

	c := &Catalog{
		Raw:    raw,
		plans:  make(map[string]domain.Plan, len(raw.Plans)),
		models: make(map[string]domain.Model, len(raw.Models)),
		tools:  make(map[string]domain.Tool, len(raw.Tools)),
	}
	for _, model := range raw.Models {
		if model.ID == "" || model.ContextLimit <= 0 {
			return nil, fmt.Errorf("invalid model %q", model.ID)
		}
		if _, exists := c.models[model.ID]; exists {
			return nil, fmt.Errorf("duplicate model %q", model.ID)
		}
		c.models[model.ID] = model
	}
	for _, tool := range raw.Tools {
		if tool.ID == "" {
			return nil, errors.New("tool id is required")
		}
		if _, exists := c.tools[tool.ID]; exists {
			return nil, fmt.Errorf("duplicate tool %q", tool.ID)
		}
		c.tools[tool.ID] = tool
	}
	for _, plan := range raw.Plans {
		if plan.ID == "" || plan.Tier <= 0 || plan.IncludedTokens <= 0 || plan.Concurrency <= 0 {
			return nil, fmt.Errorf("invalid plan %q", plan.ID)
		}
		if _, exists := c.plans[plan.ID]; exists {
			return nil, fmt.Errorf("duplicate plan %q", plan.ID)
		}
		for _, modelID := range plan.Models {
			if _, ok := c.models[modelID]; !ok {
				return nil, fmt.Errorf("plan %s references unknown model %s", plan.ID, modelID)
			}
		}
		for _, toolID := range plan.Tools {
			if _, ok := c.tools[toolID]; !ok {
				return nil, fmt.Errorf("plan %s references unknown tool %s", plan.ID, toolID)
			}
		}
		if plan.PeriodDays <= 0 {
			plan.PeriodDays = 30
		}
		c.plans[plan.ID] = plan
	}
	sort.Slice(c.Raw.Plans, func(i, j int) bool { return c.Raw.Plans[i].Tier < c.Raw.Plans[j].Tier })
	return c, nil
}

func (c *Catalog) Plan(id string) (domain.Plan, bool) {
	p, ok := c.plans[id]
	return p, ok
}

func (c *Catalog) Model(id string) (domain.Model, bool) {
	m, ok := c.models[id]
	return m, ok
}

func (c *Catalog) Tool(id string) (domain.Tool, bool) {
	t, ok := c.tools[id]
	return t, ok
}

func (c *Catalog) PlanByTier(tier int) (domain.Plan, bool) {
	for _, plan := range c.Raw.Plans {
		if plan.Tier == tier {
			return plan, true
		}
	}
	return domain.Plan{}, false
}

func (c *Catalog) ModelsForPlan(plan domain.Plan) []domain.Model {
	out := make([]domain.Model, 0, len(plan.Models))
	for _, id := range plan.Models {
		if model, ok := c.models[id]; ok {
			out = append(out, model)
		}
	}
	return out
}

func (c *Catalog) ToolsForPlan(plan domain.Plan) []domain.Tool {
	out := make([]domain.Tool, 0, len(plan.Tools))
	for _, id := range plan.Tools {
		if tool, ok := c.tools[id]; ok {
			out = append(out, tool)
		}
	}
	return out
}

func (c *Catalog) EffectiveContext(plan domain.Plan, modelID string) int {
	limit := plan.ContextLimit
	if model, ok := c.models[modelID]; ok && model.ContextLimit < limit {
		limit = model.ContextLimit
	}
	return limit
}

func (c *Catalog) ResolveNames(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		switch {
		case c.models[id].ID != "":
			out = append(out, c.models[id].Name)
		case c.tools[id].ID != "":
			out = append(out, c.tools[id].Name)
		case c.plans[id].ID != "":
			out = append(out, c.plans[id].Name)
		default:
			out = append(out, id)
		}
	}
	return out
}

func MissingStrings(source, target []string) []string {
	seen := make(map[string]struct{}, len(target))
	for _, item := range target {
		seen[item] = struct{}{}
	}
	var missing []string
	for _, item := range source {
		if _, ok := seen[item]; !ok {
			missing = append(missing, item)
		}
	}
	sort.Strings(missing)
	return missing
}

func JoinNames(ids []string) string {
	return strings.Join(ids, "、")
}

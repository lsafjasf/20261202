package agenda

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// MockModelName identifies the local mock model behind the planner.
const MockModelName = "local-mock-agenda-model-v1"

// ValidationError describes a bad request payload.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// NormalizeInputs validates and canonicalizes the generation inputs,
// backfilling missing stable ids.
func NormalizeInputs(req *GenerateRequest) (Goal, []Attendee, []Material, error) {
	req.GoalID = strings.TrimSpace(req.GoalID)
	goal, ok := ResolveGoal(req.GoalID)
	if !ok {
		return Goal{}, nil, nil, &ValidationError{Msg: "请选择有效的会议目标"}
	}

	attendees := make([]Attendee, 0, len(req.Attendees))
	for i, a := range req.Attendees {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			return Goal{}, nil, nil, &ValidationError{Msg: fmt.Sprintf("第 %d 位参会人缺少姓名", i+1)}
		}
		if strings.TrimSpace(a.ID) == "" {
			a.ID = fmt.Sprintf("att_%d_%d", i+1, time.Now().UnixNano()%1_000_000)
		}
		a.Name = name
		a.Role = strings.TrimSpace(a.Role)
		attendees = append(attendees, a)
	}
	if len(attendees) == 0 {
		return Goal{}, nil, nil, &ValidationError{Msg: "请至少添加一位参会人"}
	}

	materials := make([]Material, 0, len(req.Materials))
	for i, m := range req.Materials {
		title := strings.TrimSpace(m.Title)
		if title == "" {
			return Goal{}, nil, nil, &ValidationError{Msg: fmt.Sprintf("第 %d 份资料缺少标题", i+1)}
		}
		if _, ok := materialKindMap[m.Kind]; !ok {
			m.Kind = "doc"
		}
		if m.Pages < 0 {
			m.Pages = 0
		}
		if strings.TrimSpace(m.ID) == "" {
			m.ID = fmt.Sprintf("mat_%d_%d", i+1, time.Now().UnixNano()%1_000_000)
		}
		m.Title = title
		materials = append(materials, m)
	}
	return goal, attendees, materials, nil
}

// ParseStart parses the datetime-local value (or HH:MM / RFC3339) and
// falls back to the next full hour in local time.
func ParseStart(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
		"15:04",
	}
	now := time.Now()
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			if layout == "15:04" {
				t = time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
			}
			return t
		}
	}
	return time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+1, 0, 0, 0, time.Local)
}

func attendeeBoost(count, threshold int) int {
	if count <= threshold {
		return 0
	}
	return count - threshold
}

func materialGoal(m Material) string {
	switch m.Kind {
	case "sheet":
		return fmt.Sprintf("围绕《%s》中的数据口径与异常项，核对数字并确认分歧点和结论。", m.Title)
	case "slides":
		return fmt.Sprintf("逐页过《%s》的核心观点与叙事逻辑，确认演示重点和待补充内容。", m.Title)
	case "link":
		return fmt.Sprintf("打开《%s》链接确认资料有效性，提炼需要会上讨论和决策的要点。", m.Title)
	default:
		return fmt.Sprintf("结合《%s》的内容核对关键事实与背景，明确需要讨论的问题和预期结论。", m.Title)
	}
}

func materialDuration(g Goal, m Material, attendeeCount int) int {
	kind := materialKindMap[m.Kind]
	pagesBonus := int(math.Ceil(float64(maxInt(m.Pages, 1))/5.0)) * 2
	d := kind.BaseMin + pagesBonus + g.MaterialExtra
	d += attendeeBoost(attendeeCount, 3)
	return maxInt(5, d)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// BuildBlocks asks the mock planner for the suggested ordered blocks for
// the given inputs. Every returned item carries its suggested duration.
func BuildBlocks(g Goal, attendees []Attendee, materials []Material) []Item {
	n := len(attendees)
	blocks := []Item{
		{
			SourceKey: "goal:opening", Kind: "opening",
			Title: g.OpeningTitle, Goal: g.OpeningGoal,
			DurationMin: g.OpeningMin + attendeeBoost(n, g.OpeningThreshold),
		},
	}
	for _, m := range materials {
		d := materialDuration(g, m, n)
		blocks = append(blocks, Item{
			SourceKey: "material:" + m.ID, Kind: "material",
			Title:       "讨论资料：" + m.Title,
			Goal:        materialGoal(m),
			DurationMin: d,
		})
	}
	for _, ex := range g.Extras {
		blocks = append(blocks, Item{
			SourceKey: "goal:extra:" + ex.Key, Kind: ex.Kind,
			Title: ex.Title, Goal: ex.Goal,
			DurationMin: ex.DurationMin + attendeeBoost(n, ex.AttendeeThreshold),
		})
	}
	blocks = append(blocks, Item{
		SourceKey: "goal:closing", Kind: "closing",
		Title: g.ClosingTitle, Goal: g.ClosingGoal,
		DurationMin: g.ClosingMin + attendeeBoost(n, g.ClosingThreshold),
	})
	for i := range blocks {
		blocks[i].SuggestedDurationMin = blocks[i].DurationMin
	}
	return blocks
}

// ApplySchedule fills clock labels, totals and overtime flags.
func ApplySchedule(a *Agenda) {
	start := ParseStart(a.StartAt)
	cursor := start
	total := 0
	for i := range a.Items {
		it := &a.Items[i]
		if it.DurationMin <= 0 {
			it.DurationMin = 5
		}
		it.StartLabel = cursor.Format("15:04")
		cursor = cursor.Add(time.Duration(it.DurationMin) * time.Minute)
		it.EndLabel = cursor.Format("15:04")
		total += it.DurationMin
		if it.Locked && it.SuggestedDurationMin > 0 {
			it.OvertimeMin = maxInt(0, it.DurationMin-it.SuggestedDurationMin)
		} else {
			it.OvertimeMin = 0
		}
	}
	a.TotalMin = total
	a.PlannedMin = ResolveGoalOrDefault(a.GoalID).PlannedMin
	a.OvertimeMin = maxInt(0, total-a.PlannedMin)
}

func ResolveGoalOrDefault(id string) Goal {
	if g, ok := ResolveGoal(id); ok {
		return g
	}
	return Goals()[0]
}

func newItemID(seed int) string {
	return fmt.Sprintf("it_%d_%d", seed+1, time.Now().UnixNano()%1_000_000_000)
}

// Generate produces a fresh agenda from the selected inputs.
func Generate(req GenerateRequest) (*Agenda, error) {
	g, attendees, materials, err := NormalizeInputs(&req)
	if err != nil {
		return nil, err
	}
	blocks := BuildBlocks(g, attendees, materials)
	items := make([]Item, len(blocks))
	for i, b := range blocks {
		b.ID = newItemID(i)
		items[i] = b
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = g.Label + "会议议程"
	}
	startAt := strings.TrimSpace(req.StartAt)
	if startAt == "" {
		startAt = ParseStart("").Format("2006-01-02T15:04")
	}
	a := &Agenda{
		Title:       title,
		GoalID:      g.ID,
		GoalLabel:   g.Label,
		StartAt:     startAt,
		Attendees:   attendees,
		Materials:   materials,
		Items:       items,
		GeneratedBy: MockModelName,
	}
	ApplySchedule(a)
	a.Warnings = buildWarnings(a)
	return a, nil
}

func buildWarnings(a *Agenda) []string {
	warnings := []string{}
	for _, it := range a.Items {
		if it.Locked && it.OvertimeMin > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"锁定议题《%s》时长 %d 分钟，超出建议时长 %d 分钟（+%d），已保持锁定不自动调整。",
				it.Title, it.DurationMin, it.SuggestedDurationMin, it.OvertimeMin))
		}
		if it.SourceMissing {
			warnings = append(warnings, fmt.Sprintf(
				"锁定议题《%s》对应的资料或目标块已移除，按锁定要求继续保留。", it.Title))
		}
	}
	if a.OvertimeMin > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"议程总时长 %d 分钟，超出%s目标时长 %d 分钟（+%d）。",
			a.TotalMin, a.GoalLabel, a.PlannedMin, a.OvertimeMin))
	}
	return warnings
}

// insertBlock inserts a newly suggested block at the canonical position
// without moving any existing (especially locked) item order.
func insertBlock(items []Item, block Item) []Item {
	pos := len(items)
	switch {
	case strings.HasPrefix(block.SourceKey, "material:"):
		lastMaterial := -1
		afterOpening := -1
		for i, it := range items {
			if strings.HasPrefix(it.SourceKey, "material:") {
				lastMaterial = i
			}
			if it.SourceKey == "goal:opening" {
				afterOpening = i + 1
			}
		}
		if lastMaterial >= 0 {
			pos = lastMaterial + 1
		} else if afterOpening >= 0 {
			pos = afterOpening
		} else {
			pos = 0
		}
	case block.SourceKey == "goal:closing":
		for _, it := range items {
			if it.SourceKey == "goal:closing" {
				return items
			}
		}
		pos = len(items)
	case strings.HasPrefix(block.SourceKey, "goal:extra:"):
		for i, it := range items {
			if it.SourceKey == "goal:closing" {
				pos = i
				break
			}
		}
	default: // goal:opening or anything else: prepend if absent
		for _, it := range items {
			if it.SourceKey == block.SourceKey {
				return items
			}
		}
		pos = 0
	}
	out := make([]Item, 0, len(items)+1)
	out = append(out, items[:pos]...)
	out = append(out, block)
	out = append(out, items[pos:]...)
	return out
}

// Recalculate merges the current orchestration with fresh mock suggestions.
// Locked items keep their id/order/title/goal/duration; unlocked model items
// adopt the recomputed duration; vanished unlocked sources are dropped.
func Recalculate(req RecalcRequest) (*Agenda, error) {
	g, attendees, materials, err := NormalizeInputs(&req.GenerateRequest)
	if err != nil {
		return nil, err
	}
	suggested := BuildBlocks(g, attendees, materials)
	sugByKey := make(map[string]Item, len(suggested))
	for _, b := range suggested {
		sugByKey[b.SourceKey] = b
	}

	items := make([]Item, 0, len(req.Items)+len(suggested))
	represented := make(map[string]bool)
	for _, it := range req.Items {
		if strings.TrimSpace(it.Title) == "" {
			it.Title = "未命名议题"
		}
		if it.DurationMin <= 0 {
			it.DurationMin = 5
		}
		it.SourceMissing = false
		it.OvertimeMin = 0

		if it.SourceKey != "" {
			if sug, ok := sugByKey[it.SourceKey]; ok {
				represented[it.SourceKey] = true
				it.Kind = sug.Kind
				it.SuggestedDurationMin = sug.DurationMin
				if !it.Locked {
					it.DurationMin = sug.DurationMin
					if strings.TrimSpace(it.Goal) == "" {
						it.Goal = sug.Goal
					}
				}
			} else {
				// Source input changed away (material removed / goal block gone).
				it.SuggestedDurationMin = 0
				it.SourceMissing = true
				if !it.Locked {
					continue // unlocked derived block follows its source out
				}
			}
		} else {
			// Organizer-added custom topic: its duration is explicit.
			it.Kind = "custom"
			it.SuggestedDurationMin = it.DurationMin
		}

		if it.Locked && it.SuggestedDurationMin > 0 {
			it.OvertimeMin = maxInt(0, it.DurationMin-it.SuggestedDurationMin)
		}
		items = append(items, it)
	}

	for _, sug := range suggested {
		if represented[sug.SourceKey] {
			continue
		}
		sug.ID = newItemID(len(items))
		sug.Locked = false
		items = insertBlock(items, sug)
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = g.Label + "会议议程"
	}
	startAt := strings.TrimSpace(req.StartAt)
	if startAt == "" {
		startAt = ParseStart("").Format("2006-01-02T15:04")
	}
	a := &Agenda{
		ID:          req.ID,
		Title:       title,
		GoalID:      g.ID,
		GoalLabel:   g.Label,
		StartAt:     startAt,
		Attendees:   attendees,
		Materials:   materials,
		Items:       items,
		GeneratedBy: MockModelName,
	}
	ApplySchedule(a)
	a.Warnings = buildWarnings(a)
	return a, nil
}

// ValidateForSave checks an agenda payload before persistence.
func ValidateForSave(a *Agenda) error {
	if a == nil {
		return &ValidationError{Msg: "议程内容为空"}
	}
	if strings.TrimSpace(a.GoalID) == "" {
		return &ValidationError{Msg: "缺少会议目标"}
	}
	if len(a.Attendees) == 0 {
		return &ValidationError{Msg: "至少需要一位参会人"}
	}
	if len(a.Items) == 0 {
		return &ValidationError{Msg: "至少需要一个议题"}
	}
	for i, it := range a.Items {
		if strings.TrimSpace(it.Title) == "" {
			return &ValidationError{Msg: fmt.Sprintf("第 %d 个议题缺少标题", i+1)}
		}
		if it.DurationMin <= 0 {
			return &ValidationError{Msg: fmt.Sprintf("议题《%s》时长必须大于 0", it.Title)}
		}
	}
	return nil
}

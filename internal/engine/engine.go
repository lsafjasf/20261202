// Package engine contains the pure conflict-analysis logic: field-level
// diffing of goals and layer-by-layer propagation of changes through the
// explicit alignment-link graph. It never mutates stored goals.
package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"goalflow/internal/domain"
)

// CPDeadlineField returns the canonical field key for a checkpoint deadline.
func CPDeadlineField(checkpointID string) string {
	return "checkpoint:" + checkpointID + ":deadline"
}

// CPTitleField returns the canonical field key for a checkpoint title.
func CPTitleField(checkpointID string) string {
	return "checkpoint:" + checkpointID + ":title"
}

// Context is the read model the analyzer needs.
type Context struct {
	Goals    []domain.Goal
	Users    []domain.User
	Progress []domain.ProgressRecord
}

// GoalByID finds a goal (including soft-deleted ones for path lookup).
func (c Context) GoalByID(id string) (domain.Goal, bool) {
	for _, g := range c.Goals {
		if g.ID == id {
			return g, true
		}
	}
	return domain.Goal{}, false
}

// UserName resolves a user id to a display name.
func (c Context) UserName(id string) string {
	for _, u := range c.Users {
		if u.ID == id {
			return u.Name
		}
	}
	return id
}

// ActiveChildren returns non-deleted child goals of parentID in stable order.
func (c Context) ActiveChildren(parentID string) []domain.Goal {
	var out []domain.Goal
	for _, g := range c.Goals {
		if g.ParentID == parentID && g.Status != domain.StatusDeleted {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// DoneCheckpointSet returns checkpoint IDs with at least one complete record.
func DoneCheckpointSet(progress []domain.ProgressRecord, goalID string) map[string]bool {
	out := map[string]bool{}
	for _, p := range progress {
		if p.GoalID == goalID && p.Kind == "complete" {
			out[p.CheckpointID] = true
		}
	}
	return out
}

// CheckpointProgressStats reports completion state for one checkpoint.
func CheckpointProgressStats(progress []domain.ProgressRecord, goalID, cpID string) (done bool, completeCount int, recordCount int) {
	for _, p := range progress {
		if p.GoalID != goalID || p.CheckpointID != cpID {
			continue
		}
		recordCount++
		if p.Kind == "complete" {
			completeCount++
			done = true
		}
	}
	return
}

// FieldLabel returns a Chinese human-readable label for a field key.
func FieldLabel(field string) string {
	switch field {
	case "title":
		return "目标名称"
	case "statement":
		return "岗位目标描述"
	case "metric":
		return "衡量指标"
	case "baseline":
		return "基线"
	case "targetValue":
		return "目标值"
	case "weight":
		return "权重"
	}
	if strings.HasPrefix(field, "checkpoint:") {
		rest := strings.TrimPrefix(field, "checkpoint:")
		parts := strings.Split(rest, ":")
		if len(parts) == 2 {
			if parts[1] == "deadline" {
				return "检查点截止日期"
			}
			if parts[1] == "title" {
				return "检查点标题"
			}
		}
	}
	return field
}

// GoalItemValue reads the current string value of a field key on a goal.
func GoalItemValue(g domain.Goal, field string) (string, bool) {
	switch field {
	case "title":
		return g.Title, true
	case "statement":
		return g.Statement, true
	case "metric":
		return g.Metric, true
	case "baseline":
		return g.Baseline, true
	case "targetValue":
		return g.TargetValue, true
	case "weight":
		return strconv.FormatFloat(g.Weight, 'f', -1, 64), true
	}
	if strings.HasPrefix(field, "checkpoint:") {
		rest := strings.TrimPrefix(field, "checkpoint:")
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) != 2 {
			return "", false
		}
		cpID, attr := parts[0], parts[1]
		for _, cp := range g.Checkpoints {
			if cp.ID != cpID {
				continue
			}
			switch attr {
			case "deadline":
				return cp.Deadline, true
			case "title":
				return cp.Title, true
			case "deliverable":
				return cp.Deliverable, true
			}
		}
	}
	return "", false
}

// ApplyPatch returns a copy of g with patch content applied. Links are
// preserved unless the patch explicitly carries a non-nil list.
func ApplyPatch(g domain.Goal, p domain.GoalPatch) domain.Goal {
	out := g
	out.Title = strings.TrimSpace(p.Title)
	out.Statement = p.Statement
	out.Metric = strings.TrimSpace(p.Metric)
	out.Baseline = p.Baseline
	out.TargetValue = strings.TrimSpace(p.TargetValue)
	out.Weight = p.Weight
	if strings.TrimSpace(p.Quarter) != "" {
		out.Quarter = strings.TrimSpace(p.Quarter)
	}
	if p.Checkpoints != nil {
		out.Checkpoints = normalizeCheckpoints(p.Checkpoints)
	}
	if p.Links != nil {
		out.Links = p.Links
	}
	return out
}

func normalizeCheckpoints(cps []domain.Checkpoint) []domain.Checkpoint {
	out := make([]domain.Checkpoint, 0, len(cps))
	for _, cp := range cps {
		cp.Title = strings.TrimSpace(cp.Title)
		cp.Deadline = strings.TrimSpace(cp.Deadline)
		out = append(out, cp)
	}
	return out
}

// ApplyConflictValue returns a copy of g with one propagated conflict value
// written into the matching field. It is used when an employee chooses
// "align" on a propagated conflict; stable checkpoint IDs keep progress.
func ApplyConflictValue(g domain.Goal, c domain.Conflict) domain.Goal {
	out := g
	switch c.Field {
	case "title":
		out.Title = c.NewValue
	case "statement":
		out.Statement = c.NewValue
	case "metric":
		out.Metric = c.NewValue
	case "baseline":
		out.Baseline = c.NewValue
	case "targetValue":
		out.TargetValue = c.NewValue
	case "weight":
		if w, err := strconv.ParseFloat(c.NewValue, 64); err == nil {
			out.Weight = w
		}
	default:
		if strings.HasPrefix(c.Field, "checkpoint:") && c.CheckpointID != "" {
			for i := range out.Checkpoints {
				if out.Checkpoints[i].ID != c.CheckpointID {
					continue
				}
				if strings.HasSuffix(c.Field, ":deadline") {
					out.Checkpoints[i].Deadline = c.NewValue
				} else if strings.HasSuffix(c.Field, ":title") {
					out.Checkpoints[i].Title = c.NewValue
				}
			}
		}
	}
	return out
}

// DiffGoals computes item-level changes between the stored goal and the
// proposed patch, annotating progress impact.
func DiffGoals(g domain.Goal, p domain.GoalPatch, ctx Context) []domain.FieldChange {
	proposed := ApplyPatch(g, p)
	var changes []domain.FieldChange

	scalars := []struct {
		field string
		old   string
		neu   string
	}{
		{"title", g.Title, proposed.Title},
		{"statement", g.Statement, proposed.Statement},
		{"metric", g.Metric, proposed.Metric},
		{"baseline", g.Baseline, proposed.Baseline},
		{"targetValue", g.TargetValue, proposed.TargetValue},
		{"weight", strconv.FormatFloat(g.Weight, 'f', -1, 64), strconv.FormatFloat(proposed.Weight, 'f', -1, 64)},
	}
	for _, s := range scalars {
		if s.old == s.neu {
			continue
		}
		ch := domain.FieldChange{
			Field: s.field, Label: FieldLabel(s.field), Kind: domain.ChangeChanged,
			OldValue: s.old, NewValue: s.neu,
			Severity: severityForScalar(g, s.field),
		}
		changes = append(changes, ch)
	}

	oldCP := map[string]domain.Checkpoint{}
	for _, cp := range g.Checkpoints {
		oldCP[cp.ID] = cp
	}
	newCP := map[string]domain.Checkpoint{}
	for _, cp := range proposed.Checkpoints {
		newCP[cp.ID] = cp
	}

	// Added checkpoints.
	for _, cp := range proposed.Checkpoints {
		if _, ok := oldCP[cp.ID]; ok {
			continue
		}
		changes = append(changes, domain.FieldChange{
			Field: "checkpoint:" + cp.ID, Label: "新增检查点", Kind: domain.ChangeAdded,
			OldValue: "", NewValue: fmt.Sprintf("%s（%s）", cp.Title, cp.Deadline),
			CheckpointID: cp.ID, Severity: domain.SeverityInfo,
			Reason: "新版本新增的里程碑",
		})
	}

	// Removed checkpoints (present before, absent in the patch).
	for _, cp := range g.Checkpoints {
		if _, ok := newCP[cp.ID]; ok {
			continue
		}
		done, completeCount, recordCount := CheckpointProgressStats(ctx.Progress, g.ID, cp.ID)
		sev := domain.SeverityInfo
		reason := "检查点被删除；其历史进度记录仍保留在复核日志中，不会丢失。"
		if done || recordCount > 0 {
			sev = domain.SeverityBlocking
			reason = fmt.Sprintf("该检查点已有 %d 条完成/进展记录，删除后进度将作为历史版本保留，不得静默丢弃。", recordCount)
		}
		changes = append(changes, domain.FieldChange{
			Field: "checkpoint:" + cp.ID, Label: "删除检查点", Kind: domain.ChangeRemoved,
			OldValue: fmt.Sprintf("%s（%s）", cp.Title, cp.Deadline), NewValue: "",
			CheckpointID: cp.ID, Severity: sev, HasProgress: recordCount > 0,
			DoneCount: completeCount, TotalCount: recordCount, Reason: reason,
		})
	}

	// Changed existing checkpoints (title / deadline / deliverable).
	for _, cp := range proposed.Checkpoints {
		old, ok := oldCP[cp.ID]
		if !ok {
			continue
		}
		done, completeCount, recordCount := CheckpointProgressStats(ctx.Progress, g.ID, cp.ID)
		if old.Deadline != cp.Deadline {
			sev := domain.SeverityInfo
			reason := ""
			if done {
				sev = domain.SeverityBlocking
				reason = "检查点已完成，截止日期变更需显式确认；完成记录绑定检查点 ID，换版本不丢失。"
			} else if recordCount > 0 {
				sev = domain.SeverityWarning
				reason = "该检查点已有进展记录，日期调整会影响旧承诺展示。"
			}
			changes = append(changes, domain.FieldChange{
				Field: CPDeadlineField(cp.ID), Label: "检查点截止日期", Kind: domain.ChangeChanged,
				OldValue: old.Deadline, NewValue: cp.Deadline, CheckpointID: cp.ID,
				Severity: sev, HasProgress: recordCount > 0, DoneCount: completeCount, TotalCount: recordCount, Reason: reason,
			})
		}
		if old.Title != cp.Title {
			changes = append(changes, domain.FieldChange{
				Field: CPTitleField(cp.ID), Label: "检查点标题", Kind: domain.ChangeChanged,
				OldValue: old.Title, NewValue: cp.Title, CheckpointID: cp.ID,
				Severity:    map[bool]string{true: domain.SeverityWarning, false: domain.SeverityInfo}[done],
				HasProgress: recordCount > 0, DoneCount: completeCount, TotalCount: recordCount,
			})
		}
		if old.Deliverable != cp.Deliverable {
			changes = append(changes, domain.FieldChange{
				Field: "checkpoint:" + cp.ID + ":deliverable", Label: "检查点交付物", Kind: domain.ChangeChanged,
				OldValue: old.Deliverable, NewValue: cp.Deliverable, CheckpointID: cp.ID,
				Severity: domain.SeverityInfo,
			})
		}
	}

	sortChanges(changes)
	return changes
}

func severityForScalar(g domain.Goal, field string) string {
	if g.Status == domain.StatusApproved && (field == "targetValue" || field == "metric" || field == "title") {
		return domain.SeverityWarning
	}
	return domain.SeverityInfo
}

func sortChanges(changes []domain.FieldChange) {
	weight := map[string]int{
		domain.SeverityBlocking: 0, domain.SeverityWarning: 1, domain.SeverityInfo: 2,
	}
	sort.SliceStable(changes, func(i, j int) bool {
		if weight[changes[i].Severity] != weight[changes[j].Severity] {
			return weight[changes[i].Severity] < weight[changes[j].Severity]
		}
		return changes[i].Field < changes[j].Field
	})
}

// propagationChange is a virtual change carried along the link graph. It is
// analysis-only: no descendant goal content is modified.
type propagationChange struct {
	goalID   string
	field    string
	oldValue string
	newValue string
	path     []domain.PathNode
}

// BuildReport runs the dry-run analysis for editing rootID with patch.
func BuildReport(rootID string, patch domain.GoalPatch, ctx Context) domain.ChangeReport {
	root, ok := ctx.GoalByID(rootID)
	report := domain.ChangeReport{RootGoalID: rootID, FromVersion: root.Version, ToVersion: root.Version + 1}
	if !ok {
		return report
	}
	report.RootTitle = root.Title

	changes := DiffGoals(root, patch, ctx)
	report.Changes = changes

	_, hasChild := ctxGoalHasActiveChild(ctx, rootID)
	report.Mode = "review-edit"
	if hasChild {
		report.Mode = "upper-change"
	}

	// Layer 0: the root goal itself, rendered as conflict items.
	rootLayer := domain.LayerReport{
		Layer: 0, GoalID: root.ID, GoalTitle: root.Title, Level: root.Level,
		OwnerID: root.OwnerID, OwnerName: ctx.UserName(root.OwnerID),
	}
	rootNode := domain.PathNode{GoalID: root.ID, Title: root.Title, Level: root.Level, OwnerID: root.OwnerID, OwnerName: ctx.UserName(root.OwnerID), Layer: 0}

	seenConflict := map[string]bool{}
	addConflict := func(c domain.Conflict) {
		key := c.GoalID + "|" + c.Field
		if seenConflict[key] {
			return
		}
		seenConflict[key] = true
		c.ID = ""
		report.Conflicts = append(report.Conflicts, c)
	}

	for _, ch := range changes {
		c := conflictFromChange(root, ch, []domain.PathNode{rootNode}, 0, ctx)
		addConflict(c)
		rootLayer.Conflicts = append(rootLayer.Conflicts, c)
	}
	report.Layers = append(report.Layers, rootLayer)

	// Layer reports for the full active subtree (BFS by tree depth), so the
	// UI can render every propagation layer even when a node has no item
	// conflict of its own. Indexes stay valid across slice appends.
	layerIndexByGoal := map[string]int{}
	depthByGoal := map[string]int{rootID: 0}
	queue := []string{rootID}
	for len(queue) > 0 {
		gid := queue[0]
		queue = queue[1:]
		for _, child := range ctx.ActiveChildren(gid) {
			if _, visited := depthByGoal[child.ID]; visited {
				continue
			}
			depthByGoal[child.ID] = depthByGoal[gid] + 1
			report.Layers = append(report.Layers, domain.LayerReport{
				Layer: depthByGoal[child.ID], GoalID: child.ID, GoalTitle: child.Title,
				Level: child.Level, OwnerID: child.OwnerID, OwnerName: ctx.UserName(child.OwnerID),
			})
			layerIndexByGoal[child.ID] = len(report.Layers) - 1
			queue = append(queue, child.ID)
		}
	}

	// Propagation over alignment links with carried new values.
	var pq []propagationChange
	for _, ch := range changes {
		pq = append(pq, propagationChange{
			goalID: rootID, field: ch.Field, oldValue: ch.OldValue, newValue: ch.NewValue,
			path: []domain.PathNode{rootNode},
		})
	}

	for len(pq) > 0 {
		pc := pq[0]
		pq = pq[1:]
		if _, ok := ctx.GoalByID(pc.goalID); !ok {
			continue
		}
		for _, child := range ctx.ActiveChildren(pc.goalID) {
			for _, link := range child.Links {
				if link.ParentGoalID != pc.goalID || link.ParentField != pc.field {
					continue
				}
				childValue, _ := GoalItemValue(child, link.ChildField)
				childNode := domain.PathNode{
					GoalID: child.ID, Title: child.Title, Level: child.Level,
					OwnerID: child.OwnerID, OwnerName: ctx.UserName(child.OwnerID),
					Layer: depthByGoal[child.ID],
				}
				path := append(append([]domain.PathNode{}, pc.path...), childNode)
				sev, reason := propagationSeverity(child, link.ChildField, ctx)
				c := domain.Conflict{
					GoalID: child.ID, GoalTitle: child.Title, Level: child.Level,
					OwnerID: child.OwnerID, OwnerName: ctx.UserName(child.OwnerID),
					Layer: childNode.Layer, Path: path,
					Field: link.ChildField, Label: FieldLabel(link.ChildField),
					Kind: domain.ChangeChanged, OldValue: childValue, NewValue: pc.newValue,
					Severity: sev, Reason: reason,
					CheckpointID: link.ChildCheckpoint,
				}
				if link.ChildCheckpoint != "" {
					done, cc, rc := CheckpointProgressStats(ctx.Progress, child.ID, link.ChildCheckpoint)
					c.HasProgress = rc > 0
					c.DoneCount = cc
					c.TotalCount = rc
					if done {
						c.Severity = domain.SeverityBlocking
						c.Reason = "该检查点已有完成记录；传播只标记冲突，不会自动覆盖进度或旧承诺。"
					}
				}
				addConflict(c)
				if idx, ok := layerIndexByGoal[child.ID]; ok {
					report.Layers[idx].Conflicts = append(report.Layers[idx].Conflicts, c)
				}
				// Carry the (possibly virtual) change one layer deeper.
				pq = append(pq, propagationChange{
					goalID: child.ID, field: link.ChildField,
					oldValue: childValue, newValue: pc.newValue, path: path,
				})
			}
		}
	}

	// Stable ordering of layers by depth then goal id.
	sort.SliceStable(report.Layers, func(i, j int) bool {
		if report.Layers[i].Layer != report.Layers[j].Layer {
			return report.Layers[i].Layer < report.Layers[j].Layer
		}
		return report.Layers[i].GoalID < report.Layers[j].GoalID
	})
	// Rebuild flattened conflicts in layer order for stable rendering/tests.
	report.Conflicts = nil
	for _, lr := range report.Layers {
		report.Conflicts = append(report.Conflicts, lr.Conflicts...)
	}

	report.Summary = summarize(report)
	return report
}

func ctxGoalHasActiveChild(ctx Context, goalID string) (domain.Goal, bool) {
	children := ctx.ActiveChildren(goalID)
	if len(children) == 0 {
		return domain.Goal{}, false
	}
	return children[0], true
}

func conflictFromChange(g domain.Goal, ch domain.FieldChange, path []domain.PathNode, layer int, ctx Context) domain.Conflict {
	c := domain.Conflict{
		GoalID: g.ID, GoalTitle: g.Title, Level: g.Level,
		OwnerID: g.OwnerID, OwnerName: ctx.UserName(g.OwnerID),
		Layer: layer, Path: path, Field: ch.Field, Label: ch.Label, Kind: ch.Kind,
		OldValue: ch.OldValue, NewValue: ch.NewValue, Severity: ch.Severity,
		Reason: ch.Reason, HasProgress: ch.HasProgress, DoneCount: ch.DoneCount,
		TotalCount: ch.TotalCount, CheckpointID: ch.CheckpointID,
	}
	if c.Reason == "" && ch.Severity == domain.SeverityWarning && g.Status == domain.StatusApproved {
		c.Reason = "目标已经主管确认，字段变更需要逐项复核；旧版本与进度可随时追溯。"
	}
	return c
}

func propagationSeverity(g domain.Goal, field string, ctx Context) (string, string) {
	if strings.HasPrefix(field, "checkpoint:") {
		return domain.SeverityInfo, "上级检查点日期沿对齐链接传播，需本目标负责人确认。"
	}
	if g.Status == domain.StatusApproved && (field == "targetValue" || field == "metric" || field == "title") {
		return domain.SeverityWarning, "该目标已确认并构成旧承诺，传播值不会自动覆盖，需负责人显式处理。"
	}
	return domain.SeverityInfo, "上级目标变更沿对齐链接传播到本项。"
}

func summarize(r domain.ChangeReport) domain.ReportSummary {
	s := domain.ReportSummary{ChangedFields: len(r.Changes)}
	goalSet := map[string]bool{}
	layerSet := map[int]bool{}
	for _, c := range r.Conflicts {
		s.ConflictItems++
		goalSet[c.GoalID] = true
		layerSet[c.Layer] = true
		if c.Severity == domain.SeverityBlocking {
			s.BlockingItems++
		}
		if c.HasProgress {
			s.ProgressProtected++
		}
	}
	s.AffectedGoals = len(goalSet)
	s.Layers = len(layerSet)
	return s
}

// ValidatePatch performs minimal server-side validation.
func ValidatePatch(p domain.GoalPatch) error {
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("目标名称不能为空")
	}
	if strings.TrimSpace(p.TargetValue) == "" {
		return fmt.Errorf("可衡量目标值不能为空（例如：P95 ≤ 200ms）")
	}
	for i, cp := range p.Checkpoints {
		if strings.TrimSpace(cp.Title) == "" {
			return fmt.Errorf("第 %d 个检查点标题不能为空", i+1)
		}
		if strings.TrimSpace(cp.Deadline) == "" {
			return fmt.Errorf("检查点「%s」缺少截止日期", cp.Title)
		}
		if _, err := time.Parse("2006-01-02", cp.Deadline); err != nil {
			return fmt.Errorf("检查点「%s」截止日期格式应为 YYYY-MM-DD", cp.Title)
		}
	}
	return nil
}

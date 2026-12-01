package service

import (
	"fmt"

	"goalflow/internal/domain"
	"goalflow/internal/engine"
	"goalflow/internal/store"
)

// PreviewChange runs the dry-run conflict/propagation analysis without
// persisting anything. The UI uses it to show item-by-item conflicts and the
// layer-by-layer propagation report before the supervisor confirms.
func (s *Service) PreviewChange(goalID string, patch domain.GoalPatch) (domain.ChangeReport, error) {
	var report domain.ChangeReport
	if err := engine.ValidatePatch(patch); err != nil {
		return domain.ChangeReport{}, badRequest("%s", err.Error())
	}
	found := false
	s.store.Read(func(db *domain.DB) {
		g, _ := findGoal(db, goalID)
		if g == nil || g.Status == domain.StatusDeleted {
			return
		}
		found = true
		ctx := engine.Context{Goals: db.Goals, Users: db.Users, Progress: db.Progress}
		report = engine.BuildReport(goalID, patch, ctx)
	})
	if !found {
		return domain.ChangeReport{}, notFound("目标不存在：%s", goalID)
	}
	if len(report.Changes) == 0 {
		return domain.ChangeReport{}, badRequest("补丁内容与当前版本一致，没有可预览的变更")
	}
	return report, nil
}

// ApplyResult is returned after a confirmed revision.
type ApplyResult struct {
	Report    domain.ChangeReport `json:"report"`
	Goal      domain.Goal         `json:"goal"`
	Conflicts []domain.Conflict   `json:"conflicts"`
	Event     domain.ChangeEvent  `json:"event"`
}

// ApplyChange creates a new root-goal revision and persists the conflict
// register. Root item conflicts are recorded as applied (the acting
// supervisor/owner is authoritative for the root); descendant conflicts are
// left open and never mutate descendant goals.
func (s *Service) ApplyChange(actorID, goalID string, patch domain.GoalPatch, note string, approve bool) (*ApplyResult, error) {
	now := s.now()
	var result ApplyResult
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		g, _ := findGoal(db, goalID)
		if g == nil || g.Status == domain.StatusDeleted {
			return notFound("目标不存在：%s", goalID)
		}
		// Employees may only trigger revisions through conflict resolution;
		// the revision endpoint is a supervisor/owner-of-upper-goal action.
		if actor.Role == "employee" && g.OwnerID != actor.ID {
			return forbidden("无权修订该目标")
		}
		if err := engine.ValidatePatch(patch); err != nil {
			return badRequest("%s", err.Error())
		}
		ctx := engine.Context{Goals: db.Goals, Users: db.Users, Progress: db.Progress}
		report := engine.BuildReport(goalID, patch, ctx)
		if len(report.Changes) == 0 {
			return badRequest("补丁内容与当前版本一致，没有检测到变化")
		}

		changeID := store.NextID(db, "ch")
		newVersion := g.Version + 1
		revised := engine.ApplyPatch(*g, patch)
		revised.Version = newVersion
		revised.UpdatedAt = now
		if approve && revised.Status == domain.StatusSubmitted {
			revised.Status = domain.StatusApproved
			t := now
			revised.ApprovedAt = &t
			revised.RejectReason = ""
		}
		*g = revised

		revID := fmt.Sprintf("rev-%s-v%d", goalID, newVersion)
		db.Revisions = append(db.Revisions, domain.GoalRevision{
			ID: revID, GoalID: goalID, Version: newVersion,
			Goal: cleanSnapshot(revised), ChangeKind: "revised",
			ActorID: actor.ID, ActorName: actor.Name, CreatedAt: now,
			ChangeNote: note,
		})

		persisted := make([]domain.Conflict, 0, len(report.Conflicts))
		for _, c := range report.Conflicts {
			c.ID = store.NextID(db, "cf")
			c.ChangeID = changeID
			c.CreatedAt = now
			if c.GoalID == goalID {
				c.Status = domain.ConflictApplied
				resolvedAt := now
				c.ResolvedAt = &resolvedAt
				c.ResolvedBy = actor.ID
				if note != "" {
					c.Resolution = note
				} else {
					c.Resolution = fmt.Sprintf("修订已生效，生成 v%d；历史版本、检查点 ID 与完成进度完整保留。", newVersion)
				}
			} else {
				c.Status = domain.ConflictOpen
			}
			db.Conflicts = append(db.Conflicts, c)
			persisted = append(persisted, c)
		}

		summary := fmt.Sprintf(
			"修订「%s」→ v%d：%d 项字段变更；逐层传播影响 %d 个目标、%d 个冲突项（阻断 %d，涉及进度 %d）",
			revised.Title, newVersion, len(report.Changes),
			report.Summary.AffectedGoals, report.Summary.ConflictItems,
			report.Summary.BlockingItems, report.Summary.ProgressProtected)
		ev := s.newEvent(db, "change_applied", actor.ID, &revised, changeID, revID, summary, note, now)
		audits = append(audits, ev)
		if approve {
			ev2 := s.newEvent(db, "goal_approved", actor.ID, &revised, changeID, revID,
				fmt.Sprintf("主管在逐项冲突复核后确认目标 v%d", newVersion), note, now)
			audits = append(audits, ev2)
		}

		result = ApplyResult{Report: report, Goal: decorate(revised, db), Conflicts: persisted, Event: ev}
		return nil
	})
	if err != nil {
		return nil, err
	}
	appendAudit(s.store, audits)
	return &result, nil
}

// ResolveConflict handles an explicit decision on one propagated conflict.
// "align" cuts a new employee revision that writes the propagated value
// while preserving checkpoint IDs and progress; "keep" leaves the goal
// untouched and records the explicit retention of the old commitment.
func (s *Service) ResolveConflict(actorID, conflictID string, req domain.ResolveRequest) (domain.Conflict, domain.Goal, error) {
	now := s.now()
	var outConflict domain.Conflict
	var outGoal domain.Goal
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		c, ci := findConflict(db, conflictID)
		if c == nil {
			return notFound("冲突不存在：%s", conflictID)
		}
		g, gi := findGoal(db, c.GoalID)
		if g == nil {
			return notFound("冲突关联目标不存在：%s", c.GoalID)
		}
		ownerOrManager := g.OwnerID == actor.ID || isManager(actor)
		if !ownerOrManager {
			return forbidden("只能处理自己目标上的冲突")
		}
		if c.Status == domain.ConflictAligned || c.Status == domain.ConflictKept || c.Status == domain.ConflictClosed {
			return conflictState("该冲突已处理（%s），如需变更请发起新的目标修订", c.Status)
		}

		note := req.Note
		switch req.Decision {
		case "align":
			if actor.Role == "employee" && g.OwnerID != actor.ID {
				return forbidden("只有目标负责人可以接受对齐")
			}
			newVersion := g.Version + 1
			updated := engine.ApplyConflictValue(*g, *c)
			updated.Version = newVersion
			updated.UpdatedAt = now
			*g = updated
			revID := fmt.Sprintf("rev-%s-v%d", g.ID, newVersion)
			db.Revisions = append(db.Revisions, domain.GoalRevision{
				ID: revID, GoalID: g.ID, Version: newVersion,
				Goal: cleanSnapshot(updated), ChangeKind: "aligned",
				ActorID: actor.ID, ActorName: actor.Name, CreatedAt: now,
				ChangeNote: "接受上级变更传播：" + c.Label + " " + c.OldValue + " → " + c.NewValue +
					"；检查点 ID 与进度保留。" + note,
			})
			c.Status = domain.ConflictAligned
			c.Resolution = fmt.Sprintf("负责人接受传播值并生成 v%d；已完成进度与旧记录保留。%s", newVersion, note)
			c.ResolvedBy = actor.ID
			ts := now
			c.ResolvedAt = &ts
			db.Conflicts[ci] = *c
			ev := s.newEvent(db, "conflict_aligned", actor.ID, &updated, c.ChangeID, revID,
				fmt.Sprintf("接受上级变更并对齐「%s」：%s %s → %s（目标 v%d，进度保留）",
					updated.Title, c.Label, c.OldValue, c.NewValue, newVersion), note, now)
			audits = append(audits, ev)
			outGoal = decorate(updated, db)
		case "keep":
			if actor.Role == "employee" && g.OwnerID != actor.ID {
				return forbidden("只有目标负责人可以保留旧承诺")
			}
			c.Status = domain.ConflictKept
			if note == "" {
				note = "负责人明确保留现有版本的承诺与检查点安排"
			}
			c.Resolution = note
			c.ResolvedBy = actor.ID
			ts := now
			c.ResolvedAt = &ts
			db.Conflicts[ci] = *c
			ev := s.newEvent(db, "conflict_kept", actor.ID, g, c.ChangeID, "",
				fmt.Sprintf("保留旧承诺「%s」：%s 维持 %s，未被自动覆盖", g.Title, c.Label, c.OldValue), note, now)
			audits = append(audits, ev)
			outGoal = decorate(*g, db)
		case "discuss":
			c.Status = domain.ConflictDiscuss
			c.Resolution = "发起协商：" + note
			c.ResolvedBy = actor.ID
			ts := now
			c.ResolvedAt = &ts
			db.Conflicts[ci] = *c
			ev := s.newEvent(db, "conflict_discuss", actor.ID, g, c.ChangeID, "",
				fmt.Sprintf("就「%s」的传播冲突发起协商：%s", g.Title, c.Label), note, now)
			audits = append(audits, ev)
			outGoal = decorate(*g, db)
		case "close":
			if !isManager(actor) {
				return forbidden("只有主管/总监可以关闭冲突")
			}
			c.Status = domain.ConflictClosed
			c.Resolution = note
			c.ResolvedBy = actor.ID
			ts := now
			c.ResolvedAt = &ts
			db.Conflicts[ci] = *c
			ev := s.newEvent(db, "conflict_closed", actor.ID, g, c.ChangeID, "",
				fmt.Sprintf("主管关闭冲突「%s」：%s", g.Title, c.Label), note, now)
			audits = append(audits, ev)
			outGoal = decorate(*g, db)
		default:
			return badRequest("未知的处理决定：%s（支持 align/keep/discuss/close）", req.Decision)
		}
		outConflict = *c
		_ = gi
		return nil
	})
	if err != nil {
		return domain.Conflict{}, domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return outConflict, outGoal, nil
}

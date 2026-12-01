// Package service implements the reviewable quarterly-goal use cases and
// enforces the central invariants: versioned content, append-only progress,
// and explicit conflict resolution instead of silent overwrite.
package service

import (
	"fmt"
	"os"
	"sort"
	"time"

	"goalflow/internal/domain"
	"goalflow/internal/engine"
	"goalflow/internal/mockmodel"
	"goalflow/internal/seed"
	"goalflow/internal/store"
)

// Error carries an HTTP-ish status code for the API layer.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func badRequest(format string, args ...any) error {
	return &Error{Status: 400, Msg: fmt.Sprintf(format, args...)}
}
func notFound(format string, args ...any) error {
	return &Error{Status: 404, Msg: fmt.Sprintf(format, args...)}
}
func forbidden(format string, args ...any) error {
	return &Error{Status: 403, Msg: fmt.Sprintf(format, args...)}
}
func conflictState(format string, args ...any) error {
	return &Error{Status: 409, Msg: fmt.Sprintf(format, args...)}
}

// Service wires the store and the mock model.
type Service struct {
	store *store.Store
	now   func() time.Time
	// Delay simulates model latency for the suggestion endpoint only.
	Delay time.Duration
}

// New creates a service with the real clock.
func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now, Delay: 250 * time.Millisecond}
}

// NewWithClock is intended for tests.
func NewWithClock(st *store.Store, now func() time.Time) *Service {
	return &Service{store: st, now: now}
}

// Clock returns the service clock.
func (s *Service) Clock() time.Time { return s.now() }

// Store exposes the underlying repository (diagnostics).
func (s *Service) Store() *store.Store { return s.store }

// StateResponse is the bootstrap snapshot for the single-page UI.
type StateResponse struct {
	Now       time.Time               `json:"now"`
	StorePath string                  `json:"storePath"`
	AuditPath string                  `json:"auditPath"`
	Users     []domain.User           `json:"users"`
	Goals     []domain.Goal           `json:"goals"`
	Revisions []domain.GoalRevision   `json:"revisions"`
	Progress  []domain.ProgressRecord `json:"progress"`
	Conflicts []domain.Conflict       `json:"conflicts"`
	Events    []domain.ChangeEvent    `json:"events"`
}

// State returns the full read model with derived counters.
func (s *Service) State() StateResponse {
	var resp StateResponse
	s.store.Read(func(db *domain.DB) {
		resp.Now = s.now()
		resp.StorePath = s.store.DBPath()
		resp.AuditPath = s.store.AuditPath()
		resp.Users = append([]domain.User{}, db.Users...)
		for _, g := range db.Goals {
			resp.Goals = append(resp.Goals, decorate(g, db))
		}
		resp.Revisions = append([]domain.GoalRevision{}, db.Revisions...)
		resp.Progress = append([]domain.ProgressRecord{}, db.Progress...)
		resp.Conflicts = append([]domain.Conflict{}, db.Conflicts...)
		evs := append([]domain.ChangeEvent{}, db.Events...)
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].CreatedAt.After(evs[j].CreatedAt) })
		resp.Events = evs
	})
	return resp
}

// AuditLog reads the append-only JSONL trail.
func (s *Service) AuditLog() ([]domain.ChangeEvent, error) {
	return s.store.ReadAudit()
}

// Suggest invokes the local mock model.
func (s *Service) Suggest(req domain.SuggestionRequest) (domain.Suggestion, error) {
	if len([]rune(req.Text)) < 4 {
		return domain.Suggestion{}, badRequest("请输入更完整的岗位目标描述（至少 4 个字符）")
	}
	if s.Delay > 0 {
		time.Sleep(s.Delay)
	}
	return mockmodel.Suggest(req, s.now()), nil
}

// ResetDemo restores the deterministic seed dataset and audit log.
func (s *Service) ResetDemo() error {
	db := seed.Seed()
	if err := s.store.Replace(db); err != nil {
		return err
	}
	if err := s.store.ResetAudit(); err != nil {
		return err
	}
	for _, ev := range db.Events {
		if err := s.store.AppendAudit(ev); err != nil {
			fmt.Fprintf(os.Stderr, "append audit: %v\n", err)
		}
	}
	return nil
}

// BootstrapSeed seeds an empty store on first run.
func (s *Service) BootstrapSeed() error {
	empty := false
	s.store.Read(func(db *domain.DB) { empty = len(db.Users) == 0 })
	if empty {
		return s.ResetDemo()
	}
	return nil
}

func findUser(db *domain.DB, id string) (domain.User, bool) {
	for _, u := range db.Users {
		if u.ID == id {
			return u, true
		}
	}
	return domain.User{}, false
}

func findGoal(db *domain.DB, id string) (*domain.Goal, int) {
	for i := range db.Goals {
		if db.Goals[i].ID == id {
			return &db.Goals[i], i
		}
	}
	return nil, -1
}

func findConflict(db *domain.DB, id string) (*domain.Conflict, int) {
	for i := range db.Conflicts {
		if db.Conflicts[i].ID == id {
			return &db.Conflicts[i], i
		}
	}
	return nil, -1
}

func actorName(db *domain.DB, actorID string) string {
	if u, ok := findUser(db, actorID); ok {
		return u.Name
	}
	return actorID
}

func (s *Service) newEvent(db *domain.DB, typ, actorID string, goal *domain.Goal, changeID, revisionID, summary, detail string, now time.Time) domain.ChangeEvent {
	ev := domain.ChangeEvent{
		ID:         store.NextID(db, "evt"),
		Type:       typ,
		ActorID:    actorID,
		ActorName:  actorName(db, actorID),
		ChangeID:   changeID,
		RevisionID: revisionID,
		Summary:    summary,
		Detail:     detail,
		CreatedAt:  now,
	}
	if goal != nil {
		ev.GoalID = goal.ID
		ev.GoalTitle = goal.Title
	}
	db.Events = append(db.Events, ev)
	return ev
}

func appendAudit(st *store.Store, evs []domain.ChangeEvent) {
	for _, ev := range evs {
		if err := st.AppendAudit(ev); err != nil {
			fmt.Fprintf(os.Stderr, "append audit %s: %v\n", ev.ID, err)
		}
	}
}

func decorate(g domain.Goal, db *domain.DB) domain.Goal {
	out := g
	done := engine.DoneCheckpointSet(db.Progress, g.ID)
	for cpID := range done {
		out.DoneCheckpoints = append(out.DoneCheckpoints, cpID)
	}
	sort.Strings(out.DoneCheckpoints)
	for _, p := range db.Progress {
		if p.GoalID == g.ID {
			out.ProgressCount++
		}
	}
	for _, c := range db.Conflicts {
		if c.GoalID == g.ID && c.Status == domain.ConflictOpen {
			out.OpenConflicts++
		}
	}
	return out
}

func cleanSnapshot(g domain.Goal) domain.Goal {
	g.OpenConflicts = 0
	g.DoneCheckpoints = nil
	g.ProgressCount = 0
	return g
}

func requireActor(db *domain.DB, actorID string) (domain.User, error) {
	u, ok := findUser(db, actorID)
	if !ok {
		return domain.User{}, badRequest("未知操作者：%s", actorID)
	}
	return u, nil
}

func isManager(u domain.User) bool {
	return u.Role == "manager" || u.Role == "director"
}

// CreateGoal persists a new draft produced from the suggestion flow.
func (s *Service) CreateGoal(actorID string, patch domain.GoalPatch, origin string) (domain.Goal, error) {
	now := s.now()
	var out domain.Goal
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		if err := engine.ValidatePatch(patch); err != nil {
			return badRequest("%s", err.Error())
		}
		quarter := patch.Quarter
		if quarter == "" {
			quarter = domain.Quarter2027Q1
		}
		g := engine.ApplyPatch(domain.Goal{
			ID:        store.NextID(db, "goal"),
			Quarter:   quarter,
			Level:     domain.LevelPersonal,
			OwnerID:   actor.ID,
			Status:    domain.StatusDraft,
			Version:   1,
			Origin:    origin,
			CreatedAt: now,
			UpdatedAt: now,
		}, patch)
		if g.Origin == "" {
			g.Origin = "manual"
		}
		db.Goals = append(db.Goals, g)
		db.Revisions = append(db.Revisions, domain.GoalRevision{
			ID: "rev-" + g.ID + "-v1", GoalID: g.ID, Version: 1,
			Goal: cleanSnapshot(g), ChangeKind: "created",
			ActorID: actor.ID, ActorName: actor.Name, CreatedAt: now, ChangeNote: "创建目标 v1",
		})
		ev := s.newEvent(db, "goal_created", actor.ID, &g, "", "rev-"+g.ID+"-v1",
			fmt.Sprintf("创建%s季度目标「%s」（%d 个检查点）", g.Quarter, g.Title, len(g.Checkpoints)),
			"来源："+g.Origin, now)
		audits = append(audits, ev)
		out = decorate(g, db)
		return nil
	})
	if err != nil {
		return domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return out, nil
}

// UpdateGoal edits a draft or rejected goal owned by the employee.
func (s *Service) UpdateGoal(actorID, goalID string, patch domain.GoalPatch) (domain.Goal, error) {
	now := s.now()
	var out domain.Goal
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
		if actor.Role == "employee" && g.OwnerID != actor.ID {
			return forbidden("只能编辑自己的目标")
		}
		if g.Status != domain.StatusDraft && g.Status != domain.StatusRejected {
			return conflictState("目标当前为 %s 状态；请先撤回，或由主管通过修订流程变更", g.Status)
		}
		if err := engine.ValidatePatch(patch); err != nil {
			return badRequest("%s", err.Error())
		}
		newVersion := g.Version + 1
		updated := engine.ApplyPatch(*g, patch)
		updated.Version = newVersion
		updated.Status = domain.StatusDraft
		updated.RejectReason = ""
		updated.UpdatedAt = now
		*g = updated
		db.Revisions = append(db.Revisions, domain.GoalRevision{
			ID: fmt.Sprintf("rev-%s-v%d", goalID, newVersion), GoalID: goalID, Version: newVersion,
			Goal: cleanSnapshot(updated), ChangeKind: "edited",
			ActorID: actor.ID, ActorName: actor.Name, CreatedAt: now, ChangeNote: "员工编辑保存",
		})
		ev := s.newEvent(db, "goal_edited", actor.ID, &updated, "", fmt.Sprintf("rev-%s-v%d", goalID, newVersion),
			fmt.Sprintf("编辑目标「%s」并保存为 v%d", updated.Title, newVersion), "", now)
		audits = append(audits, ev)
		out = decorate(updated, db)
		return nil
	})
	if err != nil {
		return domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return out, nil
}

// DeleteGoal soft-deletes a draft/rejected goal so the audit trail survives.
func (s *Service) DeleteGoal(actorID, goalID string) error {
	now := s.now()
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
		if actor.Role == "employee" && g.OwnerID != actor.ID {
			return forbidden("只能删除自己的目标")
		}
		if g.Status != domain.StatusDraft && g.Status != domain.StatusRejected {
			return conflictState("已提交/已确认的目标不能直接删除；请先撤回或走冲突处理")
		}
		g.Status = domain.StatusDeleted
		g.UpdatedAt = now
		ev := s.newEvent(db, "goal_deleted", actor.ID, g, "", "",
			fmt.Sprintf("删除目标「%s」（软删除，历史版本与记录保留）", g.Title), "", now)
		audits = append(audits, ev)
		return nil
	})
	if err != nil {
		return err
	}
	appendAudit(s.store, audits)
	return nil
}

// SubmitGoal sends a draft/rejected goal to the supervisor.
func (s *Service) SubmitGoal(actorID, goalID string) (domain.Goal, error) {
	return s.transition(actorID, goalID, domain.StatusSubmitted, "goal_submitted",
		func(g *domain.Goal, now time.Time) {
			t := now
			g.SubmittedAt = &t
			g.RejectReason = ""
		}, "提交主管确认")
}

// WithdrawGoal returns a submitted goal to draft.
func (s *Service) WithdrawGoal(actorID, goalID string) (domain.Goal, error) {
	return s.transition(actorID, goalID, domain.StatusDraft, "goal_withdrawn",
		func(g *domain.Goal, now time.Time) {}, "员工撤回目标，继续编辑")
}

func (s *Service) transition(actorID, goalID, targetStatus, eventType string,
	mutate func(*domain.Goal, time.Time), summary string) (domain.Goal, error) {
	now := s.now()
	var out domain.Goal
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
		if g.OwnerID != actor.ID && actor.Role == "employee" {
			return forbidden("只能操作自己的目标")
		}
		allowed := map[string]map[string]bool{
			domain.StatusSubmitted: {domain.StatusDraft: true, domain.StatusRejected: true},
			domain.StatusDraft:     {domain.StatusSubmitted: true},
		}[targetStatus]
		if !allowed[g.Status] {
			return conflictState("目标当前状态 %s，不能执行该操作", g.Status)
		}
		g.Status = targetStatus
		g.UpdatedAt = now
		mutate(g, now)
		ev := s.newEvent(db, eventType, actor.ID, g, "", "",
			fmt.Sprintf("「%s」%s", g.Title, summary), "", now)
		audits = append(audits, ev)
		out = decorate(*g, db)
		return nil
	})
	if err != nil {
		return domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return out, nil
}

// ApproveGoal confirms a submitted goal as the supervisor.
func (s *Service) ApproveGoal(actorID, goalID, note string) (domain.Goal, error) {
	now := s.now()
	var out domain.Goal
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		if !isManager(actor) {
			return forbidden("只有主管/总监可以确认目标")
		}
		g, _ := findGoal(db, goalID)
		if g == nil || g.Status == domain.StatusDeleted {
			return notFound("目标不存在：%s", goalID)
		}
		if g.Status != domain.StatusSubmitted {
			return conflictState("只有待确认的目标可以通过，当前状态：%s", g.Status)
		}
		g.Status = domain.StatusApproved
		g.UpdatedAt = now
		t := now
		g.ApprovedAt = &t
		summary := fmt.Sprintf("主管确认目标「%s」", g.Title)
		if note != "" {
			summary += "：" + note
		}
		ev := s.newEvent(db, "goal_approved", actor.ID, g, "", fmt.Sprintf("rev-%s-v%d", g.ID, g.Version), summary, note, now)
		audits = append(audits, ev)
		out = decorate(*g, db)
		return nil
	})
	if err != nil {
		return domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return out, nil
}

// RejectGoal sends a submitted goal back with a reason.
func (s *Service) RejectGoal(actorID, goalID, reason string) (domain.Goal, error) {
	if reason == "" {
		return domain.Goal{}, badRequest("退回修改必须填写原因")
	}
	now := s.now()
	var out domain.Goal
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		if !isManager(actor) {
			return forbidden("只有主管/总监可以退回目标")
		}
		g, _ := findGoal(db, goalID)
		if g == nil || g.Status == domain.StatusDeleted {
			return notFound("目标不存在：%s", goalID)
		}
		if g.Status != domain.StatusSubmitted {
			return conflictState("只有待确认的目标可以退回，当前状态：%s", g.Status)
		}
		g.Status = domain.StatusRejected
		g.RejectReason = reason
		g.UpdatedAt = now
		ev := s.newEvent(db, "goal_rejected", actor.ID, g, "", "",
			fmt.Sprintf("退回目标「%s」：%s", g.Title, reason), reason, now)
		audits = append(audits, ev)
		out = decorate(*g, db)
		return nil
	})
	if err != nil {
		return domain.Goal{}, err
	}
	appendAudit(s.store, audits)
	return out, nil
}

// AddCheckin appends immutable progress for a checkpoint.
func (s *Service) AddCheckin(actorID, goalID string, req domain.CheckinRequest) (domain.ProgressRecord, error) {
	now := s.now()
	if req.CheckpointID == "" {
		return domain.ProgressRecord{}, badRequest("缺少检查点 ID")
	}
	kind := req.Kind
	if kind == "" {
		kind = "complete"
	}
	if kind != "complete" && kind != "update" {
		return domain.ProgressRecord{}, badRequest("进展类型只能是 complete 或 update")
	}
	var rec domain.ProgressRecord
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
		cp := findCheckpoint(g, req.CheckpointID)
		if cp == nil {
			return badRequest("检查点不存在于当前版本：%s", req.CheckpointID)
		}
		rec = domain.ProgressRecord{
			ID:           store.NextID(db, "pr"),
			GoalID:       goalID,
			CheckpointID: req.CheckpointID,
			Revision:     g.Version,
			Kind:         kind,
			Note:         req.Note,
			ActorID:      actor.ID,
			CreatedAt:    now,
		}
		db.Progress = append(db.Progress, rec)
		verb := "更新进展"
		if kind == "complete" {
			verb = "完成检查点"
		}
		summary := fmt.Sprintf("%s「%s」", verb, cp.Title)
		if req.Note != "" {
			summary += "：" + truncate(req.Note, 60)
		}
		ev := s.newEvent(db, "progress_logged", actor.ID, g, "", "", summary, req.Note, now)
		audits = append(audits, ev)
		return nil
	})
	if err != nil {
		return domain.ProgressRecord{}, err
	}
	appendAudit(s.store, audits)
	return rec, nil
}

// DeleteCheckin removes a mistaken progress record (correction is audited).
func (s *Service) DeleteCheckin(actorID, recordID string) error {
	now := s.now()
	var audits []domain.ChangeEvent
	err := s.store.Update(func(db *domain.DB) error {
		actor, err := requireActor(db, actorID)
		if err != nil {
			return err
		}
		idx := -1
		var rec domain.ProgressRecord
		for i := range db.Progress {
			if db.Progress[i].ID == recordID {
				idx = i
				rec = db.Progress[i]
				break
			}
		}
		if idx < 0 {
			return notFound("进展记录不存在：%s", recordID)
		}
		g, _ := findGoal(db, rec.GoalID)
		if actor.Role == "employee" && (g == nil || g.OwnerID != actor.ID) {
			return forbidden("只能更正自己目标的进展记录")
		}
		db.Progress = append(db.Progress[:idx], db.Progress[idx+1:]...)
		ev := s.newEvent(db, "progress_corrected", actor.ID, g, "", "",
			fmt.Sprintf("更正/删除进展记录 %s（检查点 %s）", recordID, rec.CheckpointID), rec.Note, now)
		audits = append(audits, ev)
		return nil
	})
	if err != nil {
		return err
	}
	appendAudit(s.store, audits)
	return nil
}

func findCheckpoint(g *domain.Goal, cpID string) *domain.Checkpoint {
	for i := range g.Checkpoints {
		if g.Checkpoints[i].ID == cpID {
			return &g.Checkpoints[i]
		}
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

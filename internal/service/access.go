package service

import (
	"fmt"
	"strings"
	"time"

	"account-capability-control/internal/domain"
	"account-capability-control/internal/mockmodel"
)

type admission struct {
	Allowed       bool
	Reason        *domain.AdmissionReason
	Resolution    domain.ResolvedEntitlement
	Usage         domain.UsageSummary
	Model         domain.Model
	Completion    mockmodel.Completion
	TotalTokens   int
	Tools         []string
	Prompt        string
	ContextTokens int
}

func (s *Service) SubmitRequest(input RequestInput) (domain.RequestResult, error) {
	at := s.now().UTC()
	if input.RequestedAt != nil {
		at = input.RequestedAt.UTC()
	}
	var result domain.RequestResult
	err := s.store.Update(func(state *domain.State) error {
		decision := s.evaluate(*state, at, input.ModelID, input.Prompt, input.ContextTokens, input.EstimatedTokens, input.Tools)
		if !decision.Allowed {
			request, permission := recordDeniedRequest(state, at, s.now().UTC(), decision, "request")
			result = domain.RequestResult{
				Allowed:      false,
				Request:      request,
				Resolution:   decision.Resolution,
				Reason:       decision.Reason,
				PermissionID: permission.ID,
			}
			return nil
		}
		requestSeq := state.NextRequestSeq
		requestID := fmt.Sprintf("req-%04d", requestSeq)
		usageSeq := state.NextUsageSeq
		state.Usage = append(state.Usage, domain.UsageRecord{
			ID:                 fmt.Sprintf("usage-%04d", usageSeq),
			At:                 at,
			Kind:               "request",
			ReferenceID:        requestID,
			ModelID:            decision.Model.ID,
			ContextTokens:      decision.ContextTokens,
			TotalTokens:        decision.TotalTokens,
			PlanID:             decision.Resolution.Snapshot.PlanID,
			EntitlementEventID: decision.Resolution.EventID,
		})
		state.NextUsageSeq++
		request := domain.AccessRequest{
			ID:              requestID,
			TraceID:         fmt.Sprintf("trc-req-%04d", requestSeq),
			RequestedAt:     at,
			RecordedAt:      s.now().UTC(),
			ResolvedEventID: decision.Resolution.EventID,
			ResolvedVersion: decision.Resolution.Version,
			PlanID:          decision.Resolution.Snapshot.PlanID,
			ModelID:         decision.Model.ID,
			Prompt:          decision.Prompt,
			ContextTokens:   decision.ContextTokens,
			TotalTokens:     decision.TotalTokens,
			Tools:           append([]string(nil), decision.Tools...),
			Status:          domain.StatusAdmitted,
			MockResponse:    decision.Completion.Text,
		}
		state.Requests = append(state.Requests, request)
		state.NextRequestSeq++
		result = domain.RequestResult{
			Allowed:    true,
			Request:    request,
			Resolution: decision.Resolution,
		}
		return nil
	})
	return result, err
}

func (s *Service) StartTask(input TaskInput) (domain.TaskResult, error) {
	at := s.now().UTC()
	if input.RequestedAt != nil {
		at = input.RequestedAt.UTC()
	}
	duration := input.DurationMS
	if duration < 1000 {
		duration = 1000
	}
	var result domain.TaskResult
	err := s.store.Update(func(state *domain.State) error {
		decision := s.evaluate(*state, at, input.ModelID, input.Prompt, input.ContextTokens, input.EstimatedTokens, input.Tools)
		if !decision.Allowed {
			decision.Reason.Details["task_name"] = strings.TrimSpace(input.Name)
			permission := recordDeniedPermission(state, at, s.now().UTC(), decision, "task")
			result = domain.TaskResult{
				Allowed:      false,
				Resolution:   decision.Resolution,
				Reason:       decision.Reason,
				PermissionID: permission.ID,
			}
			return nil
		}
		seq := state.NextTaskSeq
		taskID := fmt.Sprintf("task-%04d", seq)
		finishAt := at.Add(time.Duration(duration) * time.Millisecond)
		task := domain.Task{
			ID:              taskID,
			TraceID:         fmt.Sprintf("trc-task-%04d", seq),
			Name:            strings.TrimSpace(input.Name),
			ModelID:         decision.Model.ID,
			Prompt:          decision.Prompt,
			ContextTokens:   decision.ContextTokens,
			Tools:           append([]string(nil), decision.Tools...),
			PlannedTokens:   decision.TotalTokens,
			DurationMS:      duration,
			RequestedAt:     at,
			StartedAt:       at,
			FinishAt:        finishAt,
			Status:          domain.StatusRunning,
			ResolvedEventID: decision.Resolution.EventID,
			ResolvedVersion: decision.Resolution.Version,
			StartupSnapshot: decision.Resolution.Snapshot.Clone(),
			MockResponse:    decision.Completion.Text,
		}
		if task.Name == "" {
			task.Name = "未命名后台任务"
		}
		usageSeq := state.NextUsageSeq
		state.Usage = append(state.Usage, domain.UsageRecord{
			ID:                 fmt.Sprintf("usage-%04d", usageSeq),
			At:                 at,
			Kind:               "task",
			ReferenceID:        task.ID,
			ModelID:            task.ModelID,
			ContextTokens:      task.ContextTokens,
			TotalTokens:        task.PlannedTokens,
			PlanID:             decision.Resolution.Snapshot.PlanID,
			EntitlementEventID: decision.Resolution.EventID,
		})
		state.NextUsageSeq++
		state.Tasks = append(state.Tasks, task)
		state.NextTaskSeq++
		result = domain.TaskResult{
			Allowed:    true,
			Task:       &task,
			Resolution: decision.Resolution,
		}
		return nil
	})
	return result, err
}

func (s *Service) Tasks() []domain.Task {
	state := s.store.Read()
	return materializeTasks(state.Tasks, s.now())
}

func (s *Service) evaluate(state domain.State, at time.Time, modelID, prompt string, contextTokens, estimatedTokens int, tools []string) admission {
	decision := admission{
		Prompt:        strings.TrimSpace(prompt),
		ContextTokens: contextTokens,
		Tools:         normalizeIDs(tools),
	}
	if decision.ContextTokens < 0 {
		decision.ContextTokens = 0
	}
	resolved, ok := resolveEvent(state, at)
	decision.Resolution = resolved
	if !ok {
		decision.Reason = &domain.AdmissionReason{
			Code:    "no_entitlement_version",
			Message: "请求时间没有可用的权益版本。",
			Details: map[string]any{"requested_at": at},
		}
		return decision
	}
	snapshot := resolved.Snapshot
	if at.Before(snapshot.BillingPeriodStart) || !at.Before(snapshot.BillingPeriodEnd) {
		decision.Reason = &domain.AdmissionReason{
			Code:    "billing_period_ended",
			Message: fmt.Sprintf("请求时间不在当前账期内（%s 至 %s）。", snapshot.BillingPeriodStart.Format(time.RFC3339), snapshot.BillingPeriodEnd.Format(time.RFC3339)),
			Details: map[string]any{
				"entitlement_version": resolved.Version,
				"period_start":        snapshot.BillingPeriodStart,
				"period_end":          snapshot.BillingPeriodEnd,
			},
		}
		return decision
	}
	model, ok := s.catalog.Model(strings.TrimSpace(modelID))
	if !ok {
		decision.Reason = &domain.AdmissionReason{
			Code:    "model_not_found",
			Message: fmt.Sprintf("模型 %q 不存在。", modelID),
			Details: map[string]any{"model_id": modelID},
		}
		return decision
	}
	decision.Model = model
	if !contains(snapshot.Models, model.ID) {
		decision.Reason = &domain.AdmissionReason{
			Code:    "model_not_entitled",
			Message: fmt.Sprintf("%s 套餐（权益版本 v%d）未包含模型 %s。", snapshot.PlanName, resolved.Version, model.Name),
			Details: map[string]any{
				"model_id":            model.ID,
				"entitlement_version": resolved.Version,
				"available_models":    s.catalog.ResolveNames(snapshot.Models),
			},
		}
		return decision
	}
	limit := s.catalog.EffectiveContext(domain.Plan{ContextLimit: snapshot.ContextLimit}, model.ID)
	if decision.ContextTokens > limit {
		decision.Reason = &domain.AdmissionReason{
			Code:    "context_limit_exceeded",
			Message: fmt.Sprintf("请求上下文 %d tokens 超过当前版本上限 %d tokens。", decision.ContextTokens, limit),
			Details: map[string]any{
				"context_tokens":      decision.ContextTokens,
				"context_limit":       limit,
				"plan_context_limit":  snapshot.ContextLimit,
				"model_context_limit": model.ContextLimit,
				"entitlement_version": resolved.Version,
			},
		}
		return decision
	}
	for _, toolID := range decision.Tools {
		if !contains(snapshot.Tools, toolID) {
			decision.Reason = &domain.AdmissionReason{
				Code:    "tool_not_entitled",
				Message: fmt.Sprintf("%s 套餐（权益版本 v%d）未包含工具 %s。", snapshot.PlanName, resolved.Version, toolID),
				Details: map[string]any{
					"tool_id":             toolID,
					"entitlement_version": resolved.Version,
					"available_tools":     s.catalog.ResolveNames(snapshot.Tools),
				},
			}
			return decision
		}
	}
	usage := usageFor(state, snapshot, at)
	decision.Usage = usage
	if usage.ActiveTasks >= snapshot.Concurrency {
		decision.Reason = &domain.AdmissionReason{
			Code:    "concurrency_limit_exceeded",
			Message: fmt.Sprintf("当前已有 %d 个运行中任务，达到 %s 套餐权益版本 v%d 的并发上限 %d。", usage.ActiveTasks, snapshot.PlanName, resolved.Version, snapshot.Concurrency),
			Details: map[string]any{
				"active_tasks":        usage.ActiveTasks,
				"concurrency_limit":   snapshot.Concurrency,
				"entitlement_version": resolved.Version,
			},
		}
		return decision
	}
	decision.Completion = s.model.Complete(model, decision.Prompt, decision.ContextTokens, decision.Tools)
	decision.TotalTokens = decision.Completion.TotalTokens
	if estimatedTokens > 0 {
		decision.TotalTokens = estimatedTokens
	}
	if decision.TotalTokens < decision.ContextTokens {
		decision.TotalTokens = decision.ContextTokens
	}
	if decision.TotalTokens > usage.RemainingTokens {
		decision.Reason = &domain.AdmissionReason{
			Code:    "token_quota_exceeded",
			Message: fmt.Sprintf("请求预计消耗 %d tokens，但权益版本 v%d 当前只剩 %d tokens（已用 %d / %d）。", decision.TotalTokens, resolved.Version, usage.RemainingTokens, usage.UsedTokens, snapshot.IncludedTokens),
			Details: map[string]any{
				"requested_tokens":    decision.TotalTokens,
				"remaining_tokens":    usage.RemainingTokens,
				"used_tokens":         usage.UsedTokens,
				"included_tokens":     snapshot.IncludedTokens,
				"entitlement_version": resolved.Version,
			},
		}
		return decision
	}
	decision.Allowed = true
	return decision
}

func recordDeniedRequest(state *domain.State, requestedAt, recordedAt time.Time, decision admission, kind string) (domain.AccessRequest, domain.PermissionRecord) {
	seq := state.NextRequestSeq
	request := domain.AccessRequest{
		ID:              fmt.Sprintf("req-%04d", seq),
		TraceID:         fmt.Sprintf("trc-req-%04d", seq),
		RequestedAt:     requestedAt,
		RecordedAt:      recordedAt,
		ResolvedEventID: decision.Resolution.EventID,
		ResolvedVersion: decision.Resolution.Version,
		PlanID:          decision.Resolution.Snapshot.PlanID,
		ModelID:         decision.Model.ID,
		Prompt:          decision.Prompt,
		ContextTokens:   decision.ContextTokens,
		TotalTokens:     decision.TotalTokens,
		Tools:           append([]string(nil), decision.Tools...),
		Status:          domain.StatusDenied,
		ReasonCode:      decision.Reason.Code,
		ReasonMessage:   decision.Reason.Message,
	}
	permissionSeq := state.NextPermissionSeq
	permission := domain.PermissionRecord{
		ID:        fmt.Sprintf("perm-%04d", permissionSeq),
		Sequence:  permissionSeq,
		At:        recordedAt,
		Action:    "request.denied." + decision.Reason.Code,
		Actor:     "系统准入控制",
		Reason:    decision.Reason.Message,
		TraceID:   request.TraceID,
		EventID:   decision.Resolution.EventID,
		RequestID: request.ID,
		Details: map[string]any{
			"reason_code":         decision.Reason.Code,
			"requested_at":        requestedAt,
			"model_id":            decision.Model.ID,
			"context_tokens":      decision.ContextTokens,
			"requested_tokens":    decision.TotalTokens,
			"entitlement_version": decision.Resolution.Version,
		},
	}
	if decision.Resolution.EventID != "" {
		permission.Before = snapshotPtr(decision.Resolution.Snapshot)
		permission.After = snapshotPtr(decision.Resolution.Snapshot)
	}
	mergeDetails(permission.Details, decision.Reason.Details)
	request.PermissionRecordID = permission.ID
	state.Requests = append(state.Requests, request)
	state.NextRequestSeq++
	state.Permissions = append(state.Permissions, permission)
	state.NextPermissionSeq++
	return request, permission
}

func recordDeniedPermission(state *domain.State, requestedAt, recordedAt time.Time, decision admission, kind string) domain.PermissionRecord {
	seq := state.NextPermissionSeq
	permission := domain.PermissionRecord{
		ID:       fmt.Sprintf("perm-%04d", seq),
		Sequence: seq,
		At:       recordedAt,
		Action:   kind + ".denied." + decision.Reason.Code,
		Actor:    "系统准入控制",
		Reason:   decision.Reason.Message,
		TraceID:  fmt.Sprintf("trc-%s-deny-%04d", kind, seq),
		EventID:  decision.Resolution.EventID,
		Details: map[string]any{
			"reason_code":         decision.Reason.Code,
			"requested_at":        requestedAt,
			"model_id":            decision.Model.ID,
			"context_tokens":      decision.ContextTokens,
			"requested_tokens":    decision.TotalTokens,
			"entitlement_version": decision.Resolution.Version,
		},
	}
	if decision.Resolution.EventID != "" {
		permission.Before = snapshotPtr(decision.Resolution.Snapshot)
		permission.After = snapshotPtr(decision.Resolution.Snapshot)
	}
	mergeDetails(permission.Details, decision.Reason.Details)
	state.Permissions = append(state.Permissions, permission)
	state.NextPermissionSeq++
	return permission
}

func mergeDetails(dst, src map[string]any) {
	for key, value := range src {
		if _, exists := dst[key]; !exists {
			dst[key] = value
		}
	}
}

func normalizeIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

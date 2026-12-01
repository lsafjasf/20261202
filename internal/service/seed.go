package service

import (
	"fmt"
	"time"

	"account-capability-control/internal/domain"
)

func (s *Service) seedState(now time.Time) domain.State {
	now = now.UTC().Truncate(time.Second)
	starter, ok := s.catalog.Plan("starter")
	if !ok {
		return domain.State{SchemaVersion: domain.SchemaVersion}
	}
	pro, _ := s.catalog.Plan("pro")
	scale, _ := s.catalog.Plan("scale")

	state := domain.State{
		SchemaVersion: domain.SchemaVersion,
		Account: domain.Account{
			ID:          "acct-0043",
			Name:        "林舟",
			Email:       "linzhou@example.local",
			Workspace:   "Northstar Studio",
			MemberSince: now.AddDate(0, -6, 0),
		},
	}

	start1 := now.AddDate(0, 0, -120)
	end1 := now.AddDate(0, 0, -90)
	start2 := now.AddDate(0, 0, -90)
	end2 := now.AddDate(0, 0, -60)
	start3 := now.AddDate(0, 0, -60)
	end3 := now.AddDate(0, 0, -30)
	start4 := now.AddDate(0, 0, -12)
	end4 := now.AddDate(0, 0, 18)

	events := []domain.EntitlementEvent{
		newSeedEvent(1, domain.EventInitial, start1, starter, start1, end1, "账号开通 Starter 套餐", "系统"),
		newSeedEvent(2, domain.EventUpgrade, start2, scale, start2, end2, "升级到 Scale，获得长上下文与全部工具", "林舟"),
		newSeedEvent(3, domain.EventDowngrade, start3, starter, start3, end3, "降级到 Starter，保留现有用量与变更快照", "林舟"),
		newSeedEvent(4, domain.EventRenewal, start4, pro, start4, end4, "续费 Pro，开启新的 30 天账期并恢复 Pro 权益", "林舟"),
	}
	state.Events = events
	state.NextEventSeq = len(events) + 1

	state.Permissions = []domain.PermissionRecord{
		seedPermission(1, now.AddDate(0, 0, -120), "entitlement.initial", "账号开通", events[0], nil, &events[0].Snapshot),
		seedPermission(2, start2, "entitlement.upgrade", "升级到 Scale", events[1], &events[0].Snapshot, &events[1].Snapshot),
		seedPermission(3, start3, "entitlement.downgrade", "降级到 Pro", events[2], &events[1].Snapshot, &events[2].Snapshot),
		seedPermission(4, start4, "entitlement.renewal", "续费并开启新账期", events[3], &events[2].Snapshot, &events[3].Snapshot),
	}
	state.NextPermissionSeq = 5

	usage := []domain.UsageRecord{
		seedUsage(1, now.AddDate(0, 0, -10), "request", "req-seed-0001", "mock-pro", 9000, 45200, pro.ID, events[3].ID),
		seedUsage(2, now.AddDate(0, 0, -7), "request", "req-seed-0002", "mock-pro", 12000, 62800, pro.ID, events[3].ID),
		seedUsage(3, now.AddDate(0, 0, -2), "request", "req-seed-0003", "mock-pro", 8000, 46880, pro.ID, events[3].ID),
	}
	state.Usage = usage
	state.NextUsageSeq = 4

	requests := []domain.AccessRequest{
		seedRequest("req-seed-0001", now.AddDate(0, 0, -10), events[3], "mock-pro", "总结本周的客户访谈并输出三个行动项。", 9000, 45200, []string{"web_search"}, domain.StatusAdmitted),
		seedRequest("req-seed-0002", now.AddDate(0, 0, -7), events[3], "mock-pro", "检查仓库中的并发控制实现并列出风险。", 12000, 62800, []string{"file_reader", "code_runner"}, domain.StatusAdmitted),
		seedRequest("req-seed-0003", now.AddDate(0, 0, -2), events[3], "mock-pro", "基于产品指标生成季度复盘提纲。", 8000, 46880, []string{"web_search"}, domain.StatusAdmitted),
	}
	denied := seedRequest("req-seed-0004", now.AddDate(0, 0, -5), events[3], "mock-pro", "一次性分析 310,000 tokens 的全量日志。", 12000, 310000, []string{"file_reader"}, domain.StatusDenied)
	denied.ReasonCode = "token_quota_exceeded"
	denied.ReasonMessage = "请求预计消耗 310,000 tokens，超过当前版本剩余 92,000 tokens 的可用额度。"
	denied.PermissionRecordID = "perm-seed-0005"
	requests = append(requests, denied)
	state.Requests = requests
	state.NextRequestSeq = 5

	permission := permissionForDenied(5, now.AddDate(0, 0, -5), denied, events[3], 108000, 92000)
	state.Permissions = append(state.Permissions, permission)
	state.NextPermissionSeq = 6

	taskStart := now.Add(-15 * time.Minute)
	task := domain.Task{
		ID:              "task-seed-0001",
		TraceID:         "trc-task-0001",
		Name:            "客户访谈批量摘要",
		ModelID:         "mock-pro",
		Prompt:          "批量摘要客户访谈并标记待跟进问题。",
		ContextTokens:   12000,
		Tools:           []string{"file_reader"},
		PlannedTokens:   18400,
		DurationMS:      int64(2 * time.Hour / time.Millisecond),
		RequestedAt:     taskStart,
		StartedAt:       taskStart,
		FinishAt:        taskStart.Add(2 * time.Hour),
		Status:          domain.StatusRunning,
		ResolvedEventID: events[3].ID,
		ResolvedVersion: events[3].Version,
		StartupSnapshot: events[3].Snapshot.Clone(),
		MockResponse:    "[Mock Pro · 本地 Mock] 任务已锁定启动时的 Pro 权益快照，后续套餐变更不会中断执行。",
	}
	state.Tasks = []domain.Task{task}
	state.NextTaskSeq = 2
	state.Usage = append(state.Usage, seedUsage(4, taskStart, "task", task.ID, "mock-pro", 12000, 18400, pro.ID, events[3].ID))
	state.NextUsageSeq = 5
	return state
}

func newSeedEvent(seq int, kind string, effective time.Time, plan domain.Plan, start, end time.Time, reason, actor string) domain.EntitlementEvent {
	return domain.EntitlementEvent{
		ID:          fmt.Sprintf("ent-%04d", seq),
		Sequence:    seq,
		Version:     seq,
		Kind:        kind,
		EffectiveAt: effective,
		RecordedAt:  effective,
		PlanID:      plan.ID,
		Snapshot:    snapshotFromPlan(plan, start, end),
		Reason:      reason,
		Actor:       actor,
		TraceID:     fmt.Sprintf("trc-ent-%04d", seq),
	}
}

func snapshotFromPlan(plan domain.Plan, start, end time.Time) domain.EntitlementSnapshot {
	return domain.EntitlementSnapshot{
		PlanID:                 plan.ID,
		PlanName:               plan.Name,
		Tier:                   plan.Tier,
		Models:                 append([]string(nil), plan.Models...),
		ContextLimit:           plan.ContextLimit,
		Tools:                  append([]string(nil), plan.Tools...),
		Concurrency:            plan.Concurrency,
		IncludedTokens:         plan.IncludedTokens,
		OverageAllowed:         plan.OverageAllowed,
		OveragePriceCentsPer1K: plan.OveragePriceCentsPer1K,
		BillingPeriodStart:     start.UTC(),
		BillingPeriodEnd:       end.UTC(),
	}
}

func seedPermission(seq int, at time.Time, action, reason string, event domain.EntitlementEvent, before, after *domain.EntitlementSnapshot) domain.PermissionRecord {
	return domain.PermissionRecord{
		ID:            fmt.Sprintf("perm-seed-%04d", seq),
		Sequence:      seq,
		At:            at.UTC(),
		Action:        action,
		Actor:         event.Actor,
		Reason:        reason,
		TraceID:       event.TraceID,
		EventID:       event.ID,
		SourceEventID: event.SourceEventID,
		Before:        cloneSnapshotPtr(before),
		After:         cloneSnapshotPtr(after),
	}
}

func seedUsage(seq int, at time.Time, kind, ref, model string, context, total int, planID, eventID string) domain.UsageRecord {
	return domain.UsageRecord{
		ID:                 fmt.Sprintf("usage-seed-%04d", seq),
		At:                 at.UTC(),
		Kind:               kind,
		ReferenceID:        ref,
		ModelID:            model,
		ContextTokens:      context,
		TotalTokens:        total,
		PlanID:             planID,
		EntitlementEventID: eventID,
	}
}

func seedRequest(id string, at time.Time, event domain.EntitlementEvent, model, prompt string, context, total int, tools []string, status string) domain.AccessRequest {
	return domain.AccessRequest{
		ID:              id,
		TraceID:         "trc-" + id,
		RequestedAt:     at.UTC(),
		RecordedAt:      at.UTC(),
		ResolvedEventID: event.ID,
		ResolvedVersion: event.Version,
		PlanID:          event.PlanID,
		ModelID:         model,
		Prompt:          prompt,
		ContextTokens:   context,
		TotalTokens:     total,
		Tools:           append([]string(nil), tools...),
		Status:          status,
	}
}

func permissionForDenied(seq int, at time.Time, request domain.AccessRequest, event domain.EntitlementEvent, used, remaining int) domain.PermissionRecord {
	return domain.PermissionRecord{
		ID:        fmt.Sprintf("perm-seed-%04d", seq),
		Sequence:  seq,
		At:        at.UTC(),
		Action:    "request.denied.token_quota_exceeded",
		Actor:     "系统准入控制",
		Reason:    request.ReasonMessage,
		TraceID:   request.TraceID,
		EventID:   event.ID,
		RequestID: request.ID,
		Before:    cloneSnapshotPtr(&event.Snapshot),
		After:     cloneSnapshotPtr(&event.Snapshot),
		Details: map[string]any{
			"reason_code":      request.ReasonCode,
			"requested_tokens": request.TotalTokens,
			"used_tokens":      used,
			"remaining_tokens": remaining,
			"included_tokens":  event.Snapshot.IncludedTokens,
		},
	}
}

func cloneSnapshotPtr(in *domain.EntitlementSnapshot) *domain.EntitlementSnapshot {
	if in == nil {
		return nil
	}
	return snapshotPtr(*in)
}

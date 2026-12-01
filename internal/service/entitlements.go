package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"account-capability-control/internal/domain"
)

type ChangeResult struct {
	Event      domain.EntitlementEvent    `json:"event"`
	Permission domain.PermissionRecord    `json:"permission_record"`
	Resolution domain.ResolvedEntitlement `json:"resolution"`
}

func (s *Service) Change(input ChangeInput) (ChangeResult, error) {
	recordedAt := s.now().UTC()
	effectiveAt := recordedAt
	if input.EffectiveAt != nil {
		effectiveAt = input.EffectiveAt.UTC()
	}
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if kind == "renew" {
		kind = domain.EventRenewal
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		reason = "账号所有者通过能力控制台发起权益变更"
	}
	actor := cleanActor(input.Actor)

	var result ChangeResult
	err := s.store.Update(func(state *domain.State) error {
		before, ok := resolveEvent(*state, effectiveAt)
		if !ok {
			return errors.New("当前时间没有可继承的权益版本")
		}
		var targetPlan domain.Plan
		var targetEvent domain.EntitlementEvent
		var targetSnapshot domain.EntitlementSnapshot

		switch kind {
		case domain.EventDowngrade, domain.EventUpgrade, domain.EventRenewal:
			planID := strings.TrimSpace(input.PlanID)
			if planID == "" && kind == domain.EventRenewal {
				planID = before.Snapshot.PlanID
			}
			plan, ok := s.catalog.Plan(planID)
			if !ok {
				return fmt.Errorf("套餐 %q 不存在", planID)
			}
			targetPlan = plan
			if kind == domain.EventDowngrade && plan.Tier >= before.Snapshot.Tier {
				return errors.New("降级目标必须低于当前套餐层级")
			}
			if kind == domain.EventUpgrade && plan.Tier <= before.Snapshot.Tier {
				return errors.New("升级目标必须高于当前套餐层级")
			}
			if kind == domain.EventRenewal && plan.Tier != before.Snapshot.Tier {
				return errors.New("续费必须保持当前套餐层级")
			}
			var periodStart, periodEnd time.Time
			if kind == domain.EventRenewal || !effectiveAt.Before(before.Snapshot.BillingPeriodEnd) {
				periodStart = effectiveAt
				periodEnd = effectiveAt.AddDate(0, 0, plan.PeriodDays)
			} else {
				periodStart = before.Snapshot.BillingPeriodStart
				periodEnd = before.Snapshot.BillingPeriodEnd
			}
			targetSnapshot = snapshotFromPlan(plan, periodStart, periodEnd)

		case domain.EventRollback:
			targetEventID := strings.TrimSpace(input.TargetEventID)
			if targetEventID == "" {
				return errors.New("回退需要指定目标权益事件")
			}
			found := false
			for _, event := range state.Events {
				if event.ID == targetEventID {
					targetEvent = event
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("目标权益事件 %q 不存在", targetEventID)
			}
			plan, ok := s.catalog.Plan(targetEvent.Snapshot.PlanID)
			if !ok {
				return fmt.Errorf("目标套餐 %q 不存在", targetEvent.Snapshot.PlanID)
			}
			targetPlan = plan
			targetSnapshot = targetEvent.Snapshot.Clone()
			targetSnapshot.PlanID = plan.ID
			targetSnapshot.PlanName = plan.Name
			targetSnapshot.Tier = plan.Tier
			targetSnapshot.BillingPeriodStart = before.Snapshot.BillingPeriodStart
			targetSnapshot.BillingPeriodEnd = before.Snapshot.BillingPeriodEnd

		default:
			return fmt.Errorf("不支持的权益变更类型 %q", kind)
		}

		seq := state.NextEventSeq
		event := domain.EntitlementEvent{
			ID:            fmt.Sprintf("ent-%04d", seq),
			Sequence:      seq,
			Version:       seq,
			Kind:          kind,
			EffectiveAt:   effectiveAt,
			RecordedAt:    recordedAt,
			PlanID:        targetPlan.ID,
			Snapshot:      targetSnapshot.Clone(),
			SourceEventID: before.EventID,
			Reason:        reason,
			Actor:         actor,
			TraceID:       fmt.Sprintf("trc-ent-%04d", seq),
		}
		if kind == domain.EventRollback {
			event.SourceEventID = targetEvent.ID
		}
		state.Events = append(state.Events, event)
		state.NextEventSeq++

		permissionSeq := state.NextPermissionSeq
		permission := domain.PermissionRecord{
			ID:            fmt.Sprintf("perm-%04d", permissionSeq),
			Sequence:      permissionSeq,
			At:            recordedAt,
			Action:        "entitlement." + kind,
			Actor:         actor,
			Reason:        reason,
			TraceID:       event.TraceID,
			EventID:       event.ID,
			SourceEventID: event.SourceEventID,
			Before:        snapshotPtr(before.Snapshot),
			After:         snapshotPtr(event.Snapshot),
			Details: map[string]any{
				"effective_at":         effectiveAt,
				"recorded_at":          recordedAt,
				"source_version":       before.Version,
				"new_version":          event.Version,
				"billing_period_start": event.Snapshot.BillingPeriodStart,
				"billing_period_end":   event.Snapshot.BillingPeriodEnd,
			},
		}
		if kind == domain.EventRollback {
			permission.RestoredSnapshot = snapshotPtr(targetEvent.Snapshot)
			permission.Details["restored_from_event"] = targetEvent.ID
			permission.Details["restored_from_version"] = targetEvent.Version
		}
		state.Permissions = append(state.Permissions, permission)
		state.NextPermissionSeq++

		resultEvent := event
		resultEvent.Snapshot = event.Snapshot.Clone()
		result = ChangeResult{
			Event:      resultEvent,
			Permission: permission,
			Resolution: domain.ResolvedEntitlement{
				EventID:     event.ID,
				Version:     event.Version,
				Kind:        event.Kind,
				EffectiveAt: event.EffectiveAt,
				Snapshot:    event.Snapshot.Clone(),
			},
		}
		return nil
	})
	if err != nil {
		return ChangeResult{}, err
	}
	return result, nil
}

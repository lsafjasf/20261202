package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"account-capability-control/internal/catalog"
	"account-capability-control/internal/domain"
	"account-capability-control/internal/mockmodel"
	"account-capability-control/internal/store"
)

type ChangeInput struct {
	Kind          string     `json:"kind"`
	PlanID        string     `json:"plan_id"`
	TargetEventID string     `json:"target_event_id"`
	Reason        string     `json:"reason"`
	Actor         string     `json:"actor"`
	EffectiveAt   *time.Time `json:"effective_at"`
}

type RequestInput struct {
	ModelID         string     `json:"model_id"`
	Prompt          string     `json:"prompt"`
	ContextTokens   int        `json:"context_tokens"`
	EstimatedTokens int        `json:"estimated_tokens"`
	Tools           []string   `json:"tools"`
	RequestedAt     *time.Time `json:"requested_at"`
	Actor           string     `json:"actor"`
}

type TaskInput struct {
	Name            string     `json:"name"`
	ModelID         string     `json:"model_id"`
	Prompt          string     `json:"prompt"`
	ContextTokens   int        `json:"context_tokens"`
	EstimatedTokens int        `json:"estimated_tokens"`
	Tools           []string   `json:"tools"`
	DurationMS      int64      `json:"duration_ms"`
	RequestedAt     *time.Time `json:"requested_at"`
	Actor           string     `json:"actor"`
}

type Service struct {
	store   *store.Store
	catalog *catalog.Catalog
	model   mockmodel.Client
	now     func() time.Time
}

func New(st *store.Store, cat *catalog.Catalog) (*Service, error) {
	return NewWithClock(st, cat, func() time.Time { return time.Now().UTC() })
}

func NewWithClock(st *store.Store, cat *catalog.Catalog, clock func() time.Time) (*Service, error) {
	s := &Service{
		store:   st,
		catalog: cat,
		model:   mockmodel.Client{},
		now:     clock,
	}
	state := st.Read()
	if len(state.Events) == 0 {
		if err := st.Update(func(dst *domain.State) error {
			if len(dst.Events) > 0 {
				return nil
			}
			*dst = s.seedState(s.now())
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Service) SetClock(clock func() time.Time) {
	s.now = clock
}

func (s *Service) Capabilities() (domain.Capabilities, error) {
	state := s.store.Read()
	now := s.now()
	current, ok := resolveEvent(state, now)
	if !ok {
		return domain.Capabilities{}, errors.New("no active entitlement event")
	}
	plan, ok := s.catalog.Plan(current.Snapshot.PlanID)
	if !ok {
		return domain.Capabilities{}, fmt.Errorf("active plan %s not found", current.Snapshot.PlanID)
	}
	usage := usageFor(state, current.Snapshot, now)
	options := s.planOptions(current.Snapshot)
	tasks := materializeTasks(state.Tasks, now)
	history := append([]domain.EntitlementEvent(nil), state.Events...)
	sortEventsDesc(history)
	permissions := append([]domain.PermissionRecord(nil), state.Permissions...)
	sort.Slice(permissions, func(i, j int) bool {
		if permissions[i].At.Equal(permissions[j].At) {
			return permissions[i].Sequence > permissions[j].Sequence
		}
		return permissions[i].At.After(permissions[j].At)
	})
	requests := append([]domain.AccessRequest(nil), state.Requests...)
	sort.Slice(requests, func(i, j int) bool {
		if requests[i].RequestedAt.Equal(requests[j].RequestedAt) {
			return requests[i].ID > requests[j].ID
		}
		return requests[i].RequestedAt.After(requests[j].RequestedAt)
	})
	if len(requests) > 20 {
		requests = requests[:20]
	}
	if len(permissions) > 40 {
		permissions = permissions[:40]
	}

	downgrades := make([]domain.PlanOption, 0)
	upgrades := make([]domain.PlanOption, 0)
	for _, option := range options {
		if option.Kind == domain.EventDowngrade {
			downgrades = append(downgrades, option)
		}
		if option.Kind == domain.EventUpgrade {
			upgrades = append(upgrades, option)
		}
	}
	previousID := ""
	if prev, ok := previousEvent(state, current.EventID); ok {
		previousID = prev.ID
	}
	return domain.Capabilities{
		ServerTime:        now,
		Account:           state.Account,
		Resolution:        current,
		CurrentPlan:       plan,
		Usage:             usage,
		Billing:           s.billing(state, current.Snapshot, usage),
		Catalog:           s.catalog.Raw,
		Options:           options,
		DowngradeOptions:  downgrades,
		UpgradeOptions:    upgrades,
		History:           history,
		PermissionRecords: permissions,
		Tasks:             tasks,
		Requests:          requests,
		PreviousEventID:   previousID,
	}, nil
}

func (s *Service) Resolve(at time.Time) domain.ResolutionView {
	state := s.store.Read()
	at = at.UTC()
	view := domain.ResolutionView{RequestedAt: at}
	current, ok := resolveEvent(state, at)
	if !ok {
		view.Reason = "该时间早于账号的首个权益事件。"
		return view
	}
	view.Found = true
	if selected, ok := eventByID(state, current.EventID); ok {
		view.Selected = eventCopy(selected)
	}
	usage := usageFor(state, current.Snapshot, at)
	view.Usage = &usage
	if prev, ok := previousEvent(state, current.EventID); ok {
		view.Previous = eventCopy(prev)
	}
	if next, ok := nextEvent(state, at); ok {
		view.Next = eventCopy(next)
	}
	return view
}

func eventByID(state domain.State, eventID string) (domain.EntitlementEvent, bool) {
	for _, event := range state.Events {
		if event.ID == eventID {
			return event, true
		}
	}
	return domain.EntitlementEvent{}, false
}

func (s *Service) planOptions(current domain.EntitlementSnapshot) []domain.PlanOption {
	out := make([]domain.PlanOption, 0, len(s.catalog.Raw.Plans)-1)
	modelNames := func(ids []string) []string { return s.catalog.ResolveNames(ids) }
	toolNames := func(ids []string) []string { return s.catalog.ResolveNames(ids) }
	for _, plan := range s.catalog.Raw.Plans {
		if plan.ID == current.PlanID {
			continue
		}
		kind := "change"
		switch {
		case plan.Tier > current.Tier:
			kind = domain.EventUpgrade
		case plan.Tier < current.Tier:
			kind = domain.EventDowngrade
		}
		out = append(out, domain.PlanOption{
			Plan:             plan,
			Kind:             kind,
			RemovedModels:    modelNames(catalog.MissingStrings(current.Models, plan.Models)),
			AddedModels:      modelNames(catalog.MissingStrings(plan.Models, current.Models)),
			LostTools:        toolNames(catalog.MissingStrings(current.Tools, plan.Tools)),
			GainedTools:      toolNames(catalog.MissingStrings(plan.Tools, current.Tools)),
			ContextDelta:     plan.ContextLimit - current.ContextLimit,
			ConcurrencyDelta: plan.Concurrency - current.Concurrency,
			TokensDelta:      plan.IncludedTokens - current.IncludedTokens,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Plan.Tier < out[j].Plan.Tier })
	return out
}

func (s *Service) billing(state domain.State, snapshot domain.EntitlementSnapshot, usage domain.UsageSummary) domain.BillingSummary {
	plan, ok := s.catalog.Plan(snapshot.PlanID)
	if !ok {
		plan = domain.Plan{PriceCents: 0}
	}
	overageTokens := usage.UsedTokens - snapshot.IncludedTokens
	if overageTokens < 0 {
		overageTokens = 0
	}
	usageCents := 0
	if snapshot.OverageAllowed && overageTokens > 0 {
		units := (overageTokens + 999) / 1000
		usageCents = units * snapshot.OveragePriceCentsPer1K
	}
	subtotal := plan.PriceCents + usageCents
	tax := subtotal * s.catalog.Raw.BillingMock.TaxRateBPS / 10000
	prefix := s.catalog.Raw.BillingMock.InvoicePrefix
	if prefix == "" {
		prefix = "MOCK-INV"
	}
	return domain.BillingSummary{
		InvoiceID:      fmt.Sprintf("%s-%s-%s", prefix, snapshot.BillingPeriodStart.Format("200601"), state.Account.ID),
		Currency:       s.catalog.Raw.Currency,
		PeriodStart:    snapshot.BillingPeriodStart,
		PeriodEnd:      snapshot.BillingPeriodEnd,
		PlanPriceCents: plan.PriceCents,
		UsageCents:     usageCents,
		TaxCents:       tax,
		TotalCents:     subtotal + tax,
		Status:         "mock",
		Note:           s.catalog.Raw.BillingMock.Note,
	}
}

func resolveEvent(state domain.State, at time.Time) (domain.ResolvedEntitlement, bool) {
	events := append([]domain.EntitlementEvent(nil), state.Events...)
	sortEventsAsc(events)
	var selected *domain.EntitlementEvent
	for i := range events {
		if events[i].EffectiveAt.After(at) {
			continue
		}
		maybe := &events[i]
		if selected == nil || !maybe.EffectiveAt.Before(selected.EffectiveAt) ||
			(maybe.EffectiveAt.Equal(selected.EffectiveAt) && maybe.Sequence > selected.Sequence) {
			selected = maybe
		}
	}
	if selected == nil {
		return domain.ResolvedEntitlement{}, false
	}
	return domain.ResolvedEntitlement{
		EventID:     selected.ID,
		Version:     selected.Version,
		Kind:        selected.Kind,
		EffectiveAt: selected.EffectiveAt,
		Snapshot:    selected.Snapshot.Clone(),
	}, true
}

func previousEvent(state domain.State, eventID string) (domain.EntitlementEvent, bool) {
	events := append([]domain.EntitlementEvent(nil), state.Events...)
	sortEventsAsc(events)
	for i, event := range events {
		if event.ID == eventID {
			if i == 0 {
				return domain.EntitlementEvent{}, false
			}
			return events[i-1], true
		}
	}
	return domain.EntitlementEvent{}, false
}

func nextEvent(state domain.State, at time.Time) (domain.EntitlementEvent, bool) {
	events := append([]domain.EntitlementEvent(nil), state.Events...)
	sortEventsAsc(events)
	for _, event := range events {
		if event.EffectiveAt.After(at) {
			return event, true
		}
	}
	return domain.EntitlementEvent{}, false
}

func usageFor(state domain.State, snapshot domain.EntitlementSnapshot, at time.Time) domain.UsageSummary {
	summary := domain.UsageSummary{
		IncludedTokens:   snapshot.IncludedTokens,
		PeriodStart:      snapshot.BillingPeriodStart,
		PeriodEnd:        snapshot.BillingPeriodEnd,
		ConcurrencyLimit: snapshot.Concurrency,
	}
	for _, record := range state.Usage {
		if record.At.Before(snapshot.BillingPeriodStart) || !record.At.Before(snapshot.BillingPeriodEnd) || record.At.After(at) {
			continue
		}
		summary.UsedTokens += record.TotalTokens
	}
	for _, task := range state.Tasks {
		if !task.StartedAt.After(at) && task.FinishAt.After(at) {
			summary.ActiveTasks++
		}
	}
	for _, request := range state.Requests {
		if request.RequestedAt.Before(snapshot.BillingPeriodStart) || !request.RequestedAt.Before(snapshot.BillingPeriodEnd) || request.RequestedAt.After(at) {
			continue
		}
		if request.Status == domain.StatusDenied {
			summary.DeniedRequests++
		} else {
			summary.AdmittedRequests++
		}
	}
	summary.RemainingTokens = snapshot.IncludedTokens - summary.UsedTokens
	if summary.RemainingTokens < 0 {
		summary.RemainingTokens = 0
	}
	if snapshot.IncludedTokens > 0 {
		summary.PercentUsed = float64(summary.UsedTokens) / float64(snapshot.IncludedTokens) * 100
	}
	return summary
}

func materializeTasks(tasks []domain.Task, now time.Time) []domain.Task {
	out := append([]domain.Task(nil), tasks...)
	for i := range out {
		if !out[i].FinishAt.After(now) && out[i].Status != domain.StatusComplete {
			completed := out[i].FinishAt
			out[i].Status = domain.StatusComplete
			out[i].CompletedAt = &completed
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

func sortEventsAsc(events []domain.EntitlementEvent) {
	sort.Slice(events, func(i, j int) bool {
		if events[i].EffectiveAt.Equal(events[j].EffectiveAt) {
			return events[i].Sequence < events[j].Sequence
		}
		return events[i].EffectiveAt.Before(events[j].EffectiveAt)
	})
}

func sortEventsDesc(events []domain.EntitlementEvent) {
	sort.Slice(events, func(i, j int) bool {
		if events[i].EffectiveAt.Equal(events[j].EffectiveAt) {
			return events[i].Sequence > events[j].Sequence
		}
		return events[i].EffectiveAt.After(events[j].EffectiveAt)
	})
}

func eventCopy(event domain.EntitlementEvent) *domain.EntitlementEvent {
	copy := event
	copy.Snapshot = event.Snapshot.Clone()
	return &copy
}

func snapshotPtr(snapshot domain.EntitlementSnapshot) *domain.EntitlementSnapshot {
	copy := snapshot.Clone()
	return &copy
}

func cleanActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "账号所有者"
	}
	return actor
}

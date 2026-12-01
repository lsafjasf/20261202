package service

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"account-capability-control/internal/catalog"
	"account-capability-control/internal/domain"
	"account-capability-control/internal/store"
)

type testClock struct {
	current time.Time
}

func (c *testClock) Now() time.Time { return c.current }

func testSetup(t *testing.T) (*Service, *store.Store, *testClock) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	catalogPath := filepath.Join(filepath.Dir(file), "..", "..", "data", "catalog.json")
	cat, err := catalog.Load(catalogPath)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	clock := &testClock{current: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	svc, err := NewWithClock(st, cat, clock.Now)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return svc, st, clock
}

func TestRequestUsesEntitlementVersionAtRequestTime(t *testing.T) {
	svc, _, clock := testSetup(t)
	effective := clock.current.Add(time.Hour)
	result, err := svc.Change(ChangeInput{
		Kind:        domain.EventDowngrade,
		PlanID:      "starter",
		Reason:      "未来生效的降级",
		EffectiveAt: &effective,
	})
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if result.Event.Snapshot.PlanID != "starter" {
		t.Fatalf("want starter event, got %s", result.Event.Snapshot.PlanID)
	}

	before := clock.current.Add(30 * time.Minute)
	beforeResult, err := svc.SubmitRequest(RequestInput{
		ModelID:       "mock-pro",
		Prompt:        "检查未来事件前的新请求",
		ContextTokens: 4000,
		RequestedAt:   &before,
	})
	if err != nil {
		t.Fatalf("request before effective time: %v", err)
	}
	if !beforeResult.Allowed {
		t.Fatalf("request before effective time should use Pro: %s", beforeResult.Reason.Code)
	}
	if beforeResult.Request.ResolvedEventID != "ent-0004" {
		t.Fatalf("before request resolved %s, want ent-0004", beforeResult.Request.ResolvedEventID)
	}

	after := effective.Add(5 * time.Minute)
	afterResult, err := svc.SubmitRequest(RequestInput{
		ModelID:       "mock-pro",
		Prompt:        "检查降级后的新请求",
		ContextTokens: 4000,
		RequestedAt:   &after,
	})
	if err != nil {
		t.Fatalf("request after effective time: %v", err)
	}
	if afterResult.Allowed || afterResult.Reason == nil || afterResult.Reason.Code != "model_not_entitled" {
		t.Fatalf("request after effective time should be model_not_entitled, got %+v", afterResult)
	}
	if afterResult.Request.ResolvedVersion != result.Event.Version {
		t.Fatalf("after request resolved v%d, want v%d", afterResult.Request.ResolvedVersion, result.Event.Version)
	}

	resolutionBefore := svc.Resolve(before)
	resolutionAfter := svc.Resolve(after)
	if !resolutionBefore.Found || resolutionBefore.Selected.Version != 4 {
		t.Fatalf("unexpected resolution before: %+v", resolutionBefore)
	}
	if !resolutionAfter.Found || resolutionAfter.Selected.Version != result.Event.Version {
		t.Fatalf("unexpected resolution after: %+v", resolutionAfter)
	}
}

func TestDowngradeDoesNotInterruptRunningTaskSnapshot(t *testing.T) {
	svc, _, clock := testSetup(t)
	taskResult, err := svc.StartTask(TaskInput{
		Name:            "降级期间继续运行",
		ModelID:         "mock-pro",
		Prompt:          "处理长任务",
		ContextTokens:   5000,
		EstimatedTokens: 8000,
		Tools:           []string{"file_reader"},
		DurationMS:      int64(5 * time.Minute / time.Millisecond),
	})
	if err != nil {
		t.Fatalf("start task: %v", err)
	}
	if !taskResult.Allowed || taskResult.Task.StartupSnapshot.PlanID != "pro" {
		t.Fatalf("task should start with Pro snapshot: %+v", taskResult)
	}
	taskID := taskResult.Task.ID

	if _, err := svc.Change(ChangeInput{Kind: domain.EventDowngrade, PlanID: "starter", Reason: "立即降级"}); err != nil {
		t.Fatalf("downgrade: %v", err)
	}
	requestResult, err := svc.SubmitRequest(RequestInput{
		ModelID:         "mock-pro",
		Prompt:          "降级后的新请求",
		ContextTokens:   3000,
		EstimatedTokens: 4000,
	})
	if err != nil {
		t.Fatalf("request after downgrade: %v", err)
	}
	if requestResult.Allowed || requestResult.Reason.Code != "model_not_entitled" {
		t.Fatalf("new request should be rejected after downgrade: %+v", requestResult)
	}

	clock.current = clock.current.Add(6 * time.Minute)
	tasks := svc.Tasks()
	var runningTask *domain.Task
	for i := range tasks {
		if tasks[i].ID == taskID {
			runningTask = &tasks[i]
			break
		}
	}
	if runningTask == nil {
		t.Fatalf("task %s missing", taskID)
	}
	if runningTask.Status != domain.StatusComplete {
		t.Fatalf("task status = %s, want completed", runningTask.Status)
	}
	if runningTask.StartupSnapshot.PlanID != "pro" || runningTask.ResolvedVersion != 4 {
		t.Fatalf("task snapshot changed after downgrade: %+v", runningTask.StartupSnapshot)
	}
}

func TestTokenQuotaDenialHasReasonAndPermissionRecord(t *testing.T) {
	svc, st, _ := testSetup(t)
	result, err := svc.SubmitRequest(RequestInput{
		ModelID:         "mock-pro",
		Prompt:          "触发超额",
		ContextTokens:   4000,
		EstimatedTokens: 50000,
		Tools:           []string{"web_search"},
	})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if result.Allowed {
		t.Fatal("over-quota request should be denied")
	}
	if result.Reason == nil || result.Reason.Code != "token_quota_exceeded" {
		t.Fatalf("reason = %+v, want token_quota_exceeded", result.Reason)
	}
	if result.Reason.Details["remaining_tokens"] != 26720 {
		t.Fatalf("remaining = %v, want 26720", result.Reason.Details["remaining_tokens"])
	}
	if result.PermissionID == "" || result.Request.PermissionRecordID != result.PermissionID {
		t.Fatalf("missing traceable permission id: %+v", result)
	}
	state := st.Read()
	var record *domain.PermissionRecord
	for i := range state.Permissions {
		if state.Permissions[i].ID == result.PermissionID {
			record = &state.Permissions[i]
			break
		}
	}
	if record == nil {
		t.Fatalf("permission record %s not stored", result.PermissionID)
	}
	if record.Before == nil || record.After == nil || record.Before.PlanID != "pro" || record.After.PlanID != "pro" {
		t.Fatalf("denial should retain before/after snapshot: %+v", record)
	}
	if record.Details["reason_code"] != "token_quota_exceeded" || record.RequestID != result.Request.ID {
		t.Fatalf("permission details not traceable: %+v", record)
	}
}

func TestAdmissionReasonsAreDeterministic(t *testing.T) {
	reject := func(t *testing.T, input RequestInput, want string) {
		t.Helper()
		svc, _, _ := testSetup(t)
		result, err := svc.SubmitRequest(input)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		if result.Allowed || result.Reason == nil || result.Reason.Code != want {
			t.Fatalf("reason = %+v, want %s", result.Reason, want)
		}
	}

	t.Run("model_not_entitled", func(t *testing.T) {
		reject(t, RequestInput{ModelID: "mock-reasoner", Prompt: "test", ContextTokens: 1000}, "model_not_entitled")
	})
	t.Run("context_limit_exceeded", func(t *testing.T) {
		reject(t, RequestInput{ModelID: "mock-pro", Prompt: "test", ContextTokens: 70000}, "context_limit_exceeded")
	})
	t.Run("tool_not_entitled", func(t *testing.T) {
		reject(t, RequestInput{ModelID: "mock-pro", Prompt: "test", ContextTokens: 1000, Tools: []string{"image_vision"}}, "tool_not_entitled")
	})
	t.Run("concurrency_limit_exceeded", func(t *testing.T) {
		svc, _, _ := testSetup(t)
		for i := 0; i < 4; i++ {
			result, err := svc.StartTask(TaskInput{
				Name:            "fill concurrency",
				ModelID:         "mock-pro",
				Prompt:          "task",
				ContextTokens:   1000,
				EstimatedTokens: 2000,
				DurationMS:      int64(5 * time.Minute / time.Millisecond),
			})
			if err != nil || !result.Allowed {
				t.Fatalf("fill task %d rejected: %+v %v", i, result.Reason, err)
			}
		}
		result, err := svc.SubmitRequest(RequestInput{
			ModelID:         "mock-pro",
			Prompt:          "one too many",
			ContextTokens:   1000,
			EstimatedTokens: 100,
		})
		if err != nil {
			t.Fatalf("sixth request: %v", err)
		}
		if result.Allowed || result.Reason == nil || result.Reason.Code != "concurrency_limit_exceeded" {
			t.Fatalf("reason = %+v, want concurrency_limit_exceeded", result.Reason)
		}
	})
}

func TestRollbackRestoresHistoricalQuotaAndKeepsSnapshots(t *testing.T) {
	svc, st, _ := testSetup(t)
	result, err := svc.Change(ChangeInput{
		Kind:          domain.EventRollback,
		TargetEventID: "ent-0003",
		Reason:        "撤销误降级",
	})
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if result.Event.Snapshot.PlanID != "starter" || result.Event.Snapshot.IncludedTokens != 40000 {
		t.Fatalf("rollback did not restore quota: %+v", result.Event.Snapshot)
	}
	if result.Event.Snapshot.BillingPeriodStart != result.Permission.Before.BillingPeriodStart {
		t.Fatal("rollback should inherit current billing period")
	}
	if result.Permission.RestoredSnapshot == nil || result.Permission.RestoredSnapshot.IncludedTokens != 40000 {
		t.Fatalf("restored snapshot missing: %+v", result.Permission)
	}
	state := st.Read()
	for _, event := range state.Events {
		if event.ID == "ent-0003" && event.Snapshot.IncludedTokens != 40000 {
			t.Fatalf("historical event was mutated: %+v", event.Snapshot)
		}
	}
	request, err := svc.SubmitRequest(RequestInput{
		ModelID:         "mock-lite",
		Prompt:          "回退后的新请求",
		ContextTokens:   3000,
		EstimatedTokens: 5000,
	})
	if err != nil {
		t.Fatalf("request after rollback: %v", err)
	}
	if request.Allowed || request.Reason.Code != "token_quota_exceeded" {
		t.Fatalf("restored old quota should bound new requests: %+v", request)
	}
}

func TestRenewalStartsNewBillingPeriodAndResetsUsage(t *testing.T) {
	svc, _, _ := testSetup(t)
	result, err := svc.Change(ChangeInput{Kind: domain.EventRenewal, Reason: "续费"})
	if err != nil {
		t.Fatalf("renewal: %v", err)
	}
	if result.Event.Snapshot.BillingPeriodStart.Format("2006-01-02") != "2026-12-02" {
		t.Fatalf("renewal period start = %s", result.Event.Snapshot.BillingPeriodStart)
	}
	caps, err := svc.Capabilities()
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}
	if caps.Usage.UsedTokens != 0 || caps.Usage.RemainingTokens != 200000 {
		t.Fatalf("renewal should reset usage: %+v", caps.Usage)
	}
	request, err := svc.SubmitRequest(RequestInput{
		ModelID:         "mock-lite",
		Prompt:          "续费后的请求",
		ContextTokens:   3000,
		EstimatedTokens: 5000,
	})
	if err != nil {
		t.Fatalf("request after renewal: %v", err)
	}
	if !request.Allowed {
		t.Fatalf("request after renewal should be allowed: %s", request.Reason.Code)
	}
}

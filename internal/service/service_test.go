package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"weeklyreport/internal/model"
	"weeklyreport/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return New(st)
}

func allSourceIDs(svc *Service) CreateReportInput {
	taskIDs := make([]string, 0)
	for _, task := range svc.store.ListTasks() {
		taskIDs = append(taskIDs, task.ID)
	}
	meetingIDs := make([]string, 0)
	for _, meeting := range svc.store.ListMeetings() {
		meetingIDs = append(meetingIDs, meeting.ID)
	}
	riskIDs := make([]string, 0)
	for _, risk := range svc.store.ListRisks() {
		riskIDs = append(riskIDs, risk.ID)
	}
	return CreateReportInput{
		Title: "测试周报", WeekStart: "2026-11-30", WeekEnd: "2026-12-06",
		TaskIDs: taskIDs, MeetingIDs: meetingIDs, RiskIDs: riskIDs,
	}
}

func TestMonthCrossTrigger(t *testing.T) {
	svc := newTestService(t)
	report, err := svc.CreateReport(allSourceIDs(svc))
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	triggers, err := svc.Triggers(report.ID)
	if err != nil {
		t.Fatalf("triggers: %v", err)
	}
	if len(triggers) != 1 || triggers[0].Reason != model.ReasonMonthCross {
		t.Fatalf("triggers = %+v, want single month_cross", triggers)
	}

	if _, changed, err := svc.Recalculate(report.ID, model.ReasonMonthCross, "跨月"); err != nil {
		t.Fatalf("recalc: %v", err)
	} else if len(changed) != 3 {
		t.Fatalf("changed = %v, want all 3 unlocked sections", changed)
	}

	triggers, _ = svc.Triggers(report.ID)
	if len(triggers) != 0 {
		t.Fatalf("month_cross trigger should clear after recalculation, got %+v", triggers)
	}
}

func TestSameMonthHasNoCrossTrigger(t *testing.T) {
	svc := newTestService(t)
	input := allSourceIDs(svc)
	input.WeekStart, input.WeekEnd = "2026-12-07", "2026-12-13"
	report, err := svc.CreateReport(input)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	triggers, _ := svc.Triggers(report.ID)
	if len(triggers) != 0 {
		t.Fatalf("same-month report must not trigger month_cross, got %+v", triggers)
	}
}

func TestStatusRegressionTriggerAndLockedRecalc(t *testing.T) {
	svc := newTestService(t)
	svc.now = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC) }
	report, err := svc.CreateReport(allSourceIDs(svc))
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	doneTaskID := ""
	for _, task := range svc.store.ListTasks() {
		if task.Status == model.StatusDone {
			doneTaskID = task.ID
			break
		}
	}
	if doneTaskID == "" {
		t.Fatal("seed data must contain a done task")
	}

	if _, _, err := svc.store.UpdateTaskStatus(doneTaskID, model.StatusInProgress, "2026-12-02T10:00:00Z"); err != nil {
		t.Fatalf("status update: %v", err)
	}
	triggers, _ := svc.Triggers(report.ID)
	if len(triggers) != 2 {
		t.Fatalf("triggers = %+v, want month_cross + status_regression", triggers)
	}
	foundRegression := false
	for _, trigger := range triggers {
		if trigger.Reason == model.ReasonStatusRegression {
			foundRegression = true
		}
	}
	if !foundRegression {
		t.Fatalf("status_regression trigger missing: %+v", triggers)
	}

	// Lock achievements; its done-task item must survive the recalculation.
	if _, err := svc.SetSectionLocked(report.ID, model.SectionAchievements, true); err != nil {
		t.Fatalf("lock: %v", err)
	}
	lockedItems := len(report.Sections[model.SectionAchievements].Items)

	recalculated, changed, err := svc.Recalculate(report.ID, model.ReasonStatusRegression, "回退")
	if err != nil {
		t.Fatalf("recalc: %v", err)
	}
	for _, key := range changed {
		if key == model.SectionAchievements {
			t.Fatal("locked achievements must not be recalculated")
		}
	}
	if len(recalculated.Sections[model.SectionAchievements].Items) != lockedItems {
		t.Fatal("locked achievements items changed during recalculation")
	}

	triggers, _ = svc.Triggers(report.ID)
	for _, trigger := range triggers {
		if trigger.Reason == model.ReasonStatusRegression {
			t.Fatal("regression trigger must clear after recalculation")
		}
	}
}

func TestSendLocksAndFreezesVersion(t *testing.T) {
	svc := newTestService(t)
	report, err := svc.CreateReport(allSourceIDs(svc))
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	sent, err := svc.Send(report.ID)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if sent.Status != model.ReportSent || sent.Version != 1 || len(sent.Versions) != 1 {
		t.Fatalf("unexpected sent report: %+v", sent)
	}
	for _, section := range sent.Sections {
		if !section.Locked {
			t.Fatalf("section %s must be locked after sending", section.Key)
		}
	}

	if _, _, err := svc.Recalculate(sent.ID, model.ReasonManual, ""); !errors.Is(err, ErrReportLocked) {
		t.Fatalf("recalc after send = %v, want ErrReportLocked", err)
	}
	if _, err := svc.UpdateItemText(sent.ID, model.SectionPlans, "plans-1", "篡改"); !errors.Is(err, ErrReportLocked) {
		t.Fatalf("edit after send = %v, want ErrReportLocked", err)
	}
	if _, err := svc.Send(sent.ID); !errors.Is(err, ErrReportLocked) {
		t.Fatalf("duplicate send = %v, want ErrReportLocked", err)
	}

	// The immutable snapshot retains source refs for item-level traceability.
	version := sent.Versions[0]
	firstItem := version.Sections[model.SectionAchievements].Items[0]
	if len(firstItem.SourceRefs) == 0 || firstItem.SourceRefs[0].Snapshot.Title == "" {
		t.Fatalf("version snapshot lost source traceability: %+v", firstItem)
	}

	markdown, err := svc.ExportMarkdown(sent.ID, 1)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(markdown, "来源：") {
		t.Fatal("exported markdown must contain per-item source tags")
	}
}

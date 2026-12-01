package onboarding

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	service, err := NewService(path)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service, path
}

func createTestChecklist(t *testing.T, service *Service) *Checklist {
	t.Helper()
	checklist, err := service.Create(CreateChecklistInput{
		EmployeeName: "测试新人",
		Position:     "backend",
		StartDate:    "2030-03-04",
		Actor:        "测试管理员",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return checklist
}

func findTaskByKey(checklist *Checklist, key string) *Task {
	for index := range checklist.Tasks {
		if checklist.Tasks[index].TemplateKey == key {
			return &checklist.Tasks[index]
		}
	}
	return nil
}

func TestCreateGeneratesDependentPlan(t *testing.T) {
	service, _ := newTestService(t)
	checklist := createTestChecklist(t, service)
	if len(checklist.Tasks) != 11 {
		t.Fatalf("generated tasks = %d, want 11", len(checklist.Tasks))
	}
	if checklist.ModelSummary == "" || len(checklist.ModelTips) == 0 {
		t.Fatal("local mock model should provide a summary and tips")
	}
	account := findTaskByKey(checklist, "account-sso")
	if account == nil || account.DueDate != "2030-02-25" {
		t.Fatalf("account due date = %v, want 2030-02-25", account)
	}
	security := findTaskByKey(checklist, "training-security")
	if security == nil || len(security.DependsOn) != 1 || security.DependsOn[0] != account.ID {
		t.Fatal("security training should depend on account provisioning")
	}
	if checklist.ChangeLogs[0].Type != "created" {
		t.Fatal("creation should append an audit log")
	}
}

func TestDateChangePreservesCompletedAndReschedulesPending(t *testing.T) {
	service, _ := newTestService(t)
	checklist := createTestChecklist(t, service)
	account := findTaskByKey(checklist, "account-sso")
	completed, err := service.UpdateTask(checklist.ID, account.ID, UpdateTaskInput{Action: "complete", Actor: "测试管理员"})
	if err != nil {
		t.Fatalf("complete task: %v", err)
	}
	oldDue := findTaskByKey(completed, "account-sso").DueDate

	updated, impact, err := service.UpdateDetails(checklist.ID, UpdateChecklistInput{
		Position: "backend", StartDate: "2030-03-11",
		Actor: "测试管理员", Reason: "入职顺延一周",
	})
	if err != nil {
		t.Fatalf("UpdateDetails() error = %v", err)
	}
	accountAfter := findTaskByKey(updated, "account-sso")
	if accountAfter.Status != StatusCompleted || accountAfter.DueDate != oldDue {
		t.Fatal("completed task must keep status and original due date")
	}
	if impact.Preserved != 1 || impact.Rescheduled == 0 || !impact.DateChanged {
		t.Fatalf("unexpected impact: %+v", impact)
	}
	contract := findTaskByKey(updated, "documents-contract")
	if contract.DueDate != "2030-02-25" {
		t.Fatalf("contract due date = %s, want 2030-02-25", contract.DueDate)
	}
	lastLog := updated.ChangeLogs[len(updated.ChangeLogs)-1]
	if lastLog.FromStartDate != "2030-03-04" || lastLog.ToStartDate != "2030-03-11" {
		t.Fatalf("audit dates = %s -> %s", lastLog.FromStartDate, lastLog.ToStartDate)
	}
}

func TestPositionChangeAddsRoleTaskAndTracksHandoff(t *testing.T) {
	service, _ := newTestService(t)
	checklist, err := service.Create(CreateChecklistInput{
		EmployeeName: "转岗新人", Position: "product", StartDate: "2030-04-01", Actor: "测试管理员",
	})
	if err != nil {
		t.Fatal(err)
	}
	special := findTaskByKey(checklist, "training-specific-product")
	if special == nil {
		t.Fatal("product checklist should include its role-specific task")
	}
	if _, err := service.UpdateTask(checklist.ID, special.ID, UpdateTaskInput{Action: "complete", Actor: "测试管理员"}); err != nil {
		t.Fatal(err)
	}
	updated, impact, err := service.UpdateDetails(checklist.ID, UpdateChecklistInput{
		Position: "backend", StartDate: "2030-04-01",
		Actor: "测试管理员", Reason: "岗位调整为后端工程师",
	})
	if err != nil {
		t.Fatalf("UpdateDetails() error = %v", err)
	}
	if impact.Added != 1 || impact.Removed != 0 || impact.Preserved != 1 {
		t.Fatalf("unexpected position impact: %+v", impact)
	}
	legacy := findTaskByKey(updated, "training-specific-product")
	if legacy == nil || !legacy.Legacy || legacy.Status != StatusCompleted {
		t.Fatal("completed old role task should be retained as legacy")
	}
	added := findTaskByKey(updated, "training-specific-backend")
	if added == nil || added.Owner != "陈序" {
		t.Fatalf("new backend task owner = %v, want 陈序", added)
	}
	manager := findTaskByKey(updated, "contact-manager")
	if manager.Owner != "周远" {
		t.Fatalf("manager owner = %s, want 周远", manager.Owner)
	}
	history := manager.OwnerHistory[len(manager.OwnerHistory)-1]
	if history.From != "林岚" || history.To != "周远" || !strings.Contains(history.Reason, "岗位变更") {
		t.Fatalf("unexpected handoff event: %+v", history)
	}
}

func TestOwnerAssignmentAddAndDeleteArePersisted(t *testing.T) {
	service, path := newTestService(t)
	checklist := createTestChecklist(t, service)
	manager := findTaskByKey(checklist, "contact-manager")
	assigned, err := service.UpdateTask(checklist.ID, manager.ID, UpdateTaskInput{
		Action: "assign", Owner: "顾言", Note: "主管出差，先由导师沟通", Actor: "测试管理员",
	})
	if err != nil {
		t.Fatalf("assign owner: %v", err)
	}
	manager = findTaskByKey(assigned, "contact-manager")
	if manager.Owner != "顾言" {
		t.Fatalf("owner = %s, want 顾言", manager.Owner)
	}
	if len(manager.OwnerHistory) != 2 || manager.OwnerHistory[1].From != "周远" {
		t.Fatalf("owner history not recorded: %+v", manager.OwnerHistory)
	}

	added, err := service.AddTask(checklist.ID, AddTaskInput{
		Title: "准备首周项目背景", Category: CategoryTraining, Owner: "陈序",
		DueDate: "2030-03-01", Note: "整理项目材料", Actor: "测试管理员",
	})
	if err != nil {
		t.Fatalf("AddTask() error = %v", err)
	}
	var manualID string
	for _, task := range added.Tasks {
		if task.Manual && task.Title == "准备首周项目背景" {
			manualID = task.ID
		}
	}
	if manualID == "" {
		t.Fatal("manual task was not added")
	}

	reopened, err := NewService(path)
	if err != nil {
		t.Fatalf("reopen service: %v", err)
	}
	persisted, err := reopened.Get(checklist.ID)
	if err != nil {
		t.Fatal(err)
	}
	if findTaskByKey(persisted, "contact-manager").Owner != "顾言" {
		t.Fatal("owner assignment should survive JSON reload")
	}
	if taskIndex(persisted, manualID) < 0 {
		t.Fatal("manual task should survive JSON reload")
	}

	deleted, err := reopened.DeleteTask(checklist.ID, manualID, "测试管理员", "不再需要")
	if err != nil {
		t.Fatalf("DeleteTask() error = %v", err)
	}
	if taskIndex(deleted, manualID) >= 0 {
		t.Fatal("manual task was not deleted")
	}
	lastLog := deleted.ChangeLogs[len(deleted.ChangeLogs)-1]
	if lastLog.Type != "task_deleted" || lastLog.Reason != "不再需要" {
		t.Fatalf("unexpected delete audit log: %+v", lastLog)
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	service, _ := newTestService(t)
	if _, err := service.Create(CreateChecklistInput{EmployeeName: "", Position: "backend", StartDate: "2030-01-01"}); err == nil {
		t.Fatal("empty employee name should be rejected")
	}
	if _, err := service.Create(CreateChecklistInput{EmployeeName: "测试", Position: "unknown", StartDate: "2030-01-01"}); err == nil {
		t.Fatal("unknown position should be rejected")
	}
	checklist := createTestChecklist(t, service)
	if _, _, err := service.UpdateDetails(checklist.ID, UpdateChecklistInput{
		Position: checklist.Position, StartDate: checklist.StartDate,
	}); err == nil {
		t.Fatal("unchanged schedule should be rejected")
	}
}

func TestFutureDateCalculationUsesLocalCalendar(t *testing.T) {
	start := time.Date(2030, time.March, 4, 12, 0, 0, 0, time.Local)
	if got := formatDate(start.AddDate(0, 0, -14)); got != "2030-02-18" {
		t.Fatalf("date calculation = %s, want 2030-02-18", got)
	}
}

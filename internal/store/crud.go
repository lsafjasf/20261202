package store

import (
	"fmt"

	"weeklyreport/internal/model"
)

// ----- Tasks -----

func (s *Store) ListTasks() []model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.tasks)
}

func (s *Store) GetTask(id string) (model.Task, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, task := range s.tasks {
		if task.ID == id {
			return task, true
		}
	}
	return model.Task{}, false
}

// CreateTask stores a new task, assigning its ID and initial history.
func (s *Store) CreateTask(task model.Task, now string) (model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.taskSeq++
	task.ID = fmt.Sprintf("task-%d", s.taskSeq)
	task.Status = model.StatusTodo
	task.UpdatedAt = now
	task.History = []model.StatusEvent{{From: "", To: model.StatusTodo, At: now}}
	s.tasks = append(s.tasks, task)
	if err := s.persistLocked(); err != nil {
		return model.Task{}, err
	}
	return task, nil
}

// UpdateTaskStatus moves a task to a new status, recording whether the move
// is a regression (a lower rank than the current status).
func (s *Store) UpdateTaskStatus(id, status, now string) (model.Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for index := range s.tasks {
		task := &s.tasks[index]
		if task.ID != id {
			continue
		}
		previous := task.Status
		regressed := model.StatusRank(status) < model.StatusRank(previous)
		task.Status = status
		task.UpdatedAt = now
		task.History = append(task.History, model.StatusEvent{
			From: previous, To: status, At: now, Regressed: regressed,
		})
		if err := s.persistLocked(); err != nil {
			return model.Task{}, regressed, err
		}
		return *task, regressed, nil
	}
	return model.Task{}, false, ErrNotFound
}

// ----- Meetings -----

func (s *Store) ListMeetings() []model.Meeting {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.meetings)
}

// ----- Risks -----

func (s *Store) ListRisks() []model.Risk {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.risks)
}

// ----- Reports -----

func (s *Store) ListReports() []model.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	reports := make([]model.Report, 0, len(s.reports))
	for _, id := range sortedReportIDs(s.reports) {
		reports = append(reports, s.reports[id])
	}
	return reports
}

func (s *Store) GetReport(id string) (model.Report, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report, ok := s.reports[id]
	return report, ok
}

// CreateReport persists a newly generated report and assigns its ID.
func (s *Store) CreateReport(report model.Report) (model.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reportSeq++
	report.ID = fmt.Sprintf("report-%d", s.reportSeq)
	s.reports[report.ID] = report
	if err := s.persistLocked(); err != nil {
		return model.Report{}, err
	}
	return report, nil
}

// SaveReport replaces a whole report (used by section edits, recalculation
// and sending).
func (s *Store) SaveReport(report model.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.reports[report.ID]; !ok {
		return ErrNotFound
	}
	s.reports[report.ID] = report
	return s.persistLocked()
}

// clone returns a value copy so callers cannot mutate store state directly.
func clone[T any](items []T) []T {
	copied := make([]T, len(items))
	copy(copied, items)
	return copied
}

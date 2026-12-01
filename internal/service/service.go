// Package service implements report workflows on top of the JSON store.
package service

import (
	"errors"
	"fmt"
	"time"

	"weeklyreport/internal/generator"
	"weeklyreport/internal/model"
	"weeklyreport/internal/store"
)

// Sentinel errors mapped to HTTP status codes by the handler layer.
var (
	ErrNotFound      = errors.New("report not found")
	ErrReportLocked  = errors.New("report already sent and locked")
	ErrSectionLocked = errors.New("section is locked")
	ErrBadSection    = errors.New("unknown section key")
)

type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

func (s *Service) timestamp() string {
	return s.now().UTC().Format(time.RFC3339)
}

// CreateReportInput carries the selected source record IDs.
type CreateReportInput struct {
	Title      string   `json:"title"`
	WeekStart  string   `json:"weekStart"`
	WeekEnd    string   `json:"weekEnd"`
	TaskIDs    []string `json:"taskIds"`
	MeetingIDs []string `json:"meetingIds"`
	RiskIDs    []string `json:"riskIds"`
}

// CreateReport assembles the source bundle and runs the mock generator.
func (s *Service) CreateReport(input CreateReportInput) (model.Report, error) {
	if _, err := parseDate(input.WeekStart); err != nil {
		return model.Report{}, fmt.Errorf("invalid weekStart: %w", err)
	}
	if _, err := parseDate(input.WeekEnd); err != nil {
		return model.Report{}, fmt.Errorf("invalid weekEnd: %w", err)
	}

	now := s.timestamp()
	bundle, err := s.bundle(input.TaskIDs, input.MeetingIDs, input.RiskIDs)
	if err != nil {
		return model.Report{}, err
	}

	report := model.Report{
		Title:     input.Title,
		WeekStart: input.WeekStart,
		WeekEnd:   input.WeekEnd,
		Status:    model.ReportDraft,
		Version:   0,
		Sources:   model.ReportSources{TaskIDs: input.TaskIDs, MeetingIDs: input.MeetingIDs, RiskIDs: input.RiskIDs},
		Sections:  generator.Build(bundle, now),
		RecalcLog: []model.RecalcEvent{},
		Versions:  []model.ReportVersion{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if report.Title == "" {
		report.Title = fmt.Sprintf("周报草稿 %s 至 %s", input.WeekStart, input.WeekEnd)
	}
	return s.store.CreateReport(report)
}

// bundle resolves selected IDs against current source records.
func (s *Service) bundle(taskIDs, meetingIDs, riskIDs []string) (generator.Bundle, error) {
	bundle := generator.Bundle{}
	tasks := s.store.ListTasks()
	taskByID := map[string]model.Task{}
	for _, task := range tasks {
		taskByID[task.ID] = task
	}
	for _, id := range taskIDs {
		task, ok := taskByID[id]
		if !ok {
			return bundle, fmt.Errorf("task %s: %w", id, ErrNotFound)
		}
		bundle.Tasks = append(bundle.Tasks, task)
	}

	meetings := s.store.ListMeetings()
	meetingByID := map[string]model.Meeting{}
	for _, meeting := range meetings {
		meetingByID[meeting.ID] = meeting
	}
	for _, id := range meetingIDs {
		meeting, ok := meetingByID[id]
		if !ok {
			return bundle, fmt.Errorf("meeting %s: %w", id, ErrNotFound)
		}
		bundle.Meetings = append(bundle.Meetings, meeting)
	}

	risks := s.store.ListRisks()
	riskByID := map[string]model.Risk{}
	for _, risk := range risks {
		riskByID[risk.ID] = risk
	}
	for _, id := range riskIDs {
		risk, ok := riskByID[id]
		if !ok {
			return bundle, fmt.Errorf("risk %s: %w", id, ErrNotFound)
		}
		bundle.Risks = append(bundle.Risks, risk)
	}
	return bundle, nil
}

func parseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}

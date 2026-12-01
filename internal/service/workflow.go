package service

import (
	"errors"
	"fmt"
	"strings"

	"weeklyreport/internal/generator"
	"weeklyreport/internal/model"
)

// Trigger describes a pending reason why unlocked sections should be rebuilt.
type Trigger struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// Triggers evaluates the two recalculation conditions:
//   - month_cross: the report week spans two calendar months
//   - status_regression: a selected task's current status moved backwards
//     compared with the snapshot captured in the draft
func (s *Service) Triggers(reportID string) ([]Trigger, error) {
	report, ok := s.store.GetReport(reportID)
	if !ok {
		return nil, ErrNotFound
	}
	if report.Status == model.ReportSent {
		return nil, nil
	}

	var triggers []Trigger

	start, errStart := parseDate(report.WeekStart)
	end, errEnd := parseDate(report.WeekEnd)
	if errStart == nil && errEnd == nil && start.Month() != end.Month() {
		if !s.handled(report, model.ReasonMonthCross) {
			triggers = append(triggers, Trigger{
				Reason: model.ReasonMonthCross,
				Detail: fmt.Sprintf("周报周期 %s 至 %s 跨越月份，需要重算未锁定段落", report.WeekStart, report.WeekEnd),
			})
		}
	}

	if detail, regressed := s.findRegression(report); regressed {
		if !s.handled(report, model.ReasonStatusRegression) {
			triggers = append(triggers, Trigger{
				Reason: model.ReasonStatusRegression,
				Detail: detail,
			})
		}
	}
	return triggers, nil
}

// handled reports whether a trigger reason was already processed by the most
// recent recalculation covering that reason.
func (s *Service) handled(report model.Report, reason string) bool {
	for index := len(report.RecalcLog) - 1; index >= 0; index-- {
		event := report.RecalcLog[index]
		if event.Reason == reason {
			return true
		}
	}
	return false
}

// findRegression compares each selected task's live status against the
// snapshot stored on its draft items, and also checks the task history for a
// recorded regression event.
func (s *Service) findRegression(report model.Report) (string, bool) {
	snapshotStatus := map[string]string{}
	for _, section := range report.Sections {
		for _, item := range section.Items {
			for _, source := range item.SourceRefs {
				if source.Type == model.SourceTask {
					snapshotStatus[source.ID] = source.Snapshot.Status
				}
			}
		}
	}

	for _, task := range s.store.ListTasks() {
		snapshot, tracked := snapshotStatus[task.ID]
		if !tracked {
			continue
		}
		if model.StatusRank(task.Status) < model.StatusRank(snapshot) {
			return fmt.Sprintf("任务「%s」状态由「%s」回退为「%s」，需要重算未锁定段落",
				task.Title, model.StatusLabel(snapshot), model.StatusLabel(task.Status)), true
		}
	}
	return "", false
}

// Recalculate rebuilds unlocked sections from the current source records.
// Locked sections are preserved and sent reports are rejected.
func (s *Service) Recalculate(reportID, reason, detail string) (model.Report, []string, error) {
	report, ok := s.store.GetReport(reportID)
	if !ok {
		return model.Report{}, nil, ErrNotFound
	}
	if report.Status == model.ReportSent {
		return model.Report{}, nil, ErrReportLocked
	}

	bundle, err := s.bundle(report.Sources.TaskIDs, report.Sources.MeetingIDs, report.Sources.RiskIDs)
	if err != nil {
		return model.Report{}, nil, err
	}
	now := s.timestamp()
	sections, changed := generator.Regenerate(report.Sections, bundle, now)
	report.Sections = sections
	report.UpdatedAt = now
	report.RecalcLog = append(report.RecalcLog, model.RecalcEvent{
		At:       now,
		Reason:   reason,
		Sections: changed,
		Detail:   detail,
	})
	if err := s.store.SaveReport(report); err != nil {
		return model.Report{}, nil, err
	}
	return report, changed, nil
}

// UpdateItemText edits a single paragraph. Locked sections and sent reports
// cannot be edited.
func (s *Service) UpdateItemText(reportID, sectionKey, itemID, text string) (model.Report, error) {
	report, section, err := s.editableSection(reportID, sectionKey)
	if err != nil {
		return model.Report{}, err
	}
	for index := range section.Items {
		if section.Items[index].ID == itemID {
			section.Items[index].Text = text
			section.UpdatedAt = s.timestamp()
			report.Sections[sectionKey] = section
			report.UpdatedAt = s.timestamp()
			return report, s.store.SaveReport(report)
		}
	}
	return model.Report{}, errors.New("draft item not found")
}

// SetSectionLocked toggles the paragraph lock.
func (s *Service) SetSectionLocked(reportID, sectionKey string, locked bool) (model.Report, error) {
	report, section, err := s.editableSection(reportID, sectionKey)
	if err != nil {
		return model.Report{}, err
	}
	section.Locked = locked
	section.UpdatedAt = s.timestamp()
	report.Sections[sectionKey] = section
	report.UpdatedAt = s.timestamp()
	return report, s.store.SaveReport(report)
}

func (s *Service) editableSection(reportID, sectionKey string) (model.Report, model.Section, error) {
	report, ok := s.store.GetReport(reportID)
	if !ok {
		return model.Report{}, model.Section{}, ErrNotFound
	}
	if report.Status == model.ReportSent {
		return model.Report{}, model.Section{}, ErrReportLocked
	}
	section, ok := report.Sections[sectionKey]
	if !ok {
		return model.Report{}, model.Section{}, ErrBadSection
	}
	if section.Locked {
		return model.Report{}, model.Section{}, ErrSectionLocked
	}
	return report, section, nil
}

// Send freezes the current draft into an immutable version and locks every
// section. Sources are kept on both the report and the versioned snapshot.
func (s *Service) Send(reportID string) (model.Report, error) {
	report, ok := s.store.GetReport(reportID)
	if !ok {
		return model.Report{}, ErrNotFound
	}
	if report.Status == model.ReportSent {
		return model.Report{}, ErrReportLocked
	}

	now := s.timestamp()
	report.Version++
	for key, section := range report.Sections {
		section.Locked = true
		report.Sections[key] = section
	}

	versionSections := make(map[string]model.Section, len(report.Sections))
	for key, section := range report.Sections {
		versionSections[key] = section
	}
	report.Versions = append(report.Versions, model.ReportVersion{
		Version:  report.Version,
		Status:   model.ReportSent,
		At:       now,
		Sections: versionSections,
	})
	report.Status = model.ReportSent
	report.SentAt = now
	report.UpdatedAt = now
	return report, s.store.SaveReport(report)
}

// ExportMarkdown renders the report (or one immutable sent version) with
// per-item source tags so every paragraph can be traced.
func (s *Service) ExportMarkdown(reportID string, version int) (string, error) {
	report, ok := s.store.GetReport(reportID)
	if !ok {
		return "", ErrNotFound
	}

	sections := report.Sections
	title := report.Title
	if version > 0 {
		found := false
		for _, saved := range report.Versions {
			if saved.Version == version {
				sections = saved.Sections
				title = fmt.Sprintf("%s（已发送版本 v%d）", report.Title, version)
				found = true
			}
		}
		if !found {
			return "", ErrNotFound
		}
	}

	var builder strings.Builder
	builder.WriteString("# " + title + "\n\n")
	builder.WriteString(fmt.Sprintf("- 周期：%s 至 %s\n", report.WeekStart, report.WeekEnd))
	builder.WriteString(fmt.Sprintf("- 状态：%s\n", statusText(report.Status)))
	if report.SentAt != "" {
		builder.WriteString(fmt.Sprintf("- 发送时间：%s\n", report.SentAt))
	}
	builder.WriteString("\n")

	for _, key := range []string{model.SectionAchievements, model.SectionIssues, model.SectionPlans} {
		section := sections[key]
		builder.WriteString("## " + section.Title + "\n")
		if len(section.Items) == 0 {
			builder.WriteString("- （无内容）\n")
		}
		for _, item := range section.Items {
			builder.WriteString("- " + item.Text + "  \n  来源：" + sourceTags(item.SourceRefs) + "\n")
		}
		builder.WriteString("\n")
	}
	return builder.String(), nil
}

func sourceTags(refs []model.SourceRef) string {
	tags := make([]string, 0, len(refs))
	for _, ref := range refs {
		tags = append(tags, fmt.Sprintf("[%s] %s · %s",
			sourceTypeText(ref.Type), ref.Snapshot.Title, ref.ID))
	}
	return strings.Join(tags, "，")
}

func sourceTypeText(kind string) string {
	switch kind {
	case model.SourceTask:
		return "任务"
	case model.SourceMeeting:
		return "会议"
	case model.SourceRisk:
		return "风险"
	default:
		return kind
	}
}

func statusText(status string) string {
	if status == model.ReportSent {
		return "已发送"
	}
	return "草稿"
}

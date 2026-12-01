// Package generator builds weekly report sections from source records.
//
// It is the locally provided mock model: deterministic, template based and
// free of any external service or network dependency.
package generator

import (
	"fmt"

	"weeklyreport/internal/model"
)

// Bundle holds the source records selected for a report.
type Bundle struct {
	Tasks    []model.Task
	Meetings []model.Meeting
	Risks    []model.Risk
}

// sectionMeta maps section keys to their Chinese titles.
var sectionMeta = map[string]string{
	model.SectionAchievements: "本周成果",
	model.SectionIssues:       "问题与风险",
	model.SectionPlans:        "下周计划",
}

// SectionTitle returns the display title of a section key.
func SectionTitle(key string) string {
	if title, ok := sectionMeta[key]; ok {
		return title
	}
	return key
}

func taskSnapshot(task model.Task) model.SourceSnapshot {
	return model.SourceSnapshot{Type: model.SourceTask, ID: task.ID, Title: task.Title, Status: task.Status}
}

func meetingSnapshot(meeting model.Meeting) model.SourceSnapshot {
	return model.SourceSnapshot{Type: model.SourceMeeting, ID: meeting.ID, Title: meeting.Title, Status: "held"}
}

func riskSnapshot(risk model.Risk) model.SourceSnapshot {
	return model.SourceSnapshot{Type: model.SourceRisk, ID: risk.ID, Title: risk.Title, Status: risk.Status}
}

func ref(snapshot model.SourceSnapshot) model.SourceRef {
	return model.SourceRef{Type: snapshot.Type, ID: snapshot.ID, Snapshot: snapshot}
}

// Build generates the three report sections. Existing sections are passed in
// so locked ones can be preserved by the caller; generation itself always
// produces a fresh, deterministic result for the supplied bundle.
func Build(bundle Bundle, now string) map[string]model.Section {
	itemsByKey := map[string][]model.DraftItem{
		model.SectionAchievements: buildAchievements(bundle),
		model.SectionIssues:       buildIssues(bundle),
		model.SectionPlans:        buildPlans(bundle),
	}

	sections := make(map[string]model.Section, 3)
	for _, key := range []string{model.SectionAchievements, model.SectionIssues, model.SectionPlans} {
		sections[key] = model.Section{
			Key:       key,
			Title:     SectionTitle(key),
			Locked:    false,
			Items:     itemsByKey[key],
			UpdatedAt: now,
		}
	}
	return sections
}

// buildAchievements: completed tasks plus decisions taken in meetings.
func buildAchievements(bundle Bundle) []model.DraftItem {
	items := make([]model.DraftItem, 0)
	seq := 0

	for _, task := range bundle.Tasks {
		if task.Status != model.StatusDone {
			continue
		}
		seq++
		text := fmt.Sprintf("完成任务「%s」（负责人：%s），按期交付。", task.Title, ownerName(task.Owner))
		items = append(items, model.DraftItem{
			ID:         itemID(model.SectionAchievements, seq),
			Text:       text,
			SourceRefs: []model.SourceRef{ref(taskSnapshot(task))},
		})
	}

	for _, meeting := range bundle.Meetings {
		for _, decision := range meeting.Decisions {
			seq++
			text := fmt.Sprintf("会议「%s」形成决议：%s", meeting.Title, decision)
			items = append(items, model.DraftItem{
				ID:         itemID(model.SectionAchievements, seq),
				Text:       text,
				SourceRefs: []model.SourceRef{ref(meetingSnapshot(meeting))},
			})
		}
	}
	return items
}

// buildIssues: every still-open risk becomes an issue paragraph.
func buildIssues(bundle Bundle) []model.DraftItem {
	items := make([]model.DraftItem, 0)
	seq := 0
	for _, risk := range bundle.Risks {
		if risk.Status != model.RiskOpen {
			continue
		}
		seq++
		text := fmt.Sprintf("风险「%s」（等级：%s）仍未关闭：%s", risk.Title, risk.Level, risk.Description)
		items = append(items, model.DraftItem{
			ID:         itemID(model.SectionIssues, seq),
			Text:       text,
			SourceRefs: []model.SourceRef{ref(riskSnapshot(risk))},
		})
	}
	return items
}

// buildPlans: unfinished tasks move forward, open risks keep their mitigation.
func buildPlans(bundle Bundle) []model.DraftItem {
	items := make([]model.DraftItem, 0)
	seq := 0

	for _, task := range bundle.Tasks {
		if task.Status == model.StatusDone {
			continue
		}
		seq++
		text := fmt.Sprintf("推进任务「%s」，当前状态「%s」，计划下周取得进展。", task.Title, model.StatusLabel(task.Status))
		items = append(items, model.DraftItem{
			ID:         itemID(model.SectionPlans, seq),
			Text:       text,
			SourceRefs: []model.SourceRef{ref(taskSnapshot(task))},
		})
	}

	for _, risk := range bundle.Risks {
		if risk.Status != model.RiskOpen {
			continue
		}
		seq++
		text := fmt.Sprintf("落实风险「%s」的缓解措施：%s", risk.Title, risk.Mitigation)
		items = append(items, model.DraftItem{
			ID:         itemID(model.SectionPlans, seq),
			Text:       text,
			SourceRefs: []model.SourceRef{ref(riskSnapshot(risk))},
		})
	}
	return items
}

func ownerName(owner string) string {
	if owner == "" {
		return "未分配"
	}
	return owner
}

func itemID(sectionKey string, seq int) string {
	return fmt.Sprintf("%s-%d", sectionKey, seq)
}

// Regenerate rebuilds only the unlocked sections of an existing report while
// preserving locked sections byte for byte. It returns the list of section
// keys that were actually replaced.
func Regenerate(current map[string]model.Section, bundle Bundle, now string) (map[string]model.Section, []string) {
	fresh := Build(bundle, now)
	rebuilt := make(map[string]model.Section, len(current))
	changed := make([]string, 0)

	for key, existing := range current {
		if existing.Locked {
			rebuilt[key] = existing
			continue
		}
		if generated, ok := fresh[key]; ok {
			rebuilt[key] = generated
			changed = append(changed, key)
			continue
		}
		rebuilt[key] = existing
	}
	return rebuilt, changed
}

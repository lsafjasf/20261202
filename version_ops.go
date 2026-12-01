package main

import (
	"fmt"
	"strings"
)

func applySubmitted(current *Version, submitted []*Section, name string) *Version {
	next := cloneVersion(current)
	if trimSpace(name) != "" {
		next.Name = trimSpace(name)
	}
	byID := make(map[string]*Section, len(submitted))
	for _, incoming := range submitted {
		if incoming == nil {
			continue
		}
		if strings.TrimSpace(incoming.ID) == "" {
			incoming.ID = newID("clause")
		}
		byID[incoming.ID] = incoming
	}
	result := make([]*Section, 0, len(next.Sections)+len(submitted))
	timestamp := now()
	for _, existing := range next.Sections {
		incoming, ok := byID[existing.ID]
		if !ok {
			result = append(result, existing)
			continue
		}
		delete(byID, existing.ID)
		section := cloneSection(existing)
		section.Locked = incoming.Locked
		if trimSpace(incoming.Heading) != "" {
			section.Heading = trimSpace(incoming.Heading)
		}
		text := strings.TrimSpace(incoming.Text)
		if text != existing.Text || section.Heading != existing.Heading {
			section.Text = text
			section.Source = Source{Kind: kindManual, Ref: existing.ID, Label: "人工修改"}
			section.Provenance = append(section.Provenance, Provenance{
				VersionID:   next.ID,
				VersionName: next.Name,
				ClauseID:    section.ID,
				Kind:        kindManual,
				Label:       "人工修改措辞",
				At:          timestamp,
			})
		}
		result = append(result, section)
	}
	for _, incoming := range submitted {
		if incoming == nil {
			continue
		}
		remaining, ok := byID[incoming.ID]
		if !ok {
			continue
		}
		section := &Section{
			ID:      remaining.ID,
			Type:    defaultString(remaining.Type, "custom"),
			Heading: defaultString(strings.TrimSpace(remaining.Heading), "补充说明"),
			Text:    strings.TrimSpace(remaining.Text),
			Locked:  remaining.Locked,
			Source:  Source{Kind: kindManual, Ref: remaining.ID, Label: "人工新增"},
			Provenance: []Provenance{{
				VersionID:   next.ID,
				VersionName: next.Name,
				ClauseID:    remaining.ID,
				Kind:        kindManual,
				Label:       "人工新增条款",
				At:          timestamp,
			}},
		}
		result = append(result, section)
		delete(byID, remaining.ID)
	}
	next.Sections = result
	next.Revision++
	next.UpdatedAt = timestamp
	next.Quality = analyzeQuality(next.Sections)
	return next
}

func createConflictDraft(current *Version, submitted []*Section, requestedName string) *Version {
	name := trimSpace(requestedName)
	if name == "" {
		name = current.Name
	}
	draft := &Version{
		ID:       newID("ver"),
		Name:     "冲突草稿 · " + name,
		Locale:   current.Locale,
		Origin:   kindConflict,
		Revision: 1,
		BasedOn:  current.ID,
	}
	timestamp := now()
	for _, incoming := range submitted {
		if incoming == nil {
			continue
		}
		section := cloneSection(incoming)
		if section.ID == "" {
			section.ID = newID("clause")
		}
		if section.Source.Kind == "" {
			section.Source = Source{Kind: kindManual, Ref: section.ID, Label: "冲突提交"}
		}
		section.Provenance = append(section.Provenance, Provenance{
			VersionID:   draft.ID,
			VersionName: draft.Name,
			ClauseID:    section.ID,
			Kind:        kindConflict,
			Label:       "并发保存时保留的提交草稿",
			At:          timestamp,
		})
		draft.Sections = append(draft.Sections, section)
	}
	draft.Quality = analyzeQuality(draft.Sections)
	prepareVersion(draft)
	return draft
}

func alignVersion(current *Version, input JobInput, name string) *Version {
	input.Locale = current.Locale
	if name == "" {
		name = "需求对齐 · " + current.Name
	}
	aligned := &Version{
		ID:       newID("ver"),
		Name:     name,
		Locale:   current.Locale,
		Origin:   "aligned",
		Revision: 1,
		BasedOn:  current.ID,
	}
	generated := (mockModel{}).Generate(input, aligned.ID, aligned.Name)
	timestamp := now()
	handled := map[string]bool{}
	for _, candidate := range generated {
		handled[candidate.ID] = true
		old := findSection(current, candidate.ID)
		if old == nil {
			candidate.Source = Source{Kind: kindAlign, Ref: candidate.Source.Ref, Label: "按最新需求新增"}
			candidate.Provenance = []Provenance{{
				VersionID:   aligned.ID,
				VersionName: aligned.Name,
				ClauseID:    candidate.ID,
				Kind:        kindAlign,
				Label:       "最新职责或技能输入",
				At:          timestamp,
			}}
			aligned.Sections = append(aligned.Sections, candidate)
			continue
		}
		if old.Locked || old.Source.Kind == kindManual {
			preserved := cloneSection(old)
			preserved.Provenance = append(preserved.Provenance, Provenance{
				VersionID:   aligned.ID,
				VersionName: aligned.Name,
				ClauseID:    preserved.ID,
				Kind:        kindAlign,
				Label:       "需求更新；人工/锁定措辞保持不变",
				At:          timestamp,
			})
			if preserved.Text != candidate.Text {
				kind := conflictManual
				message := "需求已更新，但该条款来自人工撰写，未被自动覆盖。"
				if preserved.Locked {
					kind = conflictLocked
					message = "需求已更新，但该条款已锁定，系统只提示差异，不覆盖人工措辞。"
				}
				aligned.Conflicts = append(aligned.Conflicts, ConflictRecord{
					ID:             newID("align"),
					Kind:           kind,
					SectionID:      preserved.ID,
					Message:        message,
					ResolutionHint: "保留现有措辞；如需采用新建议，请先解锁并手动合并。",
					Left:           sideFromSection(current, preserved),
					Right: ConflictSide{
						VersionID:   aligned.ID,
						VersionName: aligned.Name,
						SectionID:   candidate.ID,
						Heading:     candidate.Heading,
						Text:        candidate.Text,
						SourceKind:  kindAlign,
					},
				})
			}
			aligned.Sections = append(aligned.Sections, preserved)
			continue
		}
		updated := cloneSection(old)
		updated.Heading = candidate.Heading
		updated.Text = candidate.Text
		updated.Source = Source{Kind: kindAlign, Ref: old.Source.Ref, Label: "按最新需求对齐"}
		updated.Provenance = append(updated.Provenance, Provenance{
			VersionID:   aligned.ID,
			VersionName: aligned.Name,
			ClauseID:    updated.ID,
			Kind:        kindAlign,
			Label:       "按最新职责或技能输入更新",
			At:          timestamp,
		})
		aligned.Sections = append(aligned.Sections, updated)
	}
	for _, old := range current.Sections {
		if handled[old.ID] {
			continue
		}
		if old.Locked || old.Source.Kind == kindManual {
			preserved := cloneSection(old)
			preserved.Provenance = append(preserved.Provenance, Provenance{
				VersionID:   aligned.ID,
				VersionName: aligned.Name,
				ClauseID:    preserved.ID,
				Kind:        kindAlign,
				Label:       "输入已移除，但保留人工/锁定条款",
				At:          timestamp,
			})
			aligned.Sections = append(aligned.Sections, preserved)
		}
	}
	prepareVersion(aligned)
	aligned.Quality = analyzeQuality(aligned.Sections)
	return aligned
}

func cloneVersion(version *Version) *Version {
	if version == nil {
		return &Version{Sections: []*Section{}}
	}
	result := *version
	result.Sections = make([]*Section, 0, len(version.Sections))
	for _, section := range version.Sections {
		result.Sections = append(result.Sections, cloneSection(section))
	}
	result.Quality = append([]QualityFlag{}, version.Quality...)
	result.Conflicts = append([]ConflictRecord{}, version.Conflicts...)
	return &result
}

func cloneSection(section *Section) *Section {
	if section == nil {
		return nil
	}
	result := *section
	result.Provenance = append([]Provenance{}, section.Provenance...)
	return &result
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func conflictMessage(count int, locked bool) string {
	if count == 0 {
		return "没有检测到冲突。"
	}
	if locked {
		return fmt.Sprintf("合并保留 %d 个锁定或人工条款，差异已记录。", count)
	}
	return fmt.Sprintf("合并发现 %d 处差异，请检查来源与保留策略。", count)
}

func mergeVersions(base, incoming *Version, choices map[string]string, name string) *Version {
	if name == "" {
		name = "合并版本 · " + base.Name + " + " + incoming.Name
	}
	merged := &Version{
		ID:       newID("ver"),
		Name:     name,
		Locale:   base.Locale,
		Origin:   "merged",
		Revision: 1,
		BasedOn:  base.ID,
	}
	timestamp := now()
	seen := map[string]bool{}
	for _, left := range base.Sections {
		seen[left.ID] = true
		right := findSection(incoming, left.ID)
		if right == nil {
			section := cloneSection(left)
			section.Provenance = appendMergeNote(section, merged, timestamp, "合并保留基础版本条款")
			merged.Sections = append(merged.Sections, section)
			continue
		}
		if left.Text == right.Text {
			section := cloneSection(left)
			section.Provenance = mergeProvenance(section, right)
			section.Provenance = appendMergeNote(section, merged, timestamp, "两个版本内容一致，保留共同来源")
			merged.Sections = append(merged.Sections, section)
			continue
		}
		choice := strings.ToLower(strings.TrimSpace(choices[left.ID]))
		if choice != "base" && choice != "incoming" {
			switch {
			case left.Locked:
				choice = "base"
			case right.Locked:
				choice = "incoming"
			case left.Source.Kind == kindManual:
				choice = "base"
			case right.Source.Kind == kindManual:
				choice = "incoming"
			default:
				choice = "base"
			}
		}
		blocked := false
		blockedReason := ""
		if choice == "incoming" && left.Locked {
			blocked = true
			blockedReason = "基础版本中的锁定条款不能被覆盖。"
		}
		if choice == "base" && right.Locked {
			blocked = true
			blockedReason = "传入版本中的锁定条款不能被丢弃。"
		}
		if blocked {
			choice = "base"
		}
		chosen := left
		if choice == "incoming" {
			chosen = right
		}
		section := cloneSection(chosen)
		section.Provenance = mergeProvenance(section, otherSection(chosen, left, right))
		label := "合并保留基础版本措辞"
		if choice == "incoming" {
			label = "合并采用传入版本措辞"
		}
		if chosen.Source.Kind == kindManual {
			section.Source = Source{Kind: kindManual, Ref: chosen.ID, Label: "合并保留的人工措辞"}
			label += "（人工措辞未改写）"
		} else {
			section.Source = Source{Kind: kindMerge, Ref: base.ID + ";" + incoming.ID, Label: "多版本合并"}
		}
		section.Provenance = appendMergeNote(section, merged, timestamp, label)
		merged.Sections = append(merged.Sections, section)
		record := ConflictRecord{
			ID:             newID("merge"),
			Kind:           conflictMerge,
			SectionID:      left.ID,
			Message:        fmt.Sprintf("“%s”存在版本差异，已保留%s。", left.Heading, chosenSideName(choice)),
			ResolutionHint: "来源已写入条款历史；锁定条款不会被覆盖。",
			Left:           sideFromSection(base, left),
			Right:          sideFromSection(incoming, right),
		}
		if blocked {
			record.Kind = conflictLocked
			record.Message = blockedReason + "差异已记录，当前保留基础版本。"
		} else if chosen.Source.Kind == kindManual {
			record.Kind = conflictManual
			record.Message += "人工措辞保持不变。"
		}
		merged.Conflicts = append(merged.Conflicts, record)
	}
	for _, right := range incoming.Sections {
		if seen[right.ID] {
			continue
		}
		section := cloneSection(right)
		section.Provenance = appendMergeNote(section, merged, timestamp, "合并引入传入版本条款")
		if section.Source.Kind != kindManual {
			section.Source = Source{Kind: kindMerge, Ref: incoming.ID, Label: "合并引入"}
		}
		merged.Sections = append(merged.Sections, section)
	}
	prepareVersion(merged)
	merged.Quality = analyzeQuality(merged.Sections)
	return merged
}

func appendMergeNote(section *Section, version *Version, timestamp, label string) []Provenance {
	section.Provenance = append(section.Provenance, Provenance{
		VersionID:   version.ID,
		VersionName: version.Name,
		ClauseID:    section.ID,
		Kind:        kindMerge,
		Label:       label,
		At:          timestamp,
	})
	return section.Provenance
}

func mergeProvenance(section, other *Section) []Provenance {
	result := append([]Provenance{}, section.Provenance...)
	if other == nil {
		return result
	}
	seen := map[string]bool{}
	for _, entry := range result {
		seen[provenanceKey(entry)] = true
	}
	for _, entry := range other.Provenance {
		if !seen[provenanceKey(entry)] {
			result = append(result, entry)
			seen[provenanceKey(entry)] = true
		}
	}
	return result
}

func provenanceKey(entry Provenance) string {
	return entry.VersionID + "|" + entry.ClauseID + "|" + entry.Kind + "|" + entry.Label
}

func otherSection(chosen, left, right *Section) *Section {
	if chosen == left {
		return right
	}
	return left
}

func chosenSideName(choice string) string {
	if choice == "incoming" {
		return "传入版本"
	}
	return "基础版本"
}

func localizeVersion(current *Version, locale, name string) *Version {
	if locale == "" {
		locale = "en-US"
	}
	if name == "" {
		name = "本地化 · " + current.Name + " · " + locale
	}
	localized := &Version{
		ID:       newID("ver"),
		Name:     name,
		Locale:   locale,
		Origin:   "localized",
		Revision: 1,
		BasedOn:  current.ID,
	}
	timestamp := now()
	for _, old := range current.Sections {
		section := cloneSection(old)
		nextHeading := localizeText(old.Heading)
		nextText := localizeText(old.Text)
		if section.Locked {
			section.Provenance = append(section.Provenance, Provenance{
				VersionID:   localized.ID,
				VersionName: localized.Name,
				ClauseID:    section.ID,
				Kind:        kindLocalize,
				Label:       "本地化尝试未覆盖锁定条款",
				At:          timestamp,
			})
			if nextText != old.Text || nextHeading != old.Heading {
				localized.Conflicts = append(localized.Conflicts, ConflictRecord{
					ID:             newID("loc"),
					Kind:           conflictLocked,
					SectionID:      section.ID,
					Message:        fmt.Sprintf("“%s”已锁定，本地化只提示差异，没有覆盖人工措辞。", old.Heading),
					ResolutionHint: "保留锁定措辞；如需采用本地化建议，请先解锁后手动修改。",
					Suggestion:     nextText,
					Left:           sideFromSection(current, old),
					Right: ConflictSide{
						VersionID:   localized.ID,
						VersionName: localized.Name,
						SectionID:   section.ID,
						Heading:     nextHeading,
						Text:        nextText,
						SourceKind:  kindLocalize,
					},
				})
			}
			localized.Sections = append(localized.Sections, section)
			continue
		}
		section.Heading = nextHeading
		section.Text = nextText
		section.Source = Source{Kind: kindLocalize, Ref: current.ID, Label: "本地化到 " + locale}
		section.Provenance = append(section.Provenance, Provenance{
			VersionID:   localized.ID,
			VersionName: localized.Name,
			ClauseID:    section.ID,
			Kind:        kindLocalize,
			Label:       "条款保留并本地化到 " + locale,
			At:          timestamp,
		})
		localized.Sections = append(localized.Sections, section)
	}
	prepareVersion(localized)
	localized.Quality = analyzeQuality(localized.Sections)
	return localized
}

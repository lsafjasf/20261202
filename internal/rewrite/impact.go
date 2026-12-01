package rewrite

import (
	"fmt"
	"strings"

	"feedbackrewrite/internal/domain"
)

// Annotate 基于“当前事实 + 分支当前称谓”与各版本/提案固化的快照比对，
// 在返回的反馈副本上标记所有受影响句子，并派生分支状态与影响清单。
// 该函数不修改存储内容，标记结果只用于展示与接口返回。
func Annotate(fb *domain.Feedback) {
	facts := make(map[string]domain.Fact, len(fb.Facts))
	for _, fact := range fb.Facts {
		facts[fact.ID] = fact
	}

	for i := range fb.Branches {
		branch := &fb.Branches[i]
		var versionMarks []domain.SentenceMark
		var pendingMarks []domain.SentenceMark

		if branch.CurrentVersion > 0 {
			if version := FindVersion(branch, branch.CurrentVersion); version != nil {
				for j := range version.Sentences {
					sentence := &version.Sentences[j]
					reasons := SentenceReasons(branch, *sentence, version.Salutation,
						version.FactSnapshots, facts)
					if len(reasons) == 0 {
						continue
					}
					sentence.Affected = true
					sentence.AffectedReasons = reasons
					versionMarks = append(versionMarks, domain.SentenceMark{
						VersionNumber: version.Number,
						SentenceID:    sentence.ID,
						SentenceIndex: sentence.Index,
						Text:          sentence.Text,
						Reasons:       append([]string(nil), reasons...),
					})
				}
			}
		}

		if branch.Pending != nil {
			for j := range branch.Pending.Sentences {
				sentence := &branch.Pending.Sentences[j]
				reasons := SentenceReasons(branch, *sentence, branch.Pending.Salutation,
					branch.Pending.FactSnapshots, facts)
				if len(reasons) == 0 {
					continue
				}
				sentence.Affected = true
				sentence.AffectedReasons = reasons
				pendingMarks = append(pendingMarks, domain.SentenceMark{
					VersionNumber: 0,
					SentenceID:    sentence.ID,
					SentenceIndex: sentence.Index,
					Text:          sentence.Text,
					Reasons:       append([]string(nil), reasons...),
				})
			}
		}

		branch.AffectedSentenceIDs = make([]string, 0, len(versionMarks))
		reasonSet := make(map[string]bool)
		branch.StaleReasons = []string{}
		for _, mark := range versionMarks {
			branch.AffectedSentenceIDs = append(branch.AffectedSentenceIDs, mark.SentenceID)
			for _, reason := range mark.Reasons {
				if !reasonSet[reason] {
					reasonSet[reason] = true
					branch.StaleReasons = append(branch.StaleReasons, reason)
				}
			}
		}

		switch {
		case len(versionMarks) > 0:
			branch.Status = domain.BranchStale
		case branch.Pending != nil:
			branch.Status = domain.BranchPending
		case branch.CurrentVersion > 0:
			branch.Status = domain.BranchCurrent
		default:
			branch.Status = domain.BranchDraft
		}
	}
}

// SentenceReasons 计算一个句子相对于当前事实/称谓的受影响原因。
// 只检查句子实际关联的事实（FactIDs）与句子自身的称谓使用。
func SentenceReasons(branch *domain.Branch, sentence domain.Sentence, refSalutation string,
	snapshots []domain.FactSnapshot, currentFacts map[string]domain.Fact) []string {
	var reasons []string
	snapshotsByFact := make(map[string]domain.FactSnapshot, len(snapshots))
	for _, snapshot := range snapshots {
		snapshotsByFact[snapshot.FactID] = snapshot
	}

	for _, factID := range sentence.FactIDs {
		snapshot, hasSnapshot := snapshotsByFact[factID]
		current, exists := currentFacts[factID]
		if !exists {
			if hasSnapshot {
				reasons = append(reasons, fmt.Sprintf("事实点「%s」已被删除，引用该事实的句子需要复核",
					truncateRunes(snapshot.Content, 18)))
			} else {
				reasons = append(reasons, fmt.Sprintf("关联事实 %s 已不存在", factID))
			}
			continue
		}
		if !hasSnapshot {
			continue
		}
		if FactSnapshotChanged(snapshot, current) {
			reasons = append(reasons, fmt.Sprintf("事实点「%s」已变更为「%s」，该句引用内容受影响",
				truncateRunes(snapshot.Content, 16), truncateRunes(current.Content, 16)))
			continue
		}
		for _, oldAnchor := range snapshot.Anchors {
			if AnchorPresentIn(oldAnchor, current.Anchors) {
				continue
			}
			if containsAnchor(sentence.Text, oldAnchor) {
				reasons = append(reasons, fmt.Sprintf("句中仍使用变更前表述「%s」，与最新事实锚点不一致", oldAnchor))
				break
			}
		}
	}

	if branch.Salutation != "" && refSalutation != "" && branch.Salutation != refSalutation {
		if sentence.AddressUsed || containsAnchor(sentence.Text, refSalutation) {
			reasons = append(reasons, fmt.Sprintf("称谓已由「%s」改为「%s」，含旧称谓的句子已标记",
				refSalutation, branch.Salutation))
		}
	}

	return UniqueReasons(reasons)
}

// FactSnapshotChanged 判断事实快照与当前事实是否在内容或锚点上发生变化。
func FactSnapshotChanged(snapshot domain.FactSnapshot, current domain.Fact) bool {
	if normalize(snapshot.Content) != normalize(current.Content) {
		return true
	}
	return !SameAnchorSet(snapshot.Anchors, current.Anchors)
}

// SameAnchorSet 按归一化后的锚点集合比较。
func SameAnchorSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(b))
	for _, anchor := range b {
		seen[normalize(anchor)]++
	}
	for _, anchor := range a {
		key := normalize(anchor)
		if seen[key] == 0 {
			return false
		}
		seen[key]--
	}
	return true
}

// AnchorPresentIn 判断锚点是否仍存在于当前锚点列表。
func AnchorPresentIn(anchor string, anchors []string) bool {
	key := normalize(anchor)
	for _, candidate := range anchors {
		if normalize(candidate) == key {
			return true
		}
	}
	return false
}

// UniqueReasons 去重并保序。
func UniqueReasons(reasons []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		reason = strings.TrimSpace(reason)
		if reason == "" || seen[reason] {
			continue
		}
		seen[reason] = true
		out = append(out, reason)
	}
	return out
}

// FindVersion 按版本号查找分支的已确认版本。
func FindVersion(branch *domain.Branch, number int) *domain.Version {
	for i := range branch.Versions {
		if branch.Versions[i].Number == number {
			return &branch.Versions[i]
		}
	}
	return nil
}

// BuildImpactReport 基于已标注的反馈生成分支级影响报告。
func BuildImpactReport(fb *domain.Feedback) domain.ImpactReport {
	report := domain.ImpactReport{
		FeedbackID:          fb.ID,
		Branches:            make([]domain.ImpactBranch, 0, len(fb.Branches)),
		StaleBranchIDs:      []string{},
		UnaffectedBranchIDs: []string{},
	}
	for i := range fb.Branches {
		branch := &fb.Branches[i]
		item := domain.ImpactBranch{
			BranchID:        branch.ID,
			BranchLabel:     branch.BranchLabel(),
			Status:          branch.Status,
			CurrentVersion:  branch.CurrentVersion,
			VersionAffected: MarksForVersion(branch),
			PendingAffected: MarksForPending(branch),
		}
		item.Affected = len(item.VersionAffected) > 0 || len(item.PendingAffected) > 0
		report.Branches = append(report.Branches, item)
		if item.Affected {
			report.StaleBranchIDs = append(report.StaleBranchIDs, branch.ID)
		} else {
			report.UnaffectedBranchIDs = append(report.UnaffectedBranchIDs, branch.ID)
		}
	}
	return report
}

// MarksForVersion 收集当前已确认版本中被标记的句子。
func MarksForVersion(branch *domain.Branch) []domain.SentenceMark {
	marks := []domain.SentenceMark{}
	if branch.CurrentVersion == 0 {
		return marks
	}
	version := FindVersion(branch, branch.CurrentVersion)
	if version == nil {
		return marks
	}
	for _, sentence := range version.Sentences {
		if sentence.Affected {
			marks = append(marks, domain.SentenceMark{
				VersionNumber: version.Number,
				SentenceID:    sentence.ID,
				SentenceIndex: sentence.Index,
				Text:          sentence.Text,
				Reasons:       append([]string(nil), sentence.AffectedReasons...),
			})
		}
	}
	return marks
}

// MarksForPending 收集待确认提案中被标记的句子。
func MarksForPending(branch *domain.Branch) []domain.SentenceMark {
	marks := []domain.SentenceMark{}
	if branch.Pending == nil {
		return marks
	}
	for _, sentence := range branch.Pending.Sentences {
		if sentence.Affected {
			marks = append(marks, domain.SentenceMark{
				VersionNumber: 0,
				SentenceID:    sentence.ID,
				SentenceIndex: sentence.Index,
				Text:          sentence.Text,
				Reasons:       append([]string(nil), sentence.AffectedReasons...),
			})
		}
	}
	return marks
}

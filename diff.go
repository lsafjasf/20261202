package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func buildComparison(store Store, course Course, from, to Version, review Review) Comparison {
	oldByKey := chapterMap(from.Chapters)
	newByKey := chapterMap(to.Chapters)
	excluded := exclusionMap(review)
	direct := map[string]string{}
	orders := map[string]int{}
	order := 0
	for _, chapter := range to.Chapters {
		orders[chapter.Key] = order
		order++
		if old, ok := oldByKey[chapter.Key]; ok {
			if changedFields(old, chapter) != nil {
				direct[chapter.Key] = "rewritten"
			}
		} else {
			direct[chapter.Key] = "added"
		}
	}
	for _, chapter := range from.Chapters {
		if _, exists := orders[chapter.Key]; !exists {
			orders[chapter.Key] = order
			order++
		}
		if _, exists := newByKey[chapter.Key]; !exists {
			direct[chapter.Key] = "deleted"
		}
	}

	paths := propagatePrerequisites(from, to, direct, oldByKey, newByKey)
	changes := make([]ChapterChange, 0, len(direct)+len(paths))
	for key, kind := range direct {
		oldPtr, newPtr := chapterPointers(oldByKey, newByKey, key)
		changes = append(changes, makeChange(store, key, kind, from, to, review, excluded,
			oldPtr, newPtr, nil))
	}
	for key, path := range paths {
		if _, isDirect := direct[key]; isDirect {
			continue
		}
		oldPtr, newPtr := chapterPointers(oldByKey, newByKey, key)
		changes = append(changes, makeChange(store, key, "propagated", from, to, review, excluded,
			oldPtr, newPtr, path))
	}
	sort.SliceStable(changes, func(i, j int) bool {
		rank := func(kind string) int {
			switch kind {
			case "rewritten":
				return 0
			case "added":
				return 1
			case "deleted":
				return 2
			default:
				return 3
			}
		}
		if rank(changes[i].Kind) != rank(changes[j].Kind) {
			return rank(changes[i].Kind) < rank(changes[j].Kind)
		}
		return orders[changes[i].Key] < orders[changes[j].Key]
	})

	counts := DirectCounts{}
	for _, chapter := range to.Chapters {
		if old, ok := oldByKey[chapter.Key]; ok && changedFields(old, chapter) == nil {
			counts.Unchanged++
		}
	}
	for _, change := range changes {
		switch change.Kind {
		case "added":
			counts.Added++
		case "deleted":
			counts.Deleted++
		case "rewritten":
			counts.Rewritten++
		}
	}

	return Comparison{
		CourseID:      course.ID,
		CourseTitle:   course.Title,
		CourseCode:    course.Code,
		From:          versionMeta(from),
		To:            versionMeta(to),
		Review:        review,
		Chapters:      changes,
		DirectCounts:  counts,
		ImpactSummary: summarizeImpact(changes),
		Model:         localModelInfo(),
		Tasks:         tasksForReview(store.Tasks, review.ID),
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
	}
}

func tasksForReview(tasks []Task, reviewID string) []Task {
	result := make([]Task, 0)
	for _, task := range tasks {
		if task.ReviewID == reviewID {
			result = append(result, task)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Status != result[j].Status {
			return taskStatusRank(result[i].Status) < taskStatusRank(result[j].Status)
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result
}

func taskStatusRank(status string) int {
	switch status {
	case "doing":
		return 0
	case "todo":
		return 1
	case "done":
		return 2
	default:
		return 3
	}
}

func chapterMap(chapters []Chapter) map[string]Chapter {
	result := make(map[string]Chapter, len(chapters))
	for _, chapter := range chapters {
		result[chapter.Key] = chapter
	}
	return result
}

func chapterPointers(oldByKey, newByKey map[string]Chapter, key string) (*Chapter, *Chapter) {
	var oldPtr, newPtr *Chapter
	if chapter, ok := oldByKey[key]; ok {
		oldCopy := chapter
		oldPtr = &oldCopy
	}
	if chapter, ok := newByKey[key]; ok {
		newCopy := chapter
		newPtr = &newCopy
	}
	return oldPtr, newPtr
}

func exclusionMap(review Review) map[string]Exclusion {
	result := make(map[string]Exclusion, len(review.Exclusions))
	for _, exclusion := range review.Exclusions {
		result[exclusion.ChapterKey] = exclusion
	}
	return result
}

func versionMeta(version Version) VersionMeta {
	return VersionMeta{
		ID: version.ID, Label: version.Label, Note: version.Note,
		ReleasedAt: version.ReleasedAt, Status: version.Status,
	}
}

func changedFields(old, next Chapter) []string {
	var fields []string
	if old.Title != next.Title {
		fields = append(fields, "章节标题")
	}
	if old.Summary != next.Summary {
		fields = append(fields, "章节摘要")
	}
	if strings.Join(old.Objectives, "\n") != strings.Join(next.Objectives, "\n") {
		fields = append(fields, "学习目标")
	}
	if old.ContentHash != next.ContentHash {
		fields = append(fields, "正文内容")
	}
	if old.OwnerID != next.OwnerID {
		fields = append(fields, "章节负责人")
	}
	if old.Duration != next.Duration {
		fields = append(fields, "课时长度")
	}
	if strings.Join(old.Prerequisites, "\n") != strings.Join(next.Prerequisites, "\n") {
		fields = append(fields, "先修关系")
	}
	oldMaterials := materialSignature(old.Materials)
	newMaterials := materialSignature(next.Materials)
	if oldMaterials != newMaterials {
		fields = append(fields, "资料清单")
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

func materialSignature(materials []Material) string {
	parts := make([]string, 0, len(materials))
	for _, item := range materials {
		parts = append(parts, strings.Join([]string{item.ID, item.Title, item.Type, item.Status}, "|"))
	}
	return strings.Join(parts, "\n")
}

func propagatePrerequisites(from, to Version, direct map[string]string,
	oldByKey, newByKey map[string]Chapter) map[string][]string {
	dependents := map[string][]string{}
	for _, chapter := range from.Chapters {
		for _, prerequisite := range chapter.Prerequisites {
			dependents[prerequisite] = append(dependents[prerequisite], chapter.Key)
		}
	}
	for _, chapter := range to.Chapters {
		for _, prerequisite := range chapter.Prerequisites {
			dependents[prerequisite] = append(dependents[prerequisite], chapter.Key)
		}
	}

	paths := map[string][]string{}
	visited := map[string]bool{}
	queue := make([]string, 0, len(direct))
	for key := range direct {
		visited[key] = true
		queue = append(queue, key)
	}
	sort.Strings(queue)
	for len(queue) > 0 {
		source := queue[0]
		queue = queue[1:]
		basePath := paths[source]
		if len(basePath) == 0 {
			basePath = []string{chapterTitle(source, oldByKey, newByKey)}
		}
		downstream := dedupeStrings(dependents[source])
		sort.Strings(downstream)
		for _, dependent := range downstream {
			if visited[dependent] {
				continue
			}
			visited[dependent] = true
			nextPath := append(append([]string{}, basePath...), chapterTitle(dependent, oldByKey, newByKey))
			paths[dependent] = nextPath
			queue = append(queue, dependent)
		}
	}
	return paths
}

func chapterTitle(key string, oldByKey, newByKey map[string]Chapter) string {
	if chapter, ok := newByKey[key]; ok {
		return chapter.Title
	}
	if chapter, ok := oldByKey[key]; ok {
		return chapter.Title
	}
	return key
}

func dedupeStrings(items []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}

func makeChange(store Store, key, kind string, from, to Version, review Review,
	excluded map[string]Exclusion, oldChapter *Chapter, newChapter *Chapter,
	path []string) ChapterChange {
	title := key
	if newChapter != nil {
		title = newChapter.Title
	} else if oldChapter != nil {
		title = oldChapter.Title
	}
	change := ChapterChange{
		ID:              "chg-" + key,
		Key:             key,
		Kind:            kind,
		Title:           title,
		PropagationPath: path,
	}
	if oldChapter == nil {
		change.NewTitle = title
		change.Reason = "新版新增章节，需要补齐课时、练习与学员安排。"
	} else if newChapter == nil {
		change.OldTitle = title
		change.Reason = "新版已移除该章节，旧版已完成学习记录继续保留。"
	} else {
		change.OldTitle = oldChapter.Title
		change.NewTitle = newChapter.Title
		change.ChangedFields = changedFields(*oldChapter, *newChapter)
		if kind == "rewritten" {
			change.Reason = "章节内容已改写：" + strings.Join(change.ChangedFields, "、")
		} else {
			change.Reason = "先修章节变更向下游传播：" + strings.Join(path, " → ")
		}
	}
	if kind == "added" || kind == "rewritten" {
		oldCopy := oldChapter
		newCopy := *newChapter
		change.Old = oldCopy
		change.New = &newCopy
	} else if kind == "deleted" {
		oldCopy := *oldChapter
		change.Old = &oldCopy
	} else {
		oldCopy := *oldChapter
		newCopy := *newChapter
		change.Old = &oldCopy
		change.New = &newCopy
	}
	if exclusion, ok := excluded[key]; ok {
		change.Excluded = true
		change.ExclusionReason = exclusion.Reason
	}
	change.Impact = collectImpact(store, key, oldChapter, newChapter, from, to)
	return change
}

func summarizeImpact(changes []ChapterChange) ImpactSummary {
	summary := ImpactSummary{}
	seenOwners := map[string]bool{}
	for _, change := range changes {
		if change.Excluded {
			summary.ExcludedChapters++
			continue
		}
		summary.AffectedChapters++
		if change.Kind == "propagated" {
			summary.PropagatedChapters++
		}
		summary.Lessons += len(change.Impact.Lessons)
		summary.Practices += len(change.Impact.Practices)
		summary.Arrangements += len(change.Impact.Arrangements)
		summary.MaterialIssues += len(change.Impact.MaterialIssues)
		for _, owner := range change.Impact.Owners {
			seenOwners[owner.ID] = true
		}
		for _, retained := range change.Impact.Retained {
			summary.RetainedLearners += retained.Learners
		}
	}
	summary.Owners = len(seenOwners)
	return summary
}

func changeByKey(comparison Comparison, key string) (ChapterChange, bool) {
	for _, change := range comparison.Chapters {
		if change.Key == key {
			return change, true
		}
	}
	return ChapterChange{}, false
}

func describeCounts(counts DirectCounts) string {
	return fmt.Sprintf("新增 %d、删除 %d、改写 %d", counts.Added, counts.Deleted, counts.Rewritten)
}

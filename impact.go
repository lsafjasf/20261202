package main

import "sort"

func collectImpact(store Store, key string, oldChapter, newChapter *Chapter,
	from, to Version) ChapterImpact {
	impact := ChapterImpact{
		Lessons:        []AffectedLesson{},
		Practices:      []AffectedPractice{},
		Arrangements:   []AffectedArrangement{},
		Owners:         []Person{},
		MaterialIssues: []MaterialIssue{},
		Retained:       []RetainedInfo{},
	}
	people := peopleMap(store.People)
	ownerIDs := map[string]bool{}
	addOwner := func(id string) {
		if id != "" {
			ownerIDs[id] = true
		}
	}
	appendChapter := func(chapter *Chapter, version Version) {
		if chapter == nil {
			return
		}
		addOwner(chapter.OwnerID)
		for _, item := range chapter.Lessons {
			impact.Lessons = append(impact.Lessons, AffectedLesson{
				ID: item.ID, Title: item.Title, Date: item.Date, Time: item.Time,
				Duration: item.Duration, Status: item.Status, OwnerID: item.OwnerID,
				Version: version.ID, VersionLabel: version.Label,
			})
			addOwner(item.OwnerID)
		}
		for _, item := range chapter.Practices {
			impact.Practices = append(impact.Practices, AffectedPractice{
				ID: item.ID, Title: item.Title, Type: item.Type, Due: item.Due,
				Status: item.Status, OwnerID: item.OwnerID,
				Version: version.ID, VersionLabel: version.Label,
			})
			addOwner(item.OwnerID)
		}
	}
	appendChapter(oldChapter, from)
	appendChapter(newChapter, to)

	appendCohorts := func(version Version) {
		for _, cohort := range version.Cohorts {
			for _, chapterKey := range cohort.ChapterKeys {
				if chapterKey != key {
					continue
				}
				impact.Arrangements = append(impact.Arrangements, AffectedArrangement{
					ID: cohort.ID, Name: cohort.Name, Learners: cohort.Learners,
					Schedule: cohort.Schedule, Status: cohort.Status, OwnerID: cohort.OwnerID,
					Version: version.ID, VersionLabel: version.Label,
				})
				addOwner(cohort.OwnerID)
				break
			}
		}
	}
	if oldChapter != nil {
		appendCohorts(from)
	}
	if newChapter != nil {
		appendCohorts(to)
	}

	impact.MaterialIssues = collectMaterialIssues(oldChapter, newChapter, from, to)
	impact.Retained = collectRetained(from, to, key)

	impact.Lessons = dedupeLessons(impact.Lessons)
	impact.Practices = dedupePractices(impact.Practices)
	impact.Arrangements = dedupeArrangements(impact.Arrangements)
	for id := range ownerIDs {
		person, ok := people[id]
		if !ok {
			person = Person{ID: id, Name: id, Role: "负责人", Avatar: "?"}
		}
		impact.Owners = append(impact.Owners, person)
	}
	sort.Slice(impact.Owners, func(i, j int) bool {
		return impact.Owners[i].Name < impact.Owners[j].Name
	})
	return impact
}

func peopleMap(people []Person) map[string]Person {
	result := make(map[string]Person, len(people))
	for _, person := range people {
		result[person.ID] = person
	}
	return result
}

func collectMaterialIssues(oldChapter, newChapter *Chapter, from, to Version) []MaterialIssue {
	issues := []MaterialIssue{}
	oldMaterials := map[string]Material{}
	if oldChapter != nil {
		for _, item := range oldChapter.Materials {
			oldMaterials[item.ID] = item
		}
	}
	seen := map[string]bool{}
	if newChapter != nil {
		for _, item := range newChapter.Materials {
			if item.Status != "disabled" {
				continue
			}
			seen[item.ID] = true
			issues = append(issues, makeMaterialIssue(newChapter, item, "新版资料已停用，学习路径需要替代内容", to))
		}
	}
	if oldChapter != nil {
		for _, item := range oldChapter.Materials {
			if seen[item.ID] {
				continue
			}
			if newChapter == nil {
				issues = append(issues, makeMaterialIssue(oldChapter, item, "章节已删除，原资料不可继续使用", from))
				continue
			}
			found := false
			for _, next := range newChapter.Materials {
				if next.ID == item.ID {
					found = true
					break
				}
			}
			if !found {
				issues = append(issues, makeMaterialIssue(oldChapter, item, "新版已移除该资料，需要可替代内容", from))
			}
		}
	}
	return issues
}

func makeMaterialIssue(chapter *Chapter, item Material, reason string, version Version) MaterialIssue {
	issue := MaterialIssue{
		ID: item.ID, Title: item.Title, Type: item.Type, Reason: reason,
		Version: version.ID, VersionLabel: version.Label,
	}
	issue.Substitute = generateSubstitute(chapter.Title, item, reason)
	return issue
}

func collectRetained(from, to Version, key string) []RetainedInfo {
	type bucket struct {
		cohortName string
		learners   map[string]bool
	}
	buckets := map[string]*bucket{}
	appendProgress := func(version Version) {
		cohorts := cohortMap(version.Cohorts)
		for _, progress := range version.Progress {
			if progress.ChapterKey != key || progress.Status != "completed" {
				continue
			}
			b, ok := buckets[progress.CohortID]
			if !ok {
				name := progress.CohortID
				if cohort, found := cohorts[progress.CohortID]; found {
					name = cohort.Name
				}
				b = &bucket{cohortName: name, learners: map[string]bool{}}
				buckets[progress.CohortID] = b
			}
			b.learners[progress.Learner] = true
		}
	}
	appendProgress(from)
	appendProgress(to)
	result := make([]RetainedInfo, 0, len(buckets))
	for cohortID, b := range buckets {
		names := make([]string, 0, len(b.learners))
		for name := range b.learners {
			names = append(names, name)
		}
		sort.Strings(names)
		result = append(result, RetainedInfo{
			CohortID: cohortID, CohortName: b.cohortName,
			Learners: len(names), LearnerNames: names,
			ChapterKey: key,
			Note:       "已完成旧版学习，记录保留，无需重新学习",
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CohortName < result[j].CohortName
	})
	return result
}

func cohortMap(cohorts []Cohort) map[string]Cohort {
	result := make(map[string]Cohort, len(cohorts))
	for _, cohort := range cohorts {
		result[cohort.ID] = cohort
	}
	return result
}

func dedupeLessons(items []AffectedLesson) []AffectedLesson {
	seen := map[string]bool{}
	result := make([]AffectedLesson, 0, len(items))
	for _, item := range items {
		id := item.Version + "|" + item.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, item)
	}
	return result
}

func dedupePractices(items []AffectedPractice) []AffectedPractice {
	seen := map[string]bool{}
	result := make([]AffectedPractice, 0, len(items))
	for _, item := range items {
		id := item.Version + "|" + item.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, item)
	}
	return result
}

func dedupeArrangements(items []AffectedArrangement) []AffectedArrangement {
	seen := map[string]bool{}
	result := make([]AffectedArrangement, 0, len(items))
	for _, item := range items {
		id := item.Version + "|" + item.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, item)
	}
	return result
}

package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type CourseOption struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Code        string        `json:"code"`
	Description string        `json:"description"`
	OwnerID     string        `json:"ownerId"`
	Versions    []VersionMeta `json:"versions"`
}

type BootstrapResponse struct {
	Courses         []CourseOption `json:"courses"`
	People          []Person       `json:"people"`
	Model           ModelInfo      `json:"model"`
	DefaultReviewID string         `json:"defaultReviewId"`
	Comparison      Comparison     `json:"comparison"`
}

type SelectReviewRequest struct {
	CourseID    string `json:"courseId"`
	FromVersion string `json:"fromVersion"`
	ToVersion   string `json:"toVersion"`
}

type ReviewActionRequest struct {
	Type       string `json:"type"`
	ChapterKey string `json:"chapterKey"`
	Reason     string `json:"reason"`
}

type ActionResult struct {
	Comparison Comparison `json:"comparison"`
	Message    string     `json:"message"`
}

func (a *App) Bootstrap() BootstrapResponse {
	a.mu.RLock()
	defer a.mu.RUnlock()
	options := make([]CourseOption, 0, len(a.data.Courses))
	for _, course := range a.data.Courses {
		versions := make([]VersionMeta, 0, len(course.Versions))
		for _, version := range course.Versions {
			versions = append(versions, versionMeta(version))
		}
		options = append(options, CourseOption{
			ID: course.ID, Title: course.Title, Code: course.Code,
			Description: course.Description, OwnerID: course.OwnerID, Versions: versions,
		})
	}
	reviewID := ""
	for _, review := range a.data.Reviews {
		if reviewID == "" || review.UpdatedAt.After(mustReviewTime(a.data.Reviews, reviewID)) {
			reviewID = review.ID
		}
	}
	response := BootstrapResponse{
		Courses: options, People: a.data.People, Model: localModelInfo(), DefaultReviewID: reviewID,
	}
	if review, ok := a.review(reviewID); ok {
		if course, found := a.course(review.CourseID); found {
			from, _ := a.version(course, review.FromVersion)
			to, _ := a.version(course, review.ToVersion)
			response.Comparison = buildComparison(a.data, course, from, to, review)
		}
	}
	return response
}

func mustReviewTime(reviews []Review, id string) time.Time {
	for _, review := range reviews {
		if review.ID == id {
			return review.UpdatedAt
		}
	}
	return time.Time{}
}

func (a *App) SelectReview(request SelectReviewRequest) (Comparison, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	course, ok := a.course(request.CourseID)
	if !ok {
		return Comparison{}, &AppError{Status: http.StatusNotFound, Message: "课程不存在"}
	}
	from, ok := a.version(course, request.FromVersion)
	if !ok {
		return Comparison{}, &AppError{Status: http.StatusBadRequest, Message: "起始版本不存在"}
	}
	to, ok := a.version(course, request.ToVersion)
	if !ok {
		return Comparison{}, &AppError{Status: http.StatusBadRequest, Message: "目标版本不存在"}
	}
	if from.ID == to.ID {
		return Comparison{}, &AppError{Status: http.StatusBadRequest, Message: "请选择两个不同的课程版本"}
	}
	for _, review := range a.data.Reviews {
		if review.CourseID == course.ID && review.FromVersion == from.ID && review.ToVersion == to.ID {
			return buildComparison(a.data, course, from, to, review), nil
		}
	}
	now := time.Now().UTC()
	review := Review{
		ID: newID("REV"), CourseID: course.ID, FromVersion: from.ID, ToVersion: to.ID,
		Status: "reviewing", Exclusions: []Exclusion{}, TaskIDs: []string{},
		CreatedAt: now, UpdatedAt: now,
	}
	review.History = []Action{{
		ID: newID("ACT"), Type: "created", Message: "发起版本影响评审", CreatedAt: now,
	}}
	a.data.Reviews = append(a.data.Reviews, review)
	if err := a.saveLocked(); err != nil {
		return Comparison{}, err
	}
	return buildComparison(a.data, course, from, to, review), nil
}

func (a *App) ReviewComparison(id string) (Comparison, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	review, ok := a.review(id)
	if !ok {
		return Comparison{}, &AppError{Status: http.StatusNotFound, Message: "评审记录不存在"}
	}
	course, ok := a.course(review.CourseID)
	if !ok {
		return Comparison{}, &AppError{Status: http.StatusNotFound, Message: "课程不存在"}
	}
	from, ok := a.version(course, review.FromVersion)
	to, ok2 := a.version(course, review.ToVersion)
	if !ok || !ok2 {
		return Comparison{}, &AppError{Status: http.StatusInternalServerError, Message: "版本数据不完整"}
	}
	return buildComparison(a.data, course, from, to, review), nil
}

func (a *App) ApplyAction(reviewID string, request ReviewActionRequest) (ActionResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	index := a.reviewIndex(reviewID)
	if index < 0 {
		return ActionResult{}, &AppError{Status: http.StatusNotFound, Message: "评审记录不存在"}
	}
	review := &a.data.Reviews[index]
	course, ok := a.course(review.CourseID)
	if !ok {
		return ActionResult{}, &AppError{Status: http.StatusNotFound, Message: "课程不存在"}
	}
	from, _ := a.version(course, review.FromVersion)
	to, _ := a.version(course, review.ToVersion)
	comparison := buildComparison(a.data, course, from, to, *review)
	before := snapshotReview(*review)
	message := ""

	switch request.Type {
	case "exclude":
		if review.Status != "reviewing" {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "影响范围已确认，请先撤销确认后再排除"}
		}
		if _, found := changeByKey(comparison, request.ChapterKey); !found {
			return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "章节不在当前影响范围内"}
		}
		if _, found := exclusionByKey(review.Exclusions, request.ChapterKey); found {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "该章节已排除"}
		}
		reason := strings.TrimSpace(request.Reason)
		if reason == "" {
			reason = "人工复核确认：与本轮交付无关"
		}
		review.Exclusions = append(review.Exclusions, Exclusion{
			ChapterKey: request.ChapterKey, Reason: reason, CreatedAt: time.Now().UTC(),
		})
		message = "已排除误报：" + chapterTitleFromComparison(comparison, request.ChapterKey)
	case "restore":
		if review.Status != "reviewing" {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "影响范围已确认，请先撤销确认后再调整"}
		}
		if !removeExclusion(review, request.ChapterKey) {
			return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "该章节不在排除列表中"}
		}
		message = "已恢复影响项：" + chapterTitleFromComparison(comparison, request.ChapterKey)
	case "confirm":
		if review.Status != "reviewing" {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "影响范围已经确认"}
		}
		if comparison.ImpactSummary.AffectedChapters == 0 {
			return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "没有可确认的影响范围"}
		}
		now := time.Now().UTC()
		review.Status = "confirmed"
		review.ConfirmedAt = &now
		message = fmt.Sprintf("已确认 %d 个章节的影响范围", comparison.ImpactSummary.AffectedChapters)
	case "generate_tasks":
		if review.Status != "confirmed" {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "请先确认影响范围"}
		}
		if len(review.TaskIDs) > 0 {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "更新任务已经生成"}
		}
		active := activeChanges(comparison)
		if len(active) == 0 {
			return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "没有可生成的更新任务"}
		}
		now := time.Now().UTC()
		createdIDs := a.createTasks(review, course, active, now)
		review.Status = "tasks_generated"
		review.GeneratedAt = &now
		message = fmt.Sprintf("已生成 %d 个更新任务", len(createdIDs))
		review.History = append(review.History, Action{
			ID: newID("ACT"), Type: "generate_tasks",
			Message: message, CreatedAt: now, Snapshot: before, CreatedTaskIDs: createdIDs,
		})
		review.UpdatedAt = now
		if err := a.saveLocked(); err != nil {
			return ActionResult{}, err
		}
		return ActionResult{Comparison: buildComparison(a.data, course, from, to, *review), Message: message}, nil
	case "undo":
		actionIndex := latestUndoableAction(review)
		if actionIndex < 0 {
			return ActionResult{}, &AppError{Status: http.StatusConflict, Message: "没有可撤销的操作"}
		}
		action := &review.History[actionIndex]
		restoreReview(review, action.Snapshot)
		if len(action.CreatedTaskIDs) > 0 {
			a.removeTasks(action.CreatedTaskIDs)
		}
		action.Undone = true
		message = "已撤销：" + action.Message
	default:
		return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "不支持的操作类型"}
	}

	if request.Type != "undo" {
		review.History = append(review.History, Action{
			ID: newID("ACT"), Type: request.Type, Message: message,
			CreatedAt: time.Now().UTC(), Snapshot: before,
		})
	}
	review.UpdatedAt = time.Now().UTC()
	if err := a.saveLocked(); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Comparison: buildComparison(a.data, course, from, to, *review), Message: message}, nil
}

func (a *App) createTasks(review *Review, course Course, changes []ChapterChange, now time.Time) []string {
	ids := make([]string, 0, len(changes))
	due := now.AddDate(0, 0, 7).Format("2006-01-02")
	for _, change := range changes {
		assignee := reviewAssignee(change)
		task := Task{
			ID: newID("TSK"), ReviewID: review.ID, CourseID: course.ID,
			ChapterKey: change.Key, Title: taskTitle(change), Kind: change.Kind,
			AssigneeID: assignee, Status: "todo", Due: due, CreatedAt: now, UpdatedAt: now,
			Items: TaskItems{
				Lessons: len(change.Impact.Lessons), Practices: len(change.Impact.Practices),
				Arrangements:       len(change.Impact.Arrangements),
				MaterialIssues:     len(change.Impact.MaterialIssues),
				PropagatedChapters: boolInt(change.Kind == "propagated"),
			},
			RetainedLearners: change.Impact.Retained,
		}
		ids = append(ids, task.ID)
		a.data.Tasks = append(a.data.Tasks, task)
	}
	review.TaskIDs = ids
	return ids
}

func (a *App) UpdateTaskStatus(taskID, status string) (ActionResult, error) {
	if status != "todo" && status != "doing" && status != "done" {
		return ActionResult{}, &AppError{Status: http.StatusBadRequest, Message: "无效的任务状态"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	taskIndex := -1
	for i := range a.data.Tasks {
		if a.data.Tasks[i].ID == taskID {
			taskIndex = i
			break
		}
	}
	if taskIndex < 0 {
		return ActionResult{}, &AppError{Status: http.StatusNotFound, Message: "任务不存在"}
	}
	task := &a.data.Tasks[taskIndex]
	task.Status = status
	task.UpdatedAt = time.Now().UTC()
	reviewIndex := a.reviewIndex(task.ReviewID)
	if reviewIndex < 0 {
		return ActionResult{}, &AppError{Status: http.StatusNotFound, Message: "评审记录不存在"}
	}
	review := a.data.Reviews[reviewIndex]
	course, _ := a.course(review.CourseID)
	from, _ := a.version(course, review.FromVersion)
	to, _ := a.version(course, review.ToVersion)
	if err := a.saveLocked(); err != nil {
		return ActionResult{}, err
	}
	labels := map[string]string{"todo": "待处理", "doing": "处理中", "done": "已完成"}
	return ActionResult{
		Comparison: buildComparison(a.data, course, from, to, review),
		Message:    "任务状态已更新为「" + labels[status] + "」",
	}, nil
}

func activeChanges(comparison Comparison) []ChapterChange {
	result := make([]ChapterChange, 0)
	for _, change := range comparison.Chapters {
		if !change.Excluded {
			result = append(result, change)
		}
	}
	return result
}

func exclusionByKey(items []Exclusion, key string) (Exclusion, bool) {
	for _, item := range items {
		if item.ChapterKey == key {
			return item, true
		}
	}
	return Exclusion{}, false
}

func removeExclusion(review *Review, key string) bool {
	for i, item := range review.Exclusions {
		if item.ChapterKey == key {
			review.Exclusions = append(review.Exclusions[:i], review.Exclusions[i+1:]...)
			return true
		}
	}
	return false
}

func latestUndoableAction(review *Review) int {
	for i := len(review.History) - 1; i >= 0; i-- {
		action := review.History[i]
		if action.Undone {
			continue
		}
		switch action.Type {
		case "exclude", "restore", "confirm", "generate_tasks":
			return i
		default:
			return -1
		}
	}
	return -1
}

func (a *App) removeTasks(ids []string) {
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	tasks := a.data.Tasks[:0]
	for _, task := range a.data.Tasks {
		if !remove[task.ID] {
			tasks = append(tasks, task)
		}
	}
	a.data.Tasks = tasks
}

func (a *App) reviewIndex(id string) int {
	for i := range a.data.Reviews {
		if a.data.Reviews[i].ID == id {
			return i
		}
	}
	return -1
}

func reviewAssignee(change ChapterChange) string {
	if change.New != nil && change.New.OwnerID != "" {
		return change.New.OwnerID
	}
	if change.Old != nil && change.Old.OwnerID != "" {
		return change.Old.OwnerID
	}
	return "p-lin"
}

func taskTitle(change ChapterChange) string {
	switch change.Kind {
	case "added":
		return "补齐新增章节《" + change.Title + "》"
	case "deleted":
		return "下线旧章节《" + change.Title + "》并完成资料归档"
	case "rewritten":
		return "更新改写章节《" + change.Title + "》"
	default:
		return "核验先修传播影响《" + change.Title + "》"
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func chapterTitleFromComparison(comparison Comparison, key string) string {
	change, ok := changeByKey(comparison, key)
	if !ok {
		return key
	}
	return change.Title
}

func newID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(buffer))
}

package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"focusreview/internal/analyze"
	"focusreview/internal/domain"
	"focusreview/internal/merge"
	"focusreview/internal/scoring"
	"focusreview/internal/seed"
	"focusreview/internal/weekly"
)

func analyzeCatalog() []analyze.CatalogView { return analyze.CatalogViews() }

// reviewView augments a saved review with the live comparability flag.
type reviewView struct {
	domain.WeeklyReview
	Comparable         bool   `json:"comparable"`
	IncomparableReason string `json:"incomparableReason,omitempty"`
}

func toReviewView(r domain.WeeklyReview) reviewView {
	cur := scoring.Current().Version
	rv := reviewView{WeeklyReview: r, Comparable: r.RuleVersion == cur}
	if !rv.Comparable {
		rv.IncomparableReason = scoring.IncomparableReason(r.RuleVersion)
	}
	return rv
}

type sessionRequest struct {
	Date          string                `json:"date"`
	TaskID        string                `json:"taskId"`
	TaskName      string                `json:"taskName"`
	TaskVersion   string                `json:"taskVersion"`
	PlannedMin    int                   `json:"plannedMin"`
	ActualMin     int                   `json:"actualMin"`
	Interruptions []domain.Interruption `json:"interruptions"`
}

func (req *sessionRequest) validate() (string, error) {
	date := strings.TrimSpace(req.Date)
	weekID, err := weekly.WeekIDOfDate(date)
	if err != nil {
		return "", err
	}
	if req.PlannedMin < 1 || req.PlannedMin > 600 {
		return "", fmt.Errorf("计划专注时长需在 1-600 分钟之间")
	}
	if req.ActualMin < 1 || req.ActualMin > 600 {
		return "", fmt.Errorf("实际专注时长需在 1-600 分钟之间")
	}
	if len(req.Interruptions) > 20 {
		return "", fmt.Errorf("中断原因最多 20 条")
	}
	for i := range req.Interruptions {
		raw := strings.TrimSpace(req.Interruptions[i].RawReason)
		if raw == "" {
			return "", fmt.Errorf("第 %d 条中断原因为空", i+1)
		}
		if len([]rune(raw)) > 100 {
			return "", fmt.Errorf("中断原因最长 100 字")
		}
		if req.Interruptions[i].Count < 0 || req.Interruptions[i].Count > 99 {
			return "", fmt.Errorf("中断次数需在 0-99 之间")
		}
	}
	req.Date = date
	req.TaskName = strings.TrimSpace(req.TaskName)
	req.TaskVersion = strings.TrimSpace(req.TaskVersion)
	req.TaskID = strings.TrimSpace(req.TaskID)
	return weekID, nil
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req sessionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if _, err := req.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items := analyze.NormalizeInterruptions(req.Interruptions)
	a := analyze.Analyze(analyze.SessionInput{
		PlannedMin: req.PlannedMin, ActualMin: req.ActualMin, Interruptions: req.Interruptions,
	}, scoring.Current())
	writeJSON(w, http.StatusOK, map[string]any{"analysis": a, "interruptions": items})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	week := strings.TrimSpace(r.URL.Query().Get("week"))
	if week != "" {
		if _, _, err := weekly.Range(week); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": s.store.Sessions(week)})
}

func (s *Server) resolveTask(req *sessionRequest) (taskID, taskName, version string) {
	version = req.TaskVersion
	if version == "" {
		version = "v1"
	}
	if req.TaskID != "" {
		taskID = req.TaskID
		taskName = req.TaskName
		if taskName == "" {
			for _, sess := range s.store.Sessions("") {
				if sess.TaskID == taskID {
					taskName = sess.TaskName
					break
				}
			}
		}
		if taskName == "" {
			taskName = taskID
		}
		return
	}
	taskName = req.TaskName
	if taskName == "" {
		taskName = "未命名任务"
	}
	taskID = "t_" + strconv.FormatInt(s.now().UnixNano(), 36)
	return
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req sessionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	weekID, err := req.validate()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	taskID, taskName, version := s.resolveTask(&req)
	rule := scoring.Current()
	items := analyze.NormalizeInterruptions(req.Interruptions)
	a := analyze.Analyze(analyze.SessionInput{
		PlannedMin: req.PlannedMin, ActualMin: req.ActualMin, Interruptions: req.Interruptions,
	}, rule)
	seq := s.store.NextSeq()
	now := s.now().Format(time.RFC3339)
	sess := domain.FocusSession{
		ID:            fmt.Sprintf("FS-%04d", seq),
		WeekID:        weekID,
		Date:          req.Date,
		TaskID:        taskID,
		TaskName:      taskName,
		TaskVersion:   version,
		PlannedMin:    req.PlannedMin,
		ActualMin:     req.ActualMin,
		Interruptions: items,
		Analysis:      a,
		RuleVersion:   rule.Version,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.store.AddSession(sess); err != nil {
		writeError(w, http.StatusInternalServerError, "保存记录失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"session": sess,
		"week":    s.weekDetail(weekID),
	})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteSession(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleListReviews(w http.ResponseWriter, r *http.Request) {
	reviews := s.store.Reviews()
	views := make([]reviewView, 0, len(reviews))
	for _, rv := range reviews {
		views = append(views, toReviewView(rv))
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": views, "currentRuleVersion": scoring.Current().Version})
}

// weekDetail builds the editor payload for one week: live sessions, the
// current-rule draft (with week-over-week narrative) and the saved review.
func (s *Server) weekDetail(weekID string) map[string]any {
	data := s.store.Snapshot()
	current := scoring.Current()
	ss := sessionsOfWeek(data.Sessions, weekID)

	var existing *domain.WeeklyReview
	if rv, ok := s.store.GetReview(weekID); ok {
		existing = &rv
	}
	var prev *domain.WeeklyReview
	allWeeks := weekly.AllWeekIDs(data.Sessions, data.Reviews)
	for i, wid := range allWeeks {
		if wid == weekID && i > 0 {
			if prv, ok := s.store.GetReview(allWeeks[i-1]); ok {
				prev = &prv
			}
			break
		}
	}
	draft := weekly.DraftReview(weekID, data.Sessions, current, prev)

	metrics := draft.Metrics
	var reviewOut any
	if existing != nil {
		metrics = existing.Metrics
		reviewOut = toReviewView(*existing)
	}
	return map[string]any{
		"weekId":             weekID,
		"metrics":            metrics,
		"draft":              draft,
		"review":             reviewOut,
		"sessions":           ss,
		"currentRuleVersion": current.Version,
	}
}

func (s *Server) handleGetWeek(w http.ResponseWriter, r *http.Request) {
	weekID := r.PathValue("weekId")
	if _, _, err := weekly.Range(weekID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.weekDetail(weekID))
}

type saveReviewRequest struct {
	Title       string   `json:"title"`
	Conclusion  string   `json:"conclusion"`
	Adjustments []string `json:"adjustments"`
}

func (s *Server) handleSaveReview(w http.ResponseWriter, r *http.Request) {
	weekID := r.PathValue("weekId")
	if _, _, err := weekly.Range(weekID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req saveReviewRequest
	if !decodeBody(w, r, &req) {
		return
	}
	conclusion := strings.TrimSpace(req.Conclusion)
	if conclusion == "" {
		writeError(w, http.StatusBadRequest, "复盘结论不能为空")
		return
	}
	if len([]rune(conclusion)) > 2000 {
		writeError(w, http.StatusBadRequest, "结论最长 2000 字")
		return
	}
	adjustments := make([]string, 0, len(req.Adjustments))
	for _, a := range req.Adjustments {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if len([]rune(a)) > 200 {
			writeError(w, http.StatusBadRequest, "单条调整建议最长 200 字")
			return
		}
		adjustments = append(adjustments, a)
	}
	if len(adjustments) > 8 {
		adjustments = adjustments[:8]
	}

	data := s.store.Snapshot()
	weekSessions := sessionsOfWeek(data.Sessions, weekID)
	if len(weekSessions) == 0 {
		writeError(w, http.StatusBadRequest, "该周还没有专注记录，请先添加一条专注记录")
		return
	}

	var prev *domain.WeeklyReview
	allWeeks := weekly.AllWeekIDs(data.Sessions, data.Reviews)
	for i, wid := range allWeeks {
		if wid == weekID && i > 0 {
			if prv, ok := s.store.GetReview(allWeeks[i-1]); ok {
				prev = &prv
			}
			break
		}
	}
	draft := weekly.DraftReview(weekID, data.Sessions, scoring.Current(), prev)

	now := s.now().Format(time.RFC3339)
	createdAt := now
	if existing, ok := s.store.GetReview(weekID); ok {
		createdAt = existing.CreatedAt
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = draft.Title
	}
	review := domain.WeeklyReview{
		ID:              "WR-" + weekID,
		WeekID:          weekID,
		Title:           title,
		Conclusion:      conclusion,
		DraftConclusion: draft.DraftConclusion,
		Adjustments:     adjustments,
		SessionIDs:      draft.SessionIDs,
		TaskVersions:    draft.TaskVersions,
		Metrics:         draft.Metrics,
		Score:           draft.Score,
		RuleVersion:     scoring.Current().Version,
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}
	if err := s.store.UpsertReview(review); err != nil {
		writeError(w, http.StatusInternalServerError, "保存周复盘失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"review": toReviewView(review),
		"week":   s.weekDetail(weekID),
	})
}

type crossWeekRequest struct {
	WeekIDs []string `json:"weekIds"`
}

func (s *Server) handleCrossWeek(w http.ResponseWriter, r *http.Request) {
	var req crossWeekRequest
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	data := s.store.Snapshot()
	weekIDs := req.WeekIDs
	if len(weekIDs) == 0 {
		weekIDs = weekly.AllWeekIDs(data.Sessions, data.Reviews)
	}
	report, err := merge.Build(weekIDs, data.Sessions, data.Reviews, scoring.Current(), s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	data := seed.Build()
	if err := s.store.ReplaceAll(data); err != nil {
		writeError(w, http.StatusInternalServerError, "重置示例数据失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"sessions":           len(data.Sessions),
		"reviews":            len(data.Reviews),
		"currentRuleVersion": scoring.Current().Version,
	})
}

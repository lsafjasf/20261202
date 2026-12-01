package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
)

type Service struct {
	store *Store
	model MockModel
}

type appError struct {
	Status  int
	Message string
}

func (e *appError) Error() string {
	return e.Message
}

func NewService(store *Store) *Service {
	return &Service{store: store, model: MockModel{}}
}

func (s *Service) State() State {
	return stateFromWorkspace(s.store.Snapshot())
}

func (s *Service) UpdateJob(title string, competencies []Competency) (State, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return State{}, &appError{Status: http.StatusBadRequest, Message: "岗位名称不能为空"}
	}
	if len(competencies) == 0 {
		return State{}, &appError{Status: http.StatusBadRequest, Message: "至少保留一项岗位能力"}
	}

	normalized := make([]Competency, 0, len(competencies))
	seenIDs := make(map[string]bool)
	seenNames := make(map[string]bool)
	for _, item := range competencies {
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Description = strings.TrimSpace(item.Description)
		if item.Name == "" {
			return State{}, &appError{Status: http.StatusBadRequest, Message: "能力名称不能为空"}
		}
		nameKey := strings.ToLower(item.Name)
		if seenNames[nameKey] {
			return State{}, &appError{Status: http.StatusBadRequest, Message: "能力名称不能重复：" + item.Name}
		}
		if item.ID == "" {
			item.ID = newID("comp")
		}
		if seenIDs[item.ID] {
			return State{}, &appError{Status: http.StatusBadRequest, Message: "能力 ID 不能重复"}
		}
		seenNames[nameKey] = true
		seenIDs[item.ID] = true
		normalized = append(normalized, item)
	}

	ws, err := s.store.Update(func(ws *Workspace) error {
		now := s.store.now()
		changed := ws.Job.Title != title || !sameCompetencies(ws.Job.Competencies, normalized)
		if !changed {
			return nil
		}
		oldVersion := ws.Job.Version
		ws.Job.Title = title
		ws.Job.Competencies = normalized
		ws.Job.Version++
		ws.Job.UpdatedAt = now
		for i := range ws.Questions {
			question := &ws.Questions[i]
			if question.Deleted || question.JobVersion >= ws.Job.Version {
				continue
			}
			question.Stale = true
			question.StaleReason = fmt.Sprintf("岗位已从 v%d 更新到 v%d，题目基于旧版本能力要求", oldVersion, ws.Job.Version)
			question.UpdatedAt = now
		}
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return stateFromWorkspace(ws), nil
}

func (s *Service) SetCandidateExperience(experience string) (State, error) {
	experience = strings.TrimSpace(experience)
	if len([]rune(experience)) > 4000 {
		return State{}, &appError{Status: http.StatusBadRequest, Message: "候选人经历不能超过 4000 字"}
	}
	ws, err := s.store.Update(func(ws *Workspace) error {
		ws.CandidateExperience = experience
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return stateFromWorkspace(ws), nil
}

func (s *Service) Generate(experience string, competencyIDs []string) (GenerateResult, error) {
	experience = strings.TrimSpace(experience)
	if experience == "" {
		return GenerateResult{}, &appError{Status: http.StatusBadRequest, Message: "请先填写候选人经历"}
	}
	if len([]rune(experience)) > 4000 {
		return GenerateResult{}, &appError{Status: http.StatusBadRequest, Message: "候选人经历不能超过 4000 字"}
	}

	var added []Question
	var skipReasons []string
	ws, err := s.store.Update(func(ws *Workspace) error {
		if len(ws.Job.Competencies) == 0 {
			return &appError{Status: http.StatusBadRequest, Message: "岗位还没有能力项"}
		}
		selected := selectCompetencies(ws.Job, competencyIDs)
		if len(selected) == 0 {
			return &appError{Status: http.StatusBadRequest, Message: "没有找到可生成题目的能力项"}
		}
		ws.CandidateExperience = experience
		now := s.store.now()
		for _, competency := range selected {
			groupQuestions := questionsInCompetency(ws.Questions, ws.Job.ID, competency.ID, false)
			ordinal := len(groupQuestions)
			variantCount := s.model.VariantCount(competency)
			created := false
			for attempt := 0; attempt < variantCount; attempt++ {
				draft := s.model.Generate(competency, experience, ordinal+attempt)
				fingerprint := questionFingerprint(ws.Job.ID, ws.Job.Version, competency.ID, draft.Text)
				if hasFingerprint(ws.Questions, fingerprint) {
					continue
				}
				question := s.buildQuestion(ws, competency, draft, now, fingerprint)
				ws.Questions = append(ws.Questions, question)
				added = append(added, question)
				created = true
				break
			}
			if !created {
				skipReasons = append(skipReasons, competency.Name+"：该版本已有全部可用变体，已去重")
			}
		}
		return nil
	})
	if err != nil {
		return GenerateResult{}, err
	}

	result := GenerateResult{
		State:       stateFromWorkspace(ws),
		Added:       added,
		Skipped:     len(skipReasons),
		SkipReasons: skipReasons,
	}
	switch {
	case len(added) > 0 && len(skipReasons) > 0:
		result.Message = fmt.Sprintf("新增 %d 道题，跳过 %d 项重复考点", len(added), len(skipReasons))
	case len(added) > 0:
		result.Message = fmt.Sprintf("已生成 %d 道新题，并保留同考点变体", len(added))
	default:
		result.Message = "本次没有新增题目：相同能力与版本下已有这些变体，已自动去重"
	}
	return result, nil
}

func (s *Service) SetFavorite(id string, favorite bool) (State, error) {
	ws, err := s.store.Update(func(ws *Workspace) error {
		question := findQuestion(ws.Questions, id)
		if question == nil {
			return &appError{Status: http.StatusNotFound, Message: "题目不存在"}
		}
		question.Favorite = favorite
		question.UpdatedAt = s.store.now()
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return stateFromWorkspace(ws), nil
}

func (s *Service) Delete(id string) (State, error) {
	ws, err := s.store.Update(func(ws *Workspace) error {
		question := findQuestion(ws.Questions, id)
		if question == nil {
			return &appError{Status: http.StatusNotFound, Message: "题目不存在"}
		}
		question.Deleted = true
		question.UpdatedAt = s.store.now()
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return stateFromWorkspace(ws), nil
}

func (s *Service) Replace(id, experience string) (ReplaceResult, error) {
	experience = strings.TrimSpace(experience)
	if len([]rune(experience)) > 4000 {
		return ReplaceResult{}, &appError{Status: http.StatusBadRequest, Message: "候选人经历不能超过 4000 字"}
	}

	var replacement Question
	ws, err := s.store.Update(func(ws *Workspace) error {
		target := findQuestion(ws.Questions, id)
		if target == nil {
			return &appError{Status: http.StatusNotFound, Message: "题目不存在"}
		}
		if target.Archived {
			return &appError{Status: http.StatusConflict, Message: "已归档的变体不能再次替换"}
		}
		competency, ok := findCompetency(ws.Job, target.CompetencyID)
		if !ok {
			return &appError{Status: http.StatusConflict, Message: "该题引用的能力项已不在当前岗位中，请先恢复能力项"}
		}
		if experience == "" {
			experience = ws.CandidateExperience
		}
		now := s.store.now()
		group := target.VariantGroup
		if group == "" {
			group = variantGroupID(ws.Job.ID, target.CompetencyID, target.AssessmentPoint)
		}

		var chosen DraftQuestion
		found := false
		variantCount := s.model.VariantCount(competency)
		for ordinal := 0; ordinal < variantCount; ordinal++ {
			draft := s.model.Generate(competency, experience, ordinal)
			fingerprint := questionFingerprint(ws.Job.ID, ws.Job.Version, competency.ID, draft.Text)
			if hasFingerprint(ws.Questions, fingerprint) {
				continue
			}
			if normalizeForDedupe(draft.Text) == normalizeForDedupe(target.Text) {
				continue
			}
			chosen = draft
			found = true
			break
		}
		if !found {
			return &appError{Status: http.StatusConflict, Message: "该考点在当前版本暂无可用的新变体"}
		}

		fingerprint := questionFingerprint(ws.Job.ID, ws.Job.Version, competency.ID, chosen.Text)
		replacement = s.buildQuestion(ws, competency, chosen, now, fingerprint)
		replacement.VariantGroup = group
		replacement.VariantNo = nextVariantNo(ws.Questions, group)
		replacement.RootQuestionID = target.RootQuestionID
		if replacement.RootQuestionID == "" {
			replacement.RootQuestionID = target.ID
		}
		replacement.SourceQuestionID = target.ID
		replacement.Source = sourceSnapshot(*target, "replacement", now)
		replacement.Origin = "replacement"
		replacement.Favorite = target.Favorite

		target.Archived = true
		target.ReplacedByID = replacement.ID
		target.UpdatedAt = now
		ws.Questions = append(ws.Questions, replacement)
		return nil
	})
	if err != nil {
		return ReplaceResult{}, err
	}
	return ReplaceResult{
		State:    stateFromWorkspace(ws),
		Question: replacement,
		Message:  "已换入同考点新变体，原题保留在变体历史中",
	}, nil
}

func (s *Service) buildQuestion(ws *Workspace, competency Competency, draft DraftQuestion, now time.Time, fingerprint string) Question {
	group := variantGroupID(ws.Job.ID, competency.ID, draft.AssessmentPoint)
	question := Question{
		ID:              newID("q"),
		JobID:           ws.Job.ID,
		JobVersion:      ws.Job.Version,
		CompetencyID:    competency.ID,
		CompetencyName:  competency.Name,
		Text:            draft.Text,
		FollowUps:       append([]string(nil), draft.FollowUps...),
		AssessmentPoint: draft.AssessmentPoint,
		VariantGroup:    group,
		VariantNo:       nextVariantNo(ws.Questions, group),
		Origin:          "generated",
		Fingerprint:     fingerprint,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	base := firstInGroup(ws.Questions, group)
	if base != nil {
		question.SourceQuestionID = base.ID
		question.Source = sourceSnapshot(*base, "same_point_variant", now)
		question.RootQuestionID = base.RootQuestionID
		if question.RootQuestionID == "" {
			question.RootQuestionID = base.ID
		}
	}
	return question
}

func stateFromWorkspace(ws Workspace) State {
	state := State{
		Job:                 ws.Job,
		CandidateExperience: ws.CandidateExperience,
		Questions:           make([]Question, 0, len(ws.Questions)),
	}
	for _, question := range ws.Questions {
		if !question.visible() {
			continue
		}
		state.Questions = append(state.Questions, question)
		state.Stats.Total++
		if question.Archived {
			state.Stats.Archived++
			continue
		}
		state.Stats.Active++
		if question.Stale {
			state.Stats.Stale++
		}
		if question.Favorite {
			state.Stats.Favorite++
		}
	}
	sort.SliceStable(state.Questions, func(i, j int) bool {
		if state.Questions[i].CreatedAt.Equal(state.Questions[j].CreatedAt) {
			return state.Questions[i].ID > state.Questions[j].ID
		}
		return state.Questions[i].CreatedAt.After(state.Questions[j].CreatedAt)
	})
	if state.Questions == nil {
		state.Questions = []Question{}
	}
	return state
}

func sameCompetencies(a, b []Competency) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].Description != b[i].Description {
			return false
		}
	}
	return true
}

func selectCompetencies(job Job, ids []string) []Competency {
	if len(ids) == 0 {
		return append([]Competency(nil), job.Competencies...)
	}
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[strings.TrimSpace(id)] = true
	}
	result := make([]Competency, 0, len(ids))
	for _, competency := range job.Competencies {
		if selected[competency.ID] {
			result = append(result, competency)
		}
	}
	return result
}

func questionsInCompetency(questions []Question, jobID, competencyID string, includeArchived bool) []Question {
	result := make([]Question, 0)
	for _, question := range questions {
		if question.Deleted || question.JobID != jobID || question.CompetencyID != competencyID {
			continue
		}
		if question.Archived && !includeArchived {
			continue
		}
		result = append(result, question)
	}
	return result
}

func hasFingerprint(questions []Question, fingerprint string) bool {
	for _, question := range questions {
		if !question.Deleted && question.Fingerprint == fingerprint {
			return true
		}
	}
	return false
}

func findQuestion(questions []Question, id string) *Question {
	for i := range questions {
		if questions[i].ID == id && !questions[i].Deleted {
			return &questions[i]
		}
	}
	return nil
}

func findCompetency(job Job, id string) (Competency, bool) {
	for _, competency := range job.Competencies {
		if competency.ID == id {
			return competency, true
		}
	}
	return Competency{}, false
}

func firstInGroup(questions []Question, group string) *Question {
	var first *Question
	for i := range questions {
		question := &questions[i]
		if question.Deleted || question.VariantGroup != group {
			continue
		}
		if first == nil || question.CreatedAt.Before(first.CreatedAt) ||
			(question.CreatedAt.Equal(first.CreatedAt) && question.ID < first.ID) {
			first = question
		}
	}
	return first
}

func nextVariantNo(questions []Question, group string) int {
	max := 0
	for _, question := range questions {
		if question.Deleted || question.VariantGroup != group {
			continue
		}
		if question.VariantNo > max {
			max = question.VariantNo
		}
	}
	return max + 1
}

func sourceSnapshot(question Question, relation string, now time.Time) *QuestionSource {
	return &QuestionSource{
		QuestionID: question.ID,
		Question:   question.Text,
		JobVersion: question.JobVersion,
		Competency: question.CompetencyID,
		Relation:   relation,
		CapturedAt: now.UTC().Format(time.RFC3339),
	}
}

func questionFingerprint(jobID string, version int, competencyID, text string) string {
	key := fmt.Sprintf("%s|%d|%s|%s", jobID, version, competencyID, normalizeForDedupe(text))
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func variantGroupID(jobID, competencyID, assessmentPoint string) string {
	key := jobID + "|" + competencyID + "|" + normalizeForDedupe(assessmentPoint)
	sum := sha256.Sum256([]byte(key))
	return "vg_" + hex.EncodeToString(sum[:8])
}

func normalizeForDedupe(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(value))
}

func newID(prefix string) string {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(raw)
}

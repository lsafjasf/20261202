package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Repository 负责加载/保存 Store，并保证并发安全。
type Repository struct {
	mu   sync.Mutex
	path string
	data Store
}

func OpenRepository(path string) (*Repository, error) {
	r := &Repository{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		r.data = seedStore()
		return r, r.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &r.data); err != nil {
		return nil, fmt.Errorf("解析数据文件失败: %w", err)
	}
	if r.data.Rules == nil {
		r.data.Rules = map[string]ScoringRule{}
	}
	return r, nil
}

func (r *Repository) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

func (r *Repository) snapshot() Store {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.data
}

func (r *Repository) findQuestionLocked(id string) *Question {
	for i := range r.data.Questions {
		if r.data.Questions[i].ID == id {
			return &r.data.Questions[i]
		}
	}
	return nil
}

func (r *Repository) findFeedbackLocked(id string) *Feedback {
	for i := range r.data.Feedbacks {
		if r.data.Feedbacks[i].ID == id {
			return &r.data.Feedbacks[i]
		}
	}
	return nil
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// AddSubmission 追加一次作答并评分；同一答案重复提交也会生成新记录。
func (r *Repository) AddSubmission(questionID, studentID, answer string) (Submission, Feedback, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	q := r.findQuestionLocked(questionID)
	if q == nil {
		return Submission{}, Feedback{}, errors.New("题目不存在")
	}
	rule, ok := r.data.Rules[questionID]
	if !ok {
		return Submission{}, Feedback{}, errors.New("评分规则缺失")
	}
	attempt := 1
	for _, s := range r.data.Submissions {
		if s.QuestionID == questionID && s.StudentID == studentID && s.Attempt >= attempt {
			attempt = s.Attempt + 1
		}
	}
	sub := Submission{
		ID:         newID("sub"),
		QuestionID: questionID,
		StudentID:  studentID,
		Answer:     answer,
		Attempt:    attempt,
		CreatedAt:  time.Now(),
	}
	fb := gradeAnswer(*q, rule, answer, sub.ID, false)
	sub.FeedbackID = fb.ID
	r.data.Submissions = append(r.data.Submissions, sub)
	r.data.Feedbacks = append(r.data.Feedbacks, fb)
	return sub, fb, r.saveLocked()
}

// RejudgeSubmission 用当前规则重判，结果写入 RejudgedFeedbackID，历史成绩保留。
func (r *Repository) RejudgeSubmission(submissionID string) (Feedback, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sub *Submission
	for i := range r.data.Submissions {
		if r.data.Submissions[i].ID == submissionID {
			sub = &r.data.Submissions[i]
			break
		}
	}
	if sub == nil {
		return Feedback{}, errors.New("作答记录不存在")
	}
	q := r.findQuestionLocked(sub.QuestionID)
	if q == nil {
		return Feedback{}, errors.New("题目不存在")
	}
	rule := r.data.Rules[sub.QuestionID]
	fb := gradeAnswer(*q, rule, sub.Answer, sub.ID, true)
	sub.RejudgedFeedbackID = fb.ID
	r.data.Feedbacks = append(r.data.Feedbacks, fb)
	return fb, r.saveLocked()
}

// UpdateRule 调整评分规则，版本号递增。
func (r *Repository) UpdateRule(questionID string, points []RulePoint) (ScoringRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.findQuestionLocked(questionID) == nil {
		return ScoringRule{}, errors.New("题目不存在")
	}
	if len(points) == 0 {
		return ScoringRule{}, errors.New("规则不能为空")
	}
	for _, p := range points {
		if p.Weight <= 0 {
			return ScoringRule{}, fmt.Errorf("要点 %s 权重必须为正数", p.KeyPointID)
		}
	}
	rule := ScoringRule{
		QuestionID: questionID,
		Version:    r.data.Rules[questionID].Version + 1,
		Points:     points,
		UpdatedAt:  time.Now(),
	}
	r.data.Rules[questionID] = rule
	return rule, r.saveLocked()
}

// SetHideAnswer 教师切换是否对学生隐藏参考答案。
func (r *Repository) SetHideAnswer(questionID string, hide bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	q := r.findQuestionLocked(questionID)
	if q == nil {
		return errors.New("题目不存在")
	}
	q.HideAnswer = hide
	return r.saveLocked()
}

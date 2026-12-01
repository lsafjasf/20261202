package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

type server struct {
	repo *Repository
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// questionView 学生视角的题目，隐藏答案时不返回参考答案。
type questionView struct {
	Question
	ReferenceAnswer string `json:"referenceAnswer"`
}

func (s *server) handleQuestions(w http.ResponseWriter, r *http.Request) {
	data := s.repo.snapshot()
	views := make([]questionView, 0, len(data.Questions))
	for _, q := range data.Questions {
		v := questionView{Question: q}
		if !q.HideAnswer {
			v.ReferenceAnswer = q.ReferenceAnswer
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, views)
}

type submitRequest struct {
	QuestionID string `json:"questionId"`
	StudentID  string `json:"studentId"`
	Answer     string `json:"answer"`
}

func (s *server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req submitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.StudentID = strings.TrimSpace(req.StudentID)
	req.Answer = strings.TrimSpace(req.Answer)
	if req.QuestionID == "" || req.StudentID == "" || req.Answer == "" {
		writeErr(w, http.StatusBadRequest, "题目、学号、答案均不能为空")
		return
	}
	sub, fb, err := s.repo.AddSubmission(req.QuestionID, req.StudentID, req.Answer)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"submission": sub, "feedback": fb})
}

// feedbackOf 返回作答对应的历史反馈与（可选的）重判反馈。
func (s *server) feedbacksFor(sub Submission) (Feedback, *Feedback) {
	data := s.repo.snapshot()
	var hist Feedback
	for _, f := range data.Feedbacks {
		if f.ID == sub.FeedbackID {
			hist = f
		}
	}
	var rej *Feedback
	if sub.RejudgedFeedbackID != "" {
		for _, f := range data.Feedbacks {
			if f.ID == sub.RejudgedFeedbackID {
				copy := f
				rej = &copy
			}
		}
	}
	return hist, rej
}

type submissionView struct {
	Submission
	History  Feedback  `json:"history"`  // 历史成绩（首次评分）
	Rejudged *Feedback `json:"rejudged"` // 规则调整后的重判结果
}

func (s *server) handleListSubmissions(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("studentId")
	questionID := r.URL.Query().Get("questionId")
	data := s.repo.snapshot()
	views := []submissionView{}
	for _, sub := range data.Submissions {
		if studentID != "" && sub.StudentID != studentID {
			continue
		}
		if questionID != "" && sub.QuestionID != questionID {
			continue
		}
		hist, rej := s.feedbacksFor(sub)
		views = append(views, submissionView{sub, hist, rej})
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *server) handleRejudge(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	fb, err := s.repo.RejudgeSubmission(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fb)
}

func (s *server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	data := s.repo.snapshot()
	rule, ok := data.Rules[r.PathValue("id")]
	if !ok {
		writeErr(w, http.StatusNotFound, "评分规则不存在")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

type updateRuleRequest struct {
	Points []RulePoint `json:"points"`
}

func (s *server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	var req updateRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	rule, err := s.repo.UpdateRule(r.PathValue("id"), req.Points)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

type visibilityRequest struct {
	HideAnswer bool `json:"hideAnswer"`
}

func (s *server) handleVisibility(w http.ResponseWriter, r *http.Request) {
	var req visibilityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.repo.SetHideAnswer(r.PathValue("id"), req.HideAnswer); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"hideAnswer": req.HideAnswer})
}

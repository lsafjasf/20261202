package store

import (
	"strings"

	"triage/internal/model"
)

type TeamView struct {
	model.Team
	Used      int `json:"used"`
	Available int `json:"available"`
}

// Teams 返回队列及其实时占用情况。
func (s *Store) Teams() []TeamView {
	s.mu.Lock()
	defer s.mu.Unlock()
	views := make([]TeamView, 0, len(s.data.Teams))
	for _, t := range s.data.Teams {
		used := s.usageLocked(t.ID)
		views = append(views, TeamView{
			Team:      cloneTeam(t),
			Used:      used,
			Available: t.Capacity - used,
		})
	}
	return views
}

type SearchFilter struct {
	Keyword string
	Status  string
	TeamID  string
}

// Search 支持按关键词（标题/内容/编号/负责人）与状态、队列过滤。
func (s *Store) Search(f SearchFilter) []model.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	kw := strings.ToLower(strings.TrimSpace(f.Keyword))
	out := make([]model.Request, 0, len(s.data.Requests))
	for _, r := range s.data.Requests {
		if f.Status != "" && r.Status != f.Status {
			continue
		}
		if f.TeamID != "" && r.TeamID != f.TeamID {
			continue
		}
		if kw != "" {
			parts := []string{r.ID, r.Title, r.Content, r.Owner, r.Submitter}
			for _, m := range r.Materials {
				parts = append(parts, m.Title, m.Content)
			}
			hay := strings.ToLower(strings.Join(parts, " "))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, cloneRequest(r))
	}
	return out
}

func (s *Store) Get(id string) (model.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.requestIndex(id)
	if idx < 0 {
		return model.Request{}, ErrNotFound
	}
	return cloneRequest(s.data.Requests[idx]), nil
}

// Submit 创建请求并由本地 mock 模型给出受理建议（不落队、不占容量）。
func (s *Store) Submit(title, content, submitter string) (model.Request, error) {
	title, content, submitter = norm(title), norm(content), norm(submitter)
	if title == "" || content == "" || submitter == "" {
		return model.Request{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := timeNow()
	r := model.Request{
		ID:        s.nextID("REQ"),
		Title:     title,
		Content:   content,
		Submitter: submitter,
		Status:    model.StatusSubmitted,
		Materials: []model.Material{},
		History:   []model.HistoryEntry{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	sug := s.classify(title, content, s.data.Teams)
	r.Suggested = &sug
	r.History = append(r.History, model.HistoryEntry{
		At: timeNow(), Action: "submit", Operator: submitter,
		Note: "提交问题，模型建议进入「" + s.teamName(sug.TeamID) + "」，置信度 " + confidenceText(sug.Confidence),
	})
	s.data.Requests = append(s.data.Requests, r)
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(r), nil
}

package store

import (
	"sort"
	"strconv"
	"strings"

	"feedback2card/internal/models"
)

// CardInput 是产品经理可编辑的需求卡字段。
type CardInput struct {
	ProblemDescription string          `json:"problem_description"`
	AffectedUsers      string          `json:"affected_users"`
	Evidence           []string        `json:"evidence"`
	ExpectedOutcome    string          `json:"expected_outcome"`
	Priority           string          `json:"priority"`
	Owner              string          `json:"owner"`
	PendingFields      map[string]bool `json:"pending_fields"`
	InPool             bool            `json:"in_pool"`
	Reason             string          `json:"reason"`
}

func (s *Store) findCardLocked(id string) *models.ReqCard {
	for i := range s.db.Cards {
		if s.db.Cards[i].ID == id {
			return &s.db.Cards[i]
		}
	}
	return nil
}

// CreateCard 为反馈创建需求卡，并写入版本 1（依据为该反馈的合并证据）。
func (s *Store) CreateCard(feedbackID string, in CardInput) (models.ReqCard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var fb *models.Feedback
	for i := range s.db.Feedbacks {
		if s.db.Feedbacks[i].ID == feedbackID {
			fb = &s.db.Feedbacks[i]
			break
		}
	}
	if fb == nil {
		return models.ReqCard{}, ErrNotFound
	}

	now := nowString()
	card := models.ReqCard{
		ID:                 newID("card"),
		FeedbackID:         feedbackID,
		ProblemDescription: in.ProblemDescription,
		AffectedUsers:      in.AffectedUsers,
		Evidence:           append([]string(nil), in.Evidence...),
		ExpectedOutcome:    in.ExpectedOutcome,
		Priority:           in.Priority,
		Owner:              in.Owner,
		PendingFields:      clonePending(in.PendingFields),
		InPool:             in.InPool,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	card.History = []models.CardVersion{{
		Version:       1,
		Reason:        "created",
		ChangedFields: []string{"problem_description", "affected_users", "evidence", "expected_outcome", "priority", "owner"},
		EvidenceBasis: evidenceBasis(*fb),
		Snapshot:      card.Snapshot(),
		CreatedAt:     now,
	}}

	s.db.Cards = append(s.db.Cards, card)
	fb.CardID = card.ID
	fb.Status = "converted"
	return card, s.persist()
}

// UpdateCard 编辑需求卡。优先级或负责人变化时，把旧版本写入 History；
// 其他字段变化只更新当前卡，不产生新版本。
func (s *Store) UpdateCard(id string, in CardInput) (models.ReqCard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	card := s.findCardLocked(id)
	if card == nil {
		return models.ReqCard{}, ErrNotFound
	}

	changed := []string{}
	if card.Priority != in.Priority {
		changed = append(changed, "priority")
	}
	if card.Owner != in.Owner {
		changed = append(changed, "owner")
	}

	if len(changed) > 0 {
		reason := in.Reason
		if reason == "" {
			reason = strings.Join(changed, "_and_") + "_change"
		}
		fb := s.findFeedbackLocked(card.FeedbackID)
		basis := ""
		if fb != nil {
			basis = evidenceBasis(*fb)
		}
		card.History = append(card.History, models.CardVersion{
			Version:       len(card.History) + 1,
			Reason:        reason,
			ChangedFields: changed,
			EvidenceBasis: basis,
			Snapshot:      card.Snapshot(),
			CreatedAt:     nowString(),
		})
	}

	card.ProblemDescription = in.ProblemDescription
	card.AffectedUsers = in.AffectedUsers
	card.Evidence = append([]string(nil), in.Evidence...)
	card.ExpectedOutcome = in.ExpectedOutcome
	card.Priority = in.Priority
	card.Owner = in.Owner
	card.PendingFields = clonePending(in.PendingFields)
	card.InPool = in.InPool
	card.UpdatedAt = nowString()

	return *card, s.persist()
}

func (s *Store) findFeedbackLocked(id string) *models.Feedback {
	for i := range s.db.Feedbacks {
		if s.db.Feedbacks[i].ID == id {
			return &s.db.Feedbacks[i]
		}
	}
	return nil
}

// GetCard 查询单张需求卡（含完整历史）。
func (s *Store) GetCard(id string) (models.ReqCard, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if card := s.findCardLocked(id); card != nil {
		return *card, nil
	}
	return models.ReqCard{}, ErrNotFound
}

// ListCards 返回需求卡列表；仅入池卡片可按 pool=true 过滤。
func (s *Store) ListCards(poolOnly bool) []models.ReqCard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.ReqCard, 0, len(s.db.Cards))
	for _, card := range s.db.Cards {
		if poolOnly && !card.InPool {
			continue
		}
		out = append(out, card)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func clonePending(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func evidenceBasis(fb models.Feedback) string {
	channels := make([]string, 0, len(fb.Evidence))
	for _, ev := range fb.Evidence {
		channels = append(channels, ev.Channel+"("+strconv.Itoa(ev.Count)+"次)")
	}
	return "反馈 " + fb.ID + "，累计提交 " + strconv.Itoa(fb.SubmissionCount) +
		" 次，覆盖渠道: " + strings.Join(channels, "、")
}

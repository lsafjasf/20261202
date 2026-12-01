package store

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"feedback2card/internal/models"
)

// IngestResult 描述一次反馈提交的处理结果。
type IngestResult struct {
	Feedback models.Feedback `json:"feedback"`
	Deduped  bool            `json:"deduped"`
	Merged   bool            `json:"merged"`
}

var spaceRe = regexp.MustCompile(`\s+`)

// Fingerprint 基于归一化后的反馈文本生成指纹，作为去重依据。
func Fingerprint(content string) string {
	normalized := strings.ToLower(strings.TrimSpace(spaceRe.ReplaceAllString(content, " ")))
	sum := sha256.Sum256([]byte(normalized))
	return "fp_" + hex.EncodeToString(sum[:16])
}

func mergeUserIDs(existing []string, ids ...string) []string {
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		seen := false
		for _, old := range existing {
			if old == id {
				seen = true
				break
			}
		}
		if !seen {
			existing = append(existing, id)
		}
	}
	return existing
}

// IngestFeedback 接收一条反馈提交；同指纹反馈去重，跨渠道重复上报时合并证据。
func (s *Store) IngestFeedback(content, channel, userID, excerpt string) (IngestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := nowString()
	fp := Fingerprint(content)
	result := IngestResult{}

	for i := range s.db.Feedbacks {
		fb := &s.db.Feedbacks[i]
		if fb.Fingerprint != fp {
			continue
		}
		result.Deduped = true
		fb.SubmissionCount++
		fb.LastAt = now
		fb.AffectedUserIDs = mergeUserIDs(fb.AffectedUserIDs, userID)

		for j := range fb.Evidence {
			ev := &fb.Evidence[j]
			if ev.Channel != channel {
				continue
			}
			ev.Count++
			ev.LastAt = now
			ev.UserIDs = mergeUserIDs(ev.UserIDs, userID)
			ev.Excerpt = excerpt
			result.Feedback = *fb
			return result, s.persist()
		}

		fb.Evidence = append(fb.Evidence, models.Evidence{
			Channel: channel,
			Excerpt: excerpt,
			UserIDs: mergeUserIDs(nil, userID),
			Count:   1,
			FirstAt: now,
			LastAt:  now,
		})
		result.Merged = true
		result.Feedback = *fb
		return result, s.persist()
	}

	fb := models.Feedback{
		ID:              newID("fb"),
		Fingerprint:     fp,
		Content:         strings.TrimSpace(content),
		PrimaryChannel:  channel,
		Status:          "new",
		SubmissionCount: 1,
		AffectedUserIDs: mergeUserIDs(nil, userID),
		Evidence: []models.Evidence{{
			Channel: channel,
			Excerpt: excerpt,
			UserIDs: mergeUserIDs(nil, userID),
			Count:   1,
			FirstAt: now,
			LastAt:  now,
		}},
		FirstAt: now,
		LastAt:  now,
	}
	s.db.Feedbacks = append(s.db.Feedbacks, fb)
	result.Feedback = fb
	return result, s.persist()
}

// ListFeedbacks 返回全部反馈（按最近活跃时间倒序由调用方排序亦可，这里保持存储顺序）。
func (s *Store) ListFeedbacks() []models.Feedback {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.Feedback, len(s.db.Feedbacks))
	copy(out, s.db.Feedbacks)
	return out
}

// GetFeedback 按 ID 查询反馈。
func (s *Store) GetFeedback(id string) (models.Feedback, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, fb := range s.db.Feedbacks {
		if fb.ID == id {
			return fb, nil
		}
	}
	return models.Feedback{}, ErrNotFound
}

// UpdateFeedbackStatus 修改反馈状态。
func (s *Store) UpdateFeedbackStatus(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.db.Feedbacks {
		if s.db.Feedbacks[i].ID != id {
			continue
		}
		s.db.Feedbacks[i].Status = status
		return s.persist()
	}
	return ErrNotFound
}

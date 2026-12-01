package store

import (
	"fmt"

	"triage/internal/model"
)

// 目标队列剩余容量，移动时排除请求自身，避免把自己算成超员。
func (s *Store) availableForLocked(teamID, excludeID string) int {
	t, ok := s.team(teamID)
	if !ok {
		return -1
	}
	used := 0
	for _, r := range s.data.Requests {
		if r.ID == excludeID || !model.OccupiesQueue(r.Status) || r.TeamID != teamID {
			continue
		}
		used++
	}
	return t.Capacity - used
}

func (s *Store) AcquireLock(id, operator string) (model.Request, error) {
	operator = norm(operator)
	if operator == "" {
		return model.Request{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.requestIndex(id)
	if idx < 0 {
		return model.Request{}, ErrNotFound
	}
	r := &s.data.Requests[idx]
	if err := s.ensureLockLocked(r, operator); err != nil {
		return model.Request{}, err
	}
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(*r), nil
}

func (s *Store) ReleaseLock(id, operator string) (model.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.requestIndex(id)
	if idx < 0 {
		return model.Request{}, ErrNotFound
	}
	r := &s.data.Requests[idx]
	if r.Lock.Valid(timeNow()) && r.Lock.Holder != norm(operator) {
		return model.Request{}, ErrLocked
	}
	r.Lock = nil
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(*r), nil
}

// Confirm 第一次确认按模型建议入队（原子占用容量），第二次确认转为已确认。
func (s *Store) Confirm(id, operator string) (model.Request, error) {
	operator = norm(operator)
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.requestIndex(id)
	if idx < 0 {
		return model.Request{}, ErrNotFound
	}
	r := &s.data.Requests[idx]
	if err := s.ensureLockLocked(r, operator); err != nil {
		return model.Request{}, err
	}

	switch r.Status {
	case model.StatusSubmitted:
		if r.Suggested == nil {
			return model.Request{}, fmt.Errorf("%w：缺少分流建议", ErrInvalidStatus)
		}
		target := r.Suggested.TeamID
		if _, ok := s.team(target); !ok {
			return model.Request{}, fmt.Errorf("%w：建议队列不存在", ErrInvalidInput)
		}
		if s.availableForLocked(target, r.ID) <= 0 {
			return model.Request{}, fmt.Errorf("%w：%s", ErrQueueFull, s.teamName(target))
		}
		r.TeamID = target
		if r.Owner == "" {
			r.Owner = r.Suggested.Owner
		}
		r.Status = model.StatusTriaged
		s.appendHistory(r, model.HistoryEntry{
			Action: "triage", Operator: operator, ToTeam: target, ToOwner: r.Owner,
			Note: "确认模型建议，进入「" + s.teamName(target) + "」并占用队列容量",
		})
	case model.StatusTriaged:
		r.Status = model.StatusConfirmed
		s.appendHistory(r, model.HistoryEntry{
			Action: "confirm", Operator: operator, ToTeam: r.TeamID, ToOwner: r.Owner,
			Note: "负责人确认受理",
		})
	default:
		return model.Request{}, fmt.Errorf("%w：当前状态为 %s", ErrInvalidStatus, r.Status)
	}
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(*r), nil
}

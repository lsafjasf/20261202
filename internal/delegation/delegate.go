package delegation

import (
	"fmt"
	"strings"
)

func (s *Service) Delegate(taskID string, req DelegateRequest) (DelegationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	taskIndex := s.taskIndexLocked(taskID)
	if taskIndex < 0 {
		return DelegationResult{}, ErrTaskNotFound
	}
	actor, err := s.managerLocked(req.ActorID)
	if err != nil {
		return DelegationResult{}, err
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "accept" && action != "reassign" && action != "cancel" {
		return DelegationResult{}, ErrInvalidAction
	}

	task := s.state.Tasks[taskIndex]
	if task.Version != req.ExpectedTaskVersion {
		return DelegationResult{}, s.recordConflictLocked(
			"TASK_VERSION_CHANGED",
			fmt.Sprintf("任务已被其他操作者更新（当前 v%d），请按最新状态重新处理", task.Version),
			cloneTask(task), nil, cloneSuggestion(s.suggestionLocked(taskIndex)),
		)
	}
	if s.state.Revision != req.ExpectedStateRevision {
		return DelegationResult{}, s.recordConflictLocked(
			"STATE_CHANGED",
			"成员职责或负载刚刚发生变化，系统已按最新状态重新评估接手人",
			cloneTask(task), nil, cloneSuggestion(s.suggestionLocked(taskIndex)),
		)
	}
	if task.Status != "pending" {
		return DelegationResult{}, s.recordConflictLocked(
			"TASK_ALREADY_HANDLED",
			"该任务已完成委派或取消，不能重复处理",
			cloneTask(task), nil, nil,
		)
	}

	now := s.stamp()
	record := Delegation{
		ID:                 s.newIDLocked("del"),
		TaskID:             task.ID,
		TaskCode:           task.Code,
		TaskTitle:          task.Title,
		Action:             action,
		ActorID:            actor.ID,
		ActorName:          actor.Name,
		ActorTitle:         actor.Title,
		TaskVersionBefore:  task.Version,
		StateRevisionAfter: s.state.Revision + 1,
		CreatedAt:          now,
		Status:             "active",
		Note:               strings.TrimSpace(req.Note),
	}
	if ownerIndex := s.memberIndexLocked(task.OwnerID); ownerIndex >= 0 {
		record.FromOwnerID = s.state.Members[ownerIndex].ID
		record.FromOwnerName = s.state.Members[ownerIndex].Name
	}

	var updatedMember *Member
	switch action {
	case "cancel":
		task.Status = "cancelled"
		if ownerIndex := s.memberIndexLocked(task.OwnerID); ownerIndex >= 0 && s.state.Members[ownerIndex].ActiveTasks > 0 {
			s.state.Members[ownerIndex].ActiveTasks--
			updatedMember = cloneMember(s.state.Members[ownerIndex])
		}
	case "accept", "reassign":
		suggestion := s.suggestionLocked(taskIndex)
		candidate, ok := findCandidate(suggestion.Candidates, req.CandidateID)
		if !ok {
			return DelegationResult{}, s.recordConflictLocked(
				"CANDIDATE_CHANGED",
				"所选接手人已不再符合最新职责或负载条件，请查看重新评估结果",
				cloneTask(task), nil, cloneSuggestion(suggestion),
			)
		}
		if action == "accept" && candidate.Rank != 1 {
			return DelegationResult{}, s.recordConflictLocked(
				"CANDIDATE_CHANGED",
				"首选建议已经变化，请重新确认最佳接手人",
				cloneTask(task), nil, cloneSuggestion(suggestion),
			)
		}
		targetIndex := s.memberIndexLocked(candidate.MemberID)
		if targetIndex < 0 || s.state.Members[targetIndex].Status != "active" {
			return DelegationResult{}, s.recordConflictLocked(
				"CANDIDATE_CHANGED",
				"所选接手人当前不可用，请查看重新评估结果",
				cloneTask(task), nil, cloneSuggestion(suggestion),
			)
		}
		if sourceIndex := s.memberIndexLocked(task.OwnerID); sourceIndex >= 0 && s.state.Members[sourceIndex].ActiveTasks > 0 {
			s.state.Members[sourceIndex].ActiveTasks--
		}
		s.state.Members[targetIndex].ActiveTasks++
		s.state.Members[targetIndex].RecentTasks++
		task.OwnerID = candidate.MemberID
		task.Status = "delegated"
		record.ToOwnerID = candidate.MemberID
		record.ToOwnerName = candidate.Name
		updatedMember = cloneMember(s.state.Members[targetIndex])
	}

	task.Version++
	task.UpdatedAt = now
	s.state.Tasks[taskIndex] = task
	s.state.Revision++
	record.TaskVersionAfter = task.Version
	record.StateRevisionAfter = s.state.Revision
	s.state.Delegations = append(s.state.Delegations, record)

	summary := fmt.Sprintf("将 %s 委派给 %s", task.Code, record.ToOwnerName)
	switch action {
	case "cancel":
		summary = fmt.Sprintf("取消了任务 %s", task.Code)
	case "reassign":
		summary = fmt.Sprintf("将 %s 改派给 %s", task.Code, record.ToOwnerName)
	}
	s.appendEventLocked("delegation", task.ID, record.ToOwnerID, actor.Name, summary)
	if err := s.saveLocked(); err != nil {
		return DelegationResult{}, err
	}
	return DelegationResult{
		Delegation:    record,
		Task:          cloneTaskValue(task),
		StateRevision: s.state.Revision,
		Member:        updatedMember,
	}, nil
}

func findCandidate(candidates []Candidate, id string) (Candidate, bool) {
	for _, candidate := range candidates {
		if candidate.MemberID == id {
			return candidate, true
		}
	}
	return Candidate{}, false
}

func (s *Service) appendEventLocked(kind, taskID, memberID, actor, summary string) {
	s.state.Events = append(s.state.Events, Event{
		ID:        s.newIDLocked("evt"),
		Kind:      kind,
		TaskID:    taskID,
		MemberID:  memberID,
		ActorName: actor,
		Summary:   summary,
		Revision:  s.state.Revision,
		CreatedAt: s.stamp(),
	})
}

func (s *Service) newIDLocked(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, s.now().UnixNano(), s.state.Revision)
}

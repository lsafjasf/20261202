package delegation

import (
	"fmt"
	"strings"
)

func (s *Service) Undo(recordID string, req UndoRequest) (DelegationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	actor, err := s.managerLocked(req.ActorID)
	if err != nil {
		return DelegationResult{}, err
	}
	recordIndex := -1
	for i := range s.state.Delegations {
		if s.state.Delegations[i].ID == recordID {
			recordIndex = i
			break
		}
	}
	if recordIndex < 0 {
		return DelegationResult{}, ErrRecordNotFound
	}
	original := s.state.Delegations[recordIndex]
	if original.Status != "active" || original.Action == "undo" {
		return DelegationResult{}, &ConflictError{
			Code:    "RECORD_NOT_UNDOABLE",
			Message: "这条记录已经撤销或不可再次撤销",
		}
	}
	taskIndex := s.taskIndexLocked(original.TaskID)
	if taskIndex < 0 {
		return DelegationResult{}, ErrTaskNotFound
	}
	task := s.state.Tasks[taskIndex]
	if task.Version != original.TaskVersionAfter {
		return DelegationResult{}, s.recordConflictLocked(
			"TASK_VERSION_CHANGED",
			"任务在此次委派后又被更新，无法安全撤销，请按最新状态重新处理",
			cloneTask(task), nil, cloneSuggestion(s.suggestionLocked(taskIndex)),
		)
	}

	now := s.stamp()
	fromOwnerID := task.OwnerID
	fromOwnerName := ""
	if fromIndex := s.memberIndexLocked(fromOwnerID); fromIndex >= 0 {
		fromOwnerName = s.state.Members[fromIndex].Name
	}

	var updatedMember *Member
	switch original.Action {
	case "accept", "reassign":
		if targetIndex := s.memberIndexLocked(original.ToOwnerID); targetIndex >= 0 {
			if s.state.Members[targetIndex].ActiveTasks > 0 {
				s.state.Members[targetIndex].ActiveTasks--
			}
			if s.state.Members[targetIndex].RecentTasks > 0 {
				s.state.Members[targetIndex].RecentTasks--
			}
		}
		if sourceIndex := s.memberIndexLocked(original.FromOwnerID); sourceIndex >= 0 {
			s.state.Members[sourceIndex].ActiveTasks++
			updatedMember = cloneMember(s.state.Members[sourceIndex])
		}
		task.OwnerID = original.FromOwnerID
		task.Status = "pending"
	case "cancel":
		if sourceIndex := s.memberIndexLocked(original.FromOwnerID); sourceIndex >= 0 {
			s.state.Members[sourceIndex].ActiveTasks++
			updatedMember = cloneMember(s.state.Members[sourceIndex])
		}
		task.OwnerID = original.FromOwnerID
		task.Status = "pending"
	default:
		return DelegationResult{}, &ConflictError{
			Code:    "RECORD_NOT_UNDOABLE",
			Message: "该记录类型不支持撤销",
		}
	}

	task.Version++
	task.UpdatedAt = now
	s.state.Tasks[taskIndex] = task
	s.state.Revision++

	s.state.Delegations[recordIndex].Status = "undone"
	s.state.Delegations[recordIndex].UndoneByID = actor.ID
	s.state.Delegations[recordIndex].UndoneByName = actor.Name
	s.state.Delegations[recordIndex].UndoneAt = now

	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = fmt.Sprintf("撤销 %s", original.ID)
	}
	undoRecord := Delegation{
		ID:                 s.newIDLocked("del"),
		TaskID:             task.ID,
		TaskCode:           task.Code,
		TaskTitle:          task.Title,
		Action:             "undo",
		ActorID:            actor.ID,
		ActorName:          actor.Name,
		ActorTitle:         actor.Title,
		FromOwnerID:        fromOwnerID,
		FromOwnerName:      fromOwnerName,
		ToOwnerID:          task.OwnerID,
		ToOwnerName:        ownerNameLocked(s, task.OwnerID),
		Note:               note,
		TaskVersionBefore:  original.TaskVersionAfter,
		TaskVersionAfter:   task.Version,
		StateRevisionAfter: s.state.Revision,
		CreatedAt:          now,
		Status:             "recorded",
		UndoOf:             original.ID,
	}
	s.state.Delegations = append(s.state.Delegations, undoRecord)
	s.appendEventLocked(
		"undo", task.ID, task.OwnerID, actor.Name,
		fmt.Sprintf("撤销 %s 的委派，任务恢复给 %s", original.TaskCode, undoRecord.ToOwnerName),
	)
	if err := s.saveLocked(); err != nil {
		return DelegationResult{}, err
	}
	return DelegationResult{
		Delegation:    undoRecord,
		Task:          cloneTaskValue(task),
		StateRevision: s.state.Revision,
		Member:        updatedMember,
	}, nil
}

func ownerNameLocked(s *Service, id string) string {
	if index := s.memberIndexLocked(id); index >= 0 {
		return s.state.Members[index].Name
	}
	return ""
}

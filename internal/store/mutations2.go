package store

import (
	"fmt"

	"triage/internal/model"
)

// Reassign 手动改派：原子校验目标队列容量并移动，保留完整改派历史。
func (s *Store) Reassign(id, operator, targetTeam, owner, note string) (model.Request, error) {
	operator, targetTeam, owner, note = norm(operator), norm(targetTeam), norm(owner), norm(note)
	if operator == "" || targetTeam == "" {
		return model.Request{}, ErrInvalidInput
	}
	if _, ok := s.team(targetTeam); !ok {
		return model.Request{}, fmt.Errorf("%w：目标队列不存在", ErrInvalidInput)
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
	if r.Status != model.StatusTriaged && r.Status != model.StatusConfirmed {
		return model.Request{}, fmt.Errorf("%w：仅已分流请求可改派", ErrInvalidStatus)
	}
	fromTeam, fromOwner := r.TeamID, r.Owner
	if fromTeam != targetTeam && s.availableForLocked(targetTeam, r.ID) <= 0 {
		return model.Request{}, fmt.Errorf("%w：%s", ErrQueueFull, s.teamName(targetTeam))
	}
	r.TeamID = targetTeam
	if owner != "" {
		r.Owner = owner
	}
	s.appendHistory(r, model.HistoryEntry{
		Action: "reassign", Operator: operator,
		FromTeam: fromTeam, ToTeam: targetTeam,
		FromOwner: fromOwner, ToOwner: r.Owner,
		Note: note,
	})
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(*r), nil
}

// Supplement 追加材料并重新跑 mock 模型；分类变化时原子迁移队列，
// 原负责人与全部补充材料始终保留，改派轨迹写入历史。
func (s *Store) Supplement(id, operator, title, content string) (model.Request, model.Suggestion, error) {
	operator, title, content = norm(operator), norm(title), norm(content)
	if operator == "" || title == "" || content == "" {
		return model.Request{}, model.Suggestion{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.requestIndex(id)
	if idx < 0 {
		return model.Request{}, model.Suggestion{}, ErrNotFound
	}
	r := &s.data.Requests[idx]
	if err := s.ensureLockLocked(r, operator); err != nil {
		return model.Request{}, model.Suggestion{}, err
	}

	mat := model.Material{
		ID: s.nextID("MAT"), Title: title, Content: content,
		AddedBy: operator, AddedAt: timeNow(),
	}
	r.Materials = append(r.Materials, mat)
	s.appendHistory(r, model.HistoryEntry{
		Action: "supplement", Operator: operator,
		Note: "补充材料：" + title,
	})

	prevTeam := r.TeamID
	prevOwner := r.Owner
	sug := s.classify(r.Title, r.Content+"\n[补充]\n"+materialText(r.Materials), s.data.Teams)
	r.Suggested = &sug

	if r.Status == model.StatusSubmitted {
		// 尚未入队，仅更新建议，不占容量。
	} else if sug.TeamID != prevTeam {
		if s.availableForLocked(sug.TeamID, r.ID) <= 0 {
			// 容量不足：保留原队列与原负责人，材料不丢，记录未迁移原因。
			s.appendHistory(r, model.HistoryEntry{
				Action: "reclassify_blocked", Operator: operator,
				FromTeam: prevTeam, ToTeam: sug.TeamID,
				FromOwner: prevOwner, ToOwner: prevOwner,
				Reason: "目标队列「" + s.teamName(sug.TeamID) + "」容量不足，保留原负责人与队列",
			})
		} else {
			r.TeamID = sug.TeamID
			s.appendHistory(r, model.HistoryEntry{
				Action: "reclassify", Operator: operator,
				FromTeam: prevTeam, ToTeam: sug.TeamID,
				FromOwner: prevOwner, ToOwner: prevOwner,
				Reason: "补充信息导致分类变化，保留原负责人 " + prevOwner,
			})
		}
	}
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, model.Suggestion{}, err
	}
	return cloneRequest(*r), sug, nil
}

func materialText(ms []model.Material) string {
	out := ""
	for _, m := range ms {
		out += "\n" + m.Title + " " + m.Content
	}
	return out
}

// Rollback 回退最近一次入队/改派/重分类：原子归还容量，
// 原负责人与所有补充材料均保留，仅调整队列归属。
func (s *Store) Rollback(id, operator, note string) (model.Request, error) {
	operator, note = norm(operator), norm(note)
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
	if r.Status != model.StatusTriaged && r.Status != model.StatusConfirmed {
		return model.Request{}, fmt.Errorf("%w：仅已分流请求可回退", ErrInvalidStatus)
	}

	targetIdx := -1
	for i := len(r.History) - 1; i >= 0 && targetIdx < 0; i-- {
		switch r.History[i].Action {
		case "triage", "reassign", "reclassify":
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return model.Request{}, fmt.Errorf("%w：没有可回退的分流记录", ErrInvalidStatus)
	}
	entry := r.History[targetIdx]
	fromTeam := entry.FromTeam
	currentTeam, currentOwner := r.TeamID, r.Owner

	if fromTeam == "" {
		// 回退到首次入队之前：离开队列但保留负责人与材料。
		r.TeamID = ""
		r.Status = model.StatusSubmitted
	} else {
		if _, ok := s.team(fromTeam); !ok {
			return model.Request{}, fmt.Errorf("%w：历史队列已不存在", ErrInvalidInput)
		}
		if fromTeam != currentTeam && s.availableForLocked(fromTeam, r.ID) <= 0 {
			return model.Request{}, fmt.Errorf("%w：回退目标队列 %s 已满", ErrQueueFull, s.teamName(fromTeam))
		}
		r.TeamID = fromTeam
		r.Status = model.StatusTriaged
	}
	// 关键不变量：负责人与材料原样保留，仅恢复队列归属。
	r.Owner = currentOwner

	s.appendHistory(r, model.HistoryEntry{
		Action: "rollback", Operator: operator,
		FromTeam: currentTeam, ToTeam: fromTeam,
		FromOwner: currentOwner, ToOwner: currentOwner,
		Reason: note,
	})
	r.UpdatedAt = timeNow()
	if err := s.persistLocked(); err != nil {
		return model.Request{}, err
	}
	return cloneRequest(*r), nil
}

// SetCapacity 调整队列容量，容量占用统计始终实时原子计算。
func (s *Store) SetCapacity(teamID, operator string, capacity int) (model.Team, error) {
	teamID, operator = norm(teamID), norm(operator)
	if capacity < 0 {
		return model.Team{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Teams {
		if s.data.Teams[i].ID != teamID {
			continue
		}
		s.data.Teams[i].Capacity = capacity
		if err := s.persistLocked(); err != nil {
			return model.Team{}, err
		}
		return cloneTeam(s.data.Teams[i]), nil
	}
	return model.Team{}, ErrNotFound
}

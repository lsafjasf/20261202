package delegation

import (
	"fmt"
	"strings"
)

func (s *Service) UpdateMemberRole(memberID string, req MemberRoleRequest) (Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	actor, err := s.managerLocked(req.ActorID)
	if err != nil {
		return Member{}, err
	}
	index := s.memberIndexLocked(memberID)
	if index < 0 {
		return Member{}, ErrMemberNotFound
	}
	member := s.state.Members[index]
	if member.Version != req.ExpectedMemberVersion {
		return Member{}, s.recordConflictLocked(
			"MEMBER_VERSION_CHANGED",
			fmt.Sprintf("%s 的职责已被其他操作者更新（当前 v%d）", member.Name, member.Version),
			nil, cloneMember(member), nil,
		)
	}
	roles := make([]string, 0, len(req.Responsibilities))
	for _, role := range req.Responsibilities {
		role = strings.TrimSpace(role)
		if role != "" {
			roles = append(roles, role)
		}
	}
	if len(roles) == 0 {
		return Member{}, fmt.Errorf("member must have at least one responsibility")
	}

	oldRoles := member.Responsibilities
	member.Responsibilities = roles
	member.Version++
	s.state.Members[index] = member
	s.state.Revision++
	s.appendEventLocked(
		"role_updated", "", member.ID, actor.Name,
		fmt.Sprintf(
			"更新 %s 的职责：%s → %s",
			member.Name, strings.Join(oldRoles, "、"), strings.Join(roles, "、"),
		),
	)
	if err := s.saveLocked(); err != nil {
		return Member{}, err
	}
	return cloneMemberValue(member), nil
}

func (s *Service) UpdateMemberLoad(memberID string, req MemberLoadRequest) (Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	actor, err := s.managerLocked(req.ActorID)
	if err != nil {
		return Member{}, err
	}
	index := s.memberIndexLocked(memberID)
	if index < 0 {
		return Member{}, ErrMemberNotFound
	}
	member := s.state.Members[index]
	if member.Version != req.ExpectedMemberVersion {
		return Member{}, s.recordConflictLocked(
			"MEMBER_VERSION_CHANGED",
			fmt.Sprintf("%s 的负载已被其他操作者更新（当前 v%d）", member.Name, member.Version),
			nil, cloneMember(member), nil,
		)
	}
	if req.RecentTasks < 0 || req.ActiveTasks < 0 {
		return Member{}, fmt.Errorf("load values cannot be negative")
	}

	oldRecent, oldActive := member.RecentTasks, member.ActiveTasks
	member.RecentTasks = req.RecentTasks
	member.ActiveTasks = req.ActiveTasks
	member.Version++
	s.state.Members[index] = member
	s.state.Revision++
	s.appendEventLocked(
		"load_updated", "", member.ID, actor.Name,
		fmt.Sprintf(
			"更新 %s 的负载：近 14 天 %d→%d 单，当前 %d/%d→%d/%d",
			member.Name, oldRecent, member.RecentTasks,
			oldActive, member.Capacity, member.ActiveTasks, member.Capacity,
		),
	)
	if err := s.saveLocked(); err != nil {
		return Member{}, err
	}
	return cloneMemberValue(member), nil
}

func cloneMemberValue(member Member) Member {
	clone := member
	clone.Responsibilities = append([]string(nil), member.Responsibilities...)
	clone.Skills = append([]string(nil), member.Skills...)
	return clone
}

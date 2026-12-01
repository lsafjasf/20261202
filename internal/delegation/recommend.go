package delegation

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func (s *Service) Suggestion(taskID string) (Suggestion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.taskIndexLocked(taskID)
	if index < 0 {
		return Suggestion{}, ErrTaskNotFound
	}
	if s.state.Tasks[index].Status != "pending" {
		message := fmt.Sprintf("任务 %s 已完成委派或取消，不能重复处理", s.state.Tasks[index].Code)
		return Suggestion{}, &ConflictError{
			Code:    "TASK_ALREADY_HANDLED",
			Message: message,
			Task:    cloneTask(s.state.Tasks[index]),
		}
	}
	return s.suggestionLocked(index), nil
}

func (s *Service) suggestionLocked(taskIndex int) Suggestion {
	task := s.state.Tasks[taskIndex]
	teamAvgRecent := 0
	activeMembers := 0
	for _, member := range s.state.Members {
		if member.Status == "active" {
			teamAvgRecent += member.RecentTasks
			activeMembers++
		}
	}
	if activeMembers > 0 {
		teamAvgRecent = int(math.Round(float64(teamAvgRecent) / float64(activeMembers)))
	}

	candidates := make([]Candidate, 0, len(s.state.Members))
	for _, member := range s.state.Members {
		if member.ID == task.OwnerID || member.Status != "active" {
			continue
		}
		matchedRoles := intersect(member.Responsibilities, []string{task.RequiredRole})
		matchedSkills := intersect(member.Skills, task.Skills)
		roleMatch := len(matchedRoles) > 0
		if !roleMatch && len(matchedSkills) == 0 {
			continue
		}

		skillCoverage := 0
		if len(task.Skills) > 0 {
			skillCoverage = int(math.Round(float64(len(matchedSkills)) / float64(len(task.Skills)) * 100))
		}
		openSlots := member.Capacity - member.ActiveTasks
		if openSlots <= 0 {
			continue
		}

		score := 0.0
		if roleMatch {
			score += 45
		}
		score += float64(skillCoverage) * 0.25
		recentScore := clamp(1.0-float64(member.RecentTasks)/12.0, 0, 1)
		score += recentScore * 20
		loadScore := clamp(float64(openSlots)/float64(member.Capacity), 0, 1)
		score += loadScore * 10

		reasons := make([]string, 0, 4)
		if roleMatch {
			reasons = append(reasons, fmt.Sprintf("职责匹配：承担「%s」", task.RequiredRole))
		} else {
			reasons = append(reasons, "跨职责补位：技能与任务直接相关")
		}
		if len(matchedSkills) > 0 {
			reasons = append(reasons, fmt.Sprintf(
				"技能覆盖 %d/%d：%s",
				len(matchedSkills), len(task.Skills), strings.Join(matchedSkills, "、"),
			))
		}
		recentReason := fmt.Sprintf("近 14 天 %d 单", member.RecentTasks)
		if member.RecentTasks <= teamAvgRecent {
			recentReason += fmt.Sprintf("，不高于团队均值 %d", teamAvgRecent)
		} else {
			recentReason += fmt.Sprintf("，团队均值 %d", teamAvgRecent)
		}
		reasons = append(reasons, recentReason)
		reasons = append(reasons, fmt.Sprintf(
			"当前负载 %d/%d，仍有 %d 个任务余量",
			member.ActiveTasks, member.Capacity, openSlots,
		))

		candidates = append(candidates, Candidate{
			MemberID:                member.ID,
			Name:                    member.Name,
			Initials:                member.Initials,
			Title:                   member.Title,
			Department:              member.Department,
			Color:                   member.Color,
			Score:                   int(math.Round(clamp(score, 0, 100))),
			RoleMatch:               roleMatch,
			MatchedResponsibilities: matchedRoles,
			MatchedSkills:           matchedSkills,
			SkillCoverage:           skillCoverage,
			ActiveTasks:             member.ActiveTasks,
			Capacity:                member.Capacity,
			RecentTasks:             member.RecentTasks,
			Reasons:                 reasons,
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.RecentTasks != b.RecentTasks {
			return a.RecentTasks < b.RecentTasks
		}
		return a.ActiveTasks < b.ActiveTasks
	})
	if len(candidates) > 4 {
		candidates = candidates[:4]
	}
	for i := range candidates {
		candidates[i].Rank = i + 1
	}

	return Suggestion{
		Task:          cloneTaskValue(task),
		StateRevision: s.state.Revision,
		GeneratedAt:   s.stamp(),
		Candidates:    candidates,
		Model:         modelName,
	}
}

func cloneTaskValue(task Task) Task {
	copyTask := task
	copyTask.Skills = append([]string(nil), task.Skills...)
	return copyTask
}

func intersect(left, right []string) []string {
	result := make([]string, 0, len(left))
	for _, l := range left {
		for _, r := range right {
			if strings.EqualFold(l, r) {
				result = append(result, l)
				break
			}
		}
	}
	return result
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

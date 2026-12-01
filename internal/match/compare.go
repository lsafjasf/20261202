package match

import "matchapp/internal/store"

// BuildComparisons 按时间顺序为相邻快照生成旧/新评分对比。
func BuildComparisons(snaps []store.MatchSnapshot) []store.ScoreComparison {
	if len(snaps) < 2 {
		return nil
	}
	out := make([]store.ScoreComparison, 0, len(snaps)-1)
	for i := 1; i < len(snaps); i++ {
		old, cur := snaps[i-1], snaps[i]
		out = append(out, store.ScoreComparison{
			OldSnapshotID: old.ID,
			NewSnapshotID: cur.ID,
			Reason:        cur.Reason,
			JobVersion:    cur.JobVersion,
			OldScore:      old.AdjustedScore,
			NewScore:      cur.AdjustedScore,
			Delta:         round1(cur.AdjustedScore - old.AdjustedScore),
			SkillScores:   skillScores(old, cur),
		})
	}
	return out
}

func skillScores(old, cur store.MatchSnapshot) []store.SkillScoreView {
	oldA := map[string]store.SkillAssessment{}
	for _, a := range old.Assessments {
		oldA[a.Skill] = a
	}
	var out []store.SkillScoreView
	for _, a := range cur.Assessments {
		view := store.SkillScoreView{
			Skill:     a.Skill,
			NewScore:  round1(float64(a.Weight) * a.Confidence),
			NewStatus: a.Status,
			OldStatus: "new",
		}
		if prev, ok := oldA[a.Skill]; ok {
			view.OldScore = round1(float64(prev.Weight) * prev.Confidence)
			view.OldStatus = prev.Status
		}
		view.Delta = round1(view.NewScore - view.OldScore)
		out = append(out, view)
	}
	return out
}

// Latest 返回最后一个快照，无线程快照时返回 nil。
func Latest(snaps []store.MatchSnapshot) *store.MatchSnapshot {
	if len(snaps) == 0 {
		return nil
	}
	return &snaps[len(snaps)-1]
}

// Package seed builds the local mock demo dataset: three ISO weeks of focus
// records with synonym interruption wordings, two evolving tasks with
// versions, and two saved weekly reviews (the older one scored under rule
// v1 so the rule-change comparability flag is visible immediately).
package seed

import (
	"focusreview/internal/analyze"
	"focusreview/internal/domain"
	"focusreview/internal/scoring"
	"focusreview/internal/weekly"
)

const (
	tFocus  = "t_focus_review"
	tReport = "t_quarterly_report"
	tRead   = "t_go_reading"
)

type rawSession struct {
	id, date, taskID, taskName, version string
	planned, actual                     int
	interruptions                       []domain.Interruption
	createdAt                           string
	rule                                scoring.Rule
}

func buildSessions() []domain.FocusSession {
	v1 := scoring.Rule{}
	if r, ok := scoring.ByVersion("v1"); ok {
		v1 = r
	}
	v2 := scoring.Current()

	rows := []rawSession{
		// 2026-W47 (Nov 16-22): scored under rule v1 (strict).
		{id: "FS-0001", date: "2026-11-16", taskID: tFocus, taskName: "个人专注复盘页", version: "v1", planned: 90, actual: 65,
			interruptions: []domain.Interruption{{RawReason: "手机通知", Count: 2}, {RawReason: "同事打断", Count: 1}},
			createdAt:     "2026-11-16T21:10:00+08:00", rule: v1},
		{id: "FS-0002", date: "2026-11-17", taskID: tFocus, taskName: "个人专注复盘页", version: "v1", planned: 120, actual: 80,
			interruptions: []domain.Interruption{{RawReason: "微信消息", Count: 2}, {RawReason: "走神", Count: 1}},
			createdAt:     "2026-11-17T22:05:00+08:00", rule: v1},
		{id: "FS-0003", date: "2026-11-19", taskID: tRead, taskName: "Go 标准库精读", version: "v1", planned: 60, actual: 45,
			interruptions: []domain.Interruption{{RawReason: "手机震动", Count: 1}, {RawReason: "旁边吵", Count: 1}},
			createdAt:     "2026-11-19T20:40:00+08:00", rule: v1},
		{id: "FS-0004", date: "2026-11-21", taskID: tFocus, taskName: "个人专注复盘页", version: "v1", planned: 90, actual: 30,
			interruptions: []domain.Interruption{{RawReason: "临时会议", Count: 1}, {RawReason: "手机通知", Count: 3}, {RawReason: "同事找我", Count: 1}},
			createdAt:     "2026-11-21T18:20:00+08:00", rule: v1},
		// 2026-W48 (Nov 23-29): rule v2 effective.
		{id: "FS-0005", date: "2026-11-23", taskID: tFocus, taskName: "个人专注复盘页", version: "v2", planned: 90, actual: 85,
			interruptions: []domain.Interruption{{RawReason: "手机通知", Count: 1}},
			createdAt:     "2026-11-23T21:00:00+08:00", rule: v2},
		{id: "FS-0006", date: "2026-11-24", taskID: tFocus, taskName: "个人专注复盘页", version: "v2", planned: 120, actual: 110,
			interruptions: []domain.Interruption{{RawReason: "微信消息", Count: 1}, {RawReason: "走神", Count: 1}},
			createdAt:     "2026-11-24T22:15:00+08:00", rule: v2},
		{id: "FS-0007", date: "2026-11-25", taskID: tReport, taskName: "季度汇报材料", version: "v1", planned: 60, actual: 50,
			interruptions: []domain.Interruption{{RawReason: "同事打断", Count: 1}, {RawReason: "临时会议", Count: 1}},
			createdAt:     "2026-11-25T19:50:00+08:00", rule: v2},
		{id: "FS-0008", date: "2026-11-27", taskID: tRead, taskName: "Go 标准库精读", version: "v1", planned: 60, actual: 60,
			interruptions: []domain.Interruption{{RawReason: "噪音", Count: 1}},
			createdAt:     "2026-11-27T21:30:00+08:00", rule: v2},
		// 2026-W49 (Nov 30 - Dec 6, current week; no saved review yet).
		{id: "FS-0009", date: "2026-11-30", taskID: tFocus, taskName: "个人专注复盘页", version: "v3", planned: 90, actual: 95,
			interruptions: []domain.Interruption{{RawReason: "手机推送", Count: 1}},
			createdAt:     "2026-11-30T21:20:00+08:00", rule: v2},
		{id: "FS-0010", date: "2026-12-01", taskID: tFocus, taskName: "个人专注复盘页", version: "v3", planned: 120, actual: 100,
			interruptions: []domain.Interruption{{RawReason: "同事打断", Count: 1}, {RawReason: "走神", Count: 1}},
			createdAt:     "2026-12-01T22:00:00+08:00", rule: v2},
		{id: "FS-0011", date: "2026-12-02", taskID: tReport, taskName: "季度汇报材料", version: "v2", planned: 60, actual: 55,
			interruptions: []domain.Interruption{{RawReason: "手机通知", Count: 1}, {RawReason: "旁边吵", Count: 1}},
			createdAt:     "2026-12-02T20:30:00+08:00", rule: v2},
	}

	out := make([]domain.FocusSession, 0, len(rows))
	for _, r := range rows {
		items := analyze.NormalizeInterruptions(r.interruptions)
		a := analyze.Analyze(analyze.SessionInput{
			PlannedMin: r.planned, ActualMin: r.actual, Interruptions: r.interruptions,
		}, r.rule)
		weekID, err := weekly.WeekIDOfDate(r.date)
		if err != nil {
			panic(err)
		}
		out = append(out, domain.FocusSession{
			ID: r.id, WeekID: weekID, Date: r.date,
			TaskID: r.taskID, TaskName: r.taskName, TaskVersion: r.version,
			PlannedMin: r.planned, ActualMin: r.actual,
			Interruptions: items, Analysis: a, RuleVersion: r.rule.Version,
			CreatedAt: r.createdAt, UpdatedAt: r.createdAt,
		})
	}
	return out
}

func buildReviews(sessions []domain.FocusSession) []domain.WeeklyReview {
	v1, _ := scoring.ByVersion("v1")
	v2 := scoring.Current()

	w47 := weekly.DraftReview("2026-W47", sessions, v1, nil)
	w47.Title = "2026-W47 专注周复盘（规则 v1）"
	w47.Conclusion = "本周 4 条专注记录共计划 360 分钟、实际 220 分钟，整体达成率约 61%。手机类通知以「手机通知 / 微信消息 / 手机震动」等不同写法合计 8 次，是第一大干扰；临时会议与同事打断合计 3 次，120 分钟长块几乎都被切碎。" +
		"判断：计划时长偏乐观，干扰源没有预先治理，长块设计不适合当前环境。"
	w47.Adjustments = []string{
		"开始专注前把手机放到抽屉并开启勿扰模式，休息时段再统一查看",
		"与同事约定上午 10:00-12:00 为深度时段，非紧急沟通集中到下午",
		"把单次计划时长从 120 分钟降到 60-90 分钟，按 45 分钟切块",
		"被临时拉会时先确认是否必须本人参加，会议尽量集中到下午",
	}
	w47.CreatedAt = "2026-11-22T20:10:00+08:00"
	w47.UpdatedAt = "2026-11-22T20:25:00+08:00"

	w48 := weekly.DraftReview("2026-W48", sessions, v2, &w47)
	w48.Title = "2026-W48 专注周复盘（规则 v2）"
	w48.Conclusion = "本周 4 条记录计划 330 分钟、实际 305 分钟，达成率约 92%。手机收纳与勿扰生效后，手机类干扰从上周 8 次降到 2 次；但下午仍有同事打断和临时会议，开放工位噪音出现 1 次。个人专注复盘页进入 v2（后端与存储联调），任务版本对齐后能看到 v1→v2 的明显改善。" +
		"下周继续固化手机流程，并针对噪音和同事打断设置环境隔离。"
	w48.Adjustments = []string{
		"继续手机放抽屉加勿扰，固定午休后、下班前两个回复窗口",
		"深度工作时段戴降噪耳机，应对开放工位噪音和旁边交谈",
		"与同事约定 14:00-16:00 为免打扰时段，急事打电话",
		"汇报材料拆成 45 分钟小块，先写大纲再改细节，避免任务切换",
	}
	w48.CreatedAt = "2026-11-29T20:05:00+08:00"
	w48.UpdatedAt = "2026-11-29T20:20:00+08:00"

	return []domain.WeeklyReview{w47, w48}
}

// Build returns the seeded store document.
func Build() domain.StoreData {
	sessions := buildSessions()
	reviews := buildReviews(sessions)
	return domain.StoreData{Sessions: sessions, Reviews: reviews, Seq: len(sessions)}
}

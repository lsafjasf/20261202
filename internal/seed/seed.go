// Package seed provides the deterministic local-mock dataset used on first
// boot and by the "reset demo" action.
package seed

import (
	"time"

	"goalflow/internal/domain"
)

var shanghai = time.FixedZone("CST", 8*3600)

func ts(year int, month time.Month, day, hour, min int) time.Time {
	return time.Date(year, month, day, hour, min, 0, 0, shanghai)
}

// Seed builds the initial reviewable scenario: a four-level goal tree
// (company -> department -> team -> personal), one approved employee goal
// with completed checkpoints, one submitted goal awaiting review, explicit
// alignment links and a history of audit events.
func Seed() domain.DB {
	now := ts(2026, 12, 2, 9, 30)

	users := []domain.User{
		{ID: "u-linlan", Name: "林岚", Role: "employee", Title: "订单服务后端工程师", Department: "研发部 / 订单组", ManagerID: "u-zhouheng"},
		{ID: "u-zhouheng", Name: "周衡", Role: "manager", Title: "研发主管", Department: "研发部", ManagerID: "u-chenyuan"},
		{ID: "u-chenyuan", Name: "陈远", Role: "director", Title: "研发总监", Department: "研发部"},
	}

	gCo := domain.Goal{
		ID: "g-co-q4", Quarter: domain.Quarter2026Q4, Level: domain.LevelCompany,
		OwnerID:     "u-chenyuan",
		Title:       "四季度核心交易体验跃升",
		Statement:   "承接公司年度战略，四季度聚焦核心交易链路的可用性与履约时效，让大促期间下单更稳、更快。",
		Metric:      "核心交易链路可用率",
		Baseline:    "99.90%",
		TargetValue: "≥ 99.95%",
		Weight:      1,
		Checkpoints: []domain.Checkpoint{
			{ID: "cp-co-1", Title: "目标对齐与指标基线确认", Deadline: "2026-10-10", Deliverable: "Q4 目标拆解表与基线报告"},
			{ID: "cp-co-2", Title: "全链路压测与容灾演练", Deadline: "2026-11-20", Deliverable: "压测报告、容灾演练记录"},
			{ID: "cp-co-3", Title: "季度收官与结果复核", Deadline: "2026-12-22", Deliverable: "季度复盘与数据复核"},
		},
		Status: domain.StatusApproved, Version: 1, Origin: "manual",
		CreatedAt: ts(2026, 9, 28, 9, 0), UpdatedAt: ts(2026, 9, 28, 9, 0),
		ApprovedAt: &[]time.Time{ts(2026, 9, 28, 10, 0)}[0],
	}

	gDept := domain.Goal{
		ID: "g-dept-q4", Quarter: domain.Quarter2026Q4, Level: domain.LevelDepartment,
		OwnerID: "u-zhouheng", ParentID: "g-co-q4",
		Title:       "交易链路稳定性专项交付",
		Statement:   "围绕公司核心交易体验目标，降低线上故障、压缩需求交付周期，完成稳定性专项。",
		Metric:      "核心交易链路可用率",
		Baseline:    "99.90%",
		TargetValue: "≥ 99.95%",
		Weight:      0.6,
		Checkpoints: []domain.Checkpoint{
			{ID: "cp-dp-1", Title: "效能与稳定性基线盘点", Deadline: "2026-10-15", Deliverable: "基线盘点报告"},
			{ID: "cp-dp-2", Title: "稳定性改造与容灾流程上线", Deadline: "2026-11-15", Deliverable: "改造清单、上线记录"},
			{ID: "cp-dp-3", Title: "专项复盘与下季度规划", Deadline: "2026-12-18", Deliverable: "复盘报告"},
		},
		Links: []domain.Link{
			{ID: "lk-dp-1", ParentGoalID: "g-co-q4", ParentField: "targetValue", ChildField: "targetValue", Label: "承接公司可用率目标档位"},
			{ID: "lk-dp-2", ParentGoalID: "g-co-q4", ParentField: cpDeadline("cp-co-2"), ParentCheckpoint: "cp-co-2", ChildField: cpDeadline("cp-dp-2"), ChildCheckpoint: "cp-dp-2", Label: "容灾演练截止日期对齐"},
		},
		Status: domain.StatusApproved, Version: 1, Origin: "manual",
		CreatedAt: ts(2026, 9, 30, 14, 0), UpdatedAt: ts(2026, 9, 30, 14, 0),
		ApprovedAt: &[]time.Time{ts(2026, 9, 30, 16, 0)}[0],
	}

	gTeam := domain.Goal{
		ID: "g-team-q4", Quarter: domain.Quarter2026Q4, Level: domain.LevelTeam,
		OwnerID: "u-zhouheng", ParentID: "g-dept-q4",
		Title:       "订单服务性能与稳定性攻坚",
		Statement:   "带领订单组完成核心接口性能优化与监控告警建设，支撑交易链路可用率目标。",
		Metric:      "订单核心接口 P95 延迟",
		Baseline:    "约 380ms",
		TargetValue: "≤ 200ms",
		Weight:      0.7,
		Checkpoints: []domain.Checkpoint{
			{ID: "cp-tm-1", Title: "性能基线测量与优化方案", Deadline: "2026-10-20", Deliverable: "性能基线报告、优化方案"},
			{ID: "cp-tm-2", Title: "核心优化落地与压测验证", Deadline: "2026-11-25", Deliverable: "优化上线、压测报告"},
			{ID: "cp-tm-3", Title: "监控告警完善与季度复盘", Deadline: "2026-12-15", Deliverable: "监控看板、复盘材料"},
		},
		Links: []domain.Link{
			{ID: "lk-tm-1", ParentGoalID: "g-dept-q4", ParentField: cpDeadline("cp-dp-2"), ParentCheckpoint: "cp-dp-2", ChildField: cpDeadline("cp-tm-2"), ChildCheckpoint: "cp-tm-2", Label: "优化落地里程碑对齐"},
			{ID: "lk-tm-2", ParentGoalID: "g-dept-q4", ParentField: cpDeadline("cp-dp-3"), ParentCheckpoint: "cp-dp-3", ChildField: cpDeadline("cp-tm-3"), ChildCheckpoint: "cp-tm-3", Label: "复盘节点对齐"},
		},
		Status: domain.StatusApproved, Version: 1, Origin: "manual",
		CreatedAt: ts(2026, 10, 2, 10, 0), UpdatedAt: ts(2026, 10, 2, 10, 0),
		ApprovedAt: &[]time.Time{ts(2026, 10, 2, 11, 0)}[0],
	}

	gEmp1 := domain.Goal{
		ID: "g-emp-1", Quarter: domain.Quarter2026Q4, Level: domain.LevelPersonal,
		OwnerID: "u-linlan", ParentID: "g-team-q4",
		Title:       "订单核心接口性能优化达标",
		Statement:   "负责订单创建、查询核心接口的性能优化与稳定性保障，把 P95 延迟降下来，并补齐监控告警。",
		Metric:      "订单核心接口 P95 延迟",
		Baseline:    "约 380ms（10 月压测）",
		TargetValue: "≤ 200ms",
		Weight:      0.5,
		Checkpoints: []domain.Checkpoint{
			{ID: "cp-e1-1", Title: "现状压测与瓶颈定位", Deadline: "2026-10-18", Deliverable: "压测报告与瓶颈清单"},
			{ID: "cp-e1-2", Title: "连接池与缓存优化落地", Deadline: "2026-11-20", Deliverable: "优化代码上线、灰度记录"},
			{ID: "cp-e1-3", Title: "全量压测与监控告警复盘", Deadline: "2026-12-18", Deliverable: "压测报告、监控看板"},
		},
		Links: []domain.Link{
			{ID: "lk-e1-1", ParentGoalID: "g-team-q4", ParentField: "targetValue", ChildField: "targetValue", Label: "承接团队 P95 目标档位"},
			{ID: "lk-e1-2", ParentGoalID: "g-team-q4", ParentField: cpDeadline("cp-tm-2"), ParentCheckpoint: "cp-tm-2", ChildField: cpDeadline("cp-e1-2"), ChildCheckpoint: "cp-e1-2", Label: "优化落地节点对齐"},
			{ID: "lk-e1-3", ParentGoalID: "g-team-q4", ParentField: cpDeadline("cp-tm-3"), ParentCheckpoint: "cp-tm-3", ChildField: cpDeadline("cp-e1-3"), ChildCheckpoint: "cp-e1-3", Label: "复盘节点对齐"},
		},
		Status: domain.StatusApproved, Version: 1, Origin: "mock-suggested",
		CreatedAt: ts(2026, 10, 5, 9, 12), UpdatedAt: ts(2026, 10, 8, 10, 0),
		SubmittedAt: &[]time.Time{ts(2026, 10, 6, 14, 3)}[0],
		ApprovedAt:  &[]time.Time{ts(2026, 10, 8, 10, 0)}[0],
	}

	gEmp2 := domain.Goal{
		ID: "g-emp-2", Quarter: domain.Quarter2026Q4, Level: domain.LevelPersonal,
		OwnerID: "u-linlan", ParentID: "g-team-q4",
		Title:       "提升订单服务代码质量与测试覆盖",
		Statement:   "加强代码评审和单元测试，减少线上缺陷，完善文档与值班手册。",
		Metric:      "核心模块单元测试覆盖率 / 线上缺陷数",
		Baseline:    "覆盖率 58%；季度缺陷 7 个",
		TargetValue: "覆盖率 ≥ 80%；线上缺陷 ≤ 3 个",
		Weight:      0.3,
		Checkpoints: []domain.Checkpoint{
			{ID: "cp-e2-1", Title: "测试缺口盘点与评审规范", Deadline: "2026-10-25", Deliverable: "测试缺口清单、评审 Checklist"},
			{ID: "cp-e2-2", Title: "核心模块单测与静态扫描接入", Deadline: "2026-11-12", Deliverable: "覆盖率报告、CI 扫描配置"},
			{ID: "cp-e2-3", Title: "缺陷复盘与值班文档", Deadline: "2026-12-10", Deliverable: "缺陷复盘、值班手册"},
		},
		Links: []domain.Link{
			{ID: "lk-e2-1", ParentGoalID: "g-team-q4", ParentField: cpDeadline("cp-tm-2"), ParentCheckpoint: "cp-tm-2", ChildField: cpDeadline("cp-e2-2"), ChildCheckpoint: "cp-e2-2", Label: "与团队优化批次同批交付"},
			{ID: "lk-e2-2", ParentGoalID: "g-team-q4", ParentField: cpDeadline("cp-tm-3"), ParentCheckpoint: "cp-tm-3", ChildField: cpDeadline("cp-e2-3"), ChildCheckpoint: "cp-e2-3", Label: "复盘文档节点对齐"},
		},
		Status: domain.StatusSubmitted, Version: 1, Origin: "mock-suggested",
		CreatedAt: ts(2026, 11, 28, 11, 0), UpdatedAt: ts(2026, 11, 30, 19, 30),
		SubmittedAt: &[]time.Time{ts(2026, 11, 30, 19, 30)}[0],
	}

	goals := []domain.Goal{gCo, gDept, gTeam, gEmp1, gEmp2}

	progress := []domain.ProgressRecord{
		{ID: "pr-seed-1", GoalID: "g-emp-1", CheckpointID: "cp-e1-1", Revision: 1, Kind: "complete",
			Note:    "完成 10 月压测：下单接口 P95 386ms，定位到连接池等待与缓存未命中两个主要瓶颈。",
			ActorID: "u-linlan", CreatedAt: ts(2026, 10, 19, 10, 20)},
		{ID: "pr-seed-2", GoalID: "g-emp-1", CheckpointID: "cp-e1-2", Revision: 1, Kind: "complete",
			Note:    "连接池参数调优 + 热点商品缓存上线，灰度后下单 P95 降至 196ms，错误率 0.02%。",
			ActorID: "u-linlan", CreatedAt: ts(2026, 11, 21, 16, 40)},
		{ID: "pr-seed-3", GoalID: "g-emp-1", CheckpointID: "cp-e1-3", Revision: 1, Kind: "update",
			Note:    "监控看板已接入 12 个核心指标，告警规则评审中。",
			ActorID: "u-linlan", CreatedAt: ts(2026, 11, 28, 20, 5)},
	}

	revisions := []domain.GoalRevision{
		{ID: "rev-g-co-q4-v1", GoalID: "g-co-q4", Version: 1, Goal: gCo, ChangeKind: "created", ActorID: "u-chenyuan", ActorName: "陈远", CreatedAt: gCo.CreatedAt, ChangeNote: "季度目标初始版本"},
		{ID: "rev-g-dept-q4-v1", GoalID: "g-dept-q4", Version: 1, Goal: gDept, ChangeKind: "created", ActorID: "u-zhouheng", ActorName: "周衡", CreatedAt: gDept.CreatedAt, ChangeNote: "承接公司目标拆解"},
		{ID: "rev-g-team-q4-v1", GoalID: "g-team-q4", Version: 1, Goal: gTeam, ChangeKind: "created", ActorID: "u-zhouheng", ActorName: "周衡", CreatedAt: gTeam.CreatedAt, ChangeNote: "团队目标初始版本"},
		{ID: "rev-g-emp-1-v1", GoalID: "g-emp-1", Version: 1, Goal: gEmp1, ChangeKind: "approved", ActorID: "u-zhouheng", ActorName: "周衡", CreatedAt: *gEmp1.ApprovedAt, ChangeNote: "员工提交，主管审核通过"},
		{ID: "rev-g-emp-2-v1", GoalID: "g-emp-2", Version: 1, Goal: gEmp2, ChangeKind: "submitted", ActorID: "u-linlan", ActorName: "林岚", CreatedAt: *gEmp2.SubmittedAt, ChangeNote: "员工提交主管确认"},
	}

	events := []domain.ChangeEvent{
		{ID: "evt-seed-1", Type: "goal_created", ActorID: "u-chenyuan", ActorName: "陈远", GoalID: "g-co-q4", GoalTitle: gCo.Title, CreatedAt: gCo.CreatedAt, Summary: "创建公司级季度目标"},
		{ID: "evt-seed-2", Type: "goal_created", ActorID: "u-zhouheng", ActorName: "周衡", GoalID: "g-dept-q4", GoalTitle: gDept.Title, CreatedAt: gDept.CreatedAt, Summary: "创建部门目标并关联公司目标"},
		{ID: "evt-seed-3", Type: "goal_created", ActorID: "u-zhouheng", ActorName: "周衡", GoalID: "g-team-q4", GoalTitle: gTeam.Title, CreatedAt: gTeam.CreatedAt, Summary: "创建团队攻坚目标"},
		{ID: "evt-seed-4", Type: "goal_created", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, CreatedAt: gEmp1.CreatedAt, Summary: "根据岗位目标生成并保存个人季度目标"},
		{ID: "evt-seed-5", Type: "goal_submitted", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, CreatedAt: *gEmp1.SubmittedAt, Summary: "提交主管确认"},
		{ID: "evt-seed-6", Type: "goal_approved", ActorID: "u-zhouheng", ActorName: "周衡", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, RevisionID: "rev-g-emp-1-v1", CreatedAt: *gEmp1.ApprovedAt, Summary: "审核通过：目标可衡量，检查点清晰"},
		{ID: "evt-seed-7", Type: "progress_logged", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, CreatedAt: prSeed(progress, 0).CreatedAt, Summary: "完成检查点「现状压测与瓶颈定位」"},
		{ID: "evt-seed-8", Type: "progress_logged", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, CreatedAt: prSeed(progress, 1).CreatedAt, Summary: "完成检查点「连接池与缓存优化落地」，P95 降至 196ms"},
		{ID: "evt-seed-9", Type: "progress_logged", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-1", GoalTitle: gEmp1.Title, CreatedAt: prSeed(progress, 2).CreatedAt, Summary: "更新「全量压测与监控告警复盘」进展"},
		{ID: "evt-seed-10", Type: "goal_created", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-2", GoalTitle: gEmp2.Title, CreatedAt: gEmp2.CreatedAt, Summary: "根据岗位目标生成代码质量目标"},
		{ID: "evt-seed-11", Type: "goal_submitted", ActorID: "u-linlan", ActorName: "林岚", GoalID: "g-emp-2", GoalTitle: gEmp2.Title, CreatedAt: *gEmp2.SubmittedAt, Summary: "提交主管确认，等待审核"},
	}

	return domain.DB{
		Users:     users,
		Goals:     goals,
		Revisions: revisions,
		Progress:  progress,
		Conflicts: nil,
		Events:    events,
		Seq:       map[string]int{},
		SeededAt:  now,
	}
}

func cpDeadline(cpID string) string {
	return "checkpoint:" + cpID + ":deadline"
}

func prSeed(records []domain.ProgressRecord, i int) domain.ProgressRecord {
	return records[i]
}

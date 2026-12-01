// Package mockmodel is the local, deterministic "model" behind the
// suggestion feature. It uses Chinese keyword templates and simple numeric
// extraction instead of any network/LLM dependency, so every suggestion is
// reproducible and reviewable.
package mockmodel

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"goalflow/internal/domain"
)

const ModelName = "local-mock-goal-model/v1"

// VagueTerm describes an ambiguous word/phrase and how to make it measurable.
type VagueTerm struct {
	Term       string
	Reason     string
	Suggestion string
}

// VagueLexicon is the deterministic ambiguity detector. Terms are matched
// as literal substrings on rune positions.
var VagueLexicon = []VagueTerm{
	{Term: "提升", Reason: "「提升」只表达方向，没有基线和目标值，无法判断是否达成。", Suggestion: "补充指标与数值，例如：将订单接口 P95 延迟从 380ms 降至 ≤ 200ms。"},
	{Term: "提高", Reason: "「提高」缺少可衡量的指标和幅度。", Suggestion: "改为：核心指标 X 从 A 提高到 B（如覆盖率 58% → ≥ 80%）。"},
	{Term: "优化", Reason: "「优化」未说明优化对象、衡量指标和验收标准。", Suggestion: "明确对象与指标，例如：优化下单链路，P95 延迟 ≤ 200ms，错误率 ≤ 0.1%。"},
	{Term: "加强", Reason: "「加强」是态度描述，无法验收。", Suggestion: "改为具体动作与频率，例如：每周组织 1 次代码评审，核心模块评审覆盖率 100%。"},
	{Term: "做好", Reason: "「做好」没有完成定义（DoD）。", Suggestion: "写出可交付物与标准，例如：完成监控看板上线，覆盖 12 个核心指标并通过验收。"},
	{Term: "完善", Reason: "「完善」缺少范围和完成标志。", Suggestion: "列出完善的具体内容与数量，例如：补齐 8 个核心服务的告警规则与值班手册。"},
	{Term: "推进", Reason: "「推进」只表示过程动作，缺少结果指标。", Suggestion: "补充里程碑与结果，例如：11 月底前完成 3 个重点项目上线，按期率 ≥ 90%。"},
	{Term: "落实", Reason: "「落实」没有可检查的产出。", Suggestion: "改为：在 X 月 X 日前落地 Y 机制，并产出 Z 记录。"},
	{Term: "尽快", Reason: "「尽快」不是截止日期。", Suggestion: "替换为明确日期，例如：2026-11-20 前完成。"},
	{Term: "及时", Reason: "「及时」缺少时延阈值。", Suggestion: "定义阈值，例如：告警响应时间 ≤ 5 分钟，故障恢复 ≤ 30 分钟。"},
	{Term: "高效", Reason: "「高效」需要效率指标支撑。", Suggestion: "改为：需求平均交付周期从 18 天缩短到 ≤ 12 天。"},
	{Term: "高质量", Reason: "「高质量」是主观评价，需要质量指标。", Suggestion: "改为：线上缺陷 ≤ 3 个，核心模块单测覆盖率 ≥ 80%。"},
	{Term: "稳定", Reason: "「稳定」需要可用率/故障数定义。", Suggestion: "改为：核心链路可用率 ≥ 99.95%，P0 故障 0 起。"},
	{Term: "显著", Reason: "「显著」没有量化幅度。", Suggestion: "给出量化目标，例如：性能提升 ≥ 40%。"},
	{Term: "大幅", Reason: "「大幅」不可度量。", Suggestion: "给出具体百分比或数值区间。"},
	{Term: "全面", Reason: "「全面」范围模糊，容易导致目标过大。", Suggestion: "限定范围，例如：覆盖订单创建、查询、支付回调 3 条核心链路。"},
	{Term: "持续", Reason: "「持续」缺少节奏和检查点。", Suggestion: "改为固定节奏，例如：每两周复盘一次，季度内完成 3 个检查点。"},
	{Term: "深入", Reason: "「深入」缺少深度的验收标准。", Suggestion: "定义产出，例如：输出 1 份瓶颈分析报告并落地 2 项优化。"},
	{Term: "努力", Reason: "「努力」是意愿而非目标。", Suggestion: "删除意愿词，直接写可衡量结果。"},
	{Term: "争取", Reason: "「争取」表示不确定承诺，不适合作为确认目标。", Suggestion: "改为明确承诺值，或在冲突处理中标记为待协商。"},
	{Term: "相关", Reason: "「相关」未指明具体对象。", Suggestion: "列出相关的具体系统/模块/文档名称。"},
	{Term: "一定", Reason: "「一定」是语气词，不携带指标信息。", Suggestion: "替换为明确的数值与日期承诺。"},
	{Term: "更好", Reason: "「更好」需要比较基线。", Suggestion: "写明基线与目标值，例如：NPS 从 42 提升到 ≥ 55。"},
}

var numberUnitRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(ms|毫秒|%|个|天|小时|分钟|QPS|TPS|万|倍)`)

// Suggest runs the mock planner. The same input always yields the same
// output (GeneratedAt is set by the caller/service when needed).
func Suggest(req domain.SuggestionRequest, now time.Time) domain.Suggestion {
	text := strings.TrimSpace(req.Text)
	quarter := req.Quarter
	if quarter == "" {
		quarter = domain.Quarter2026Q4
	}
	start := QuarterStart(quarter)

	spans := DetectVague(text)
	clauses := splitClauses(text)

	var goals []domain.SuggestedGoal
	usedClauses := map[int]bool{}
	idx := 0

	for _, theme := range themes {
		clauseIdx, clause := matchClause(clauses, theme.keywords)
		if clause == "" {
			continue
		}
		usedClauses[clauseIdx] = true
		idx++
		goals = append(goals, theme.build(idx, clause, text, start))
		if len(goals) >= 4 {
			break
		}
	}

	if len(goals) == 0 {
		idx++
		goals = append(goals, genericGoal(idx, text, text, start))
	}

	// Add at most one fallback goal from an unused substantive clause.
	if len(goals) < 4 {
		for i, c := range clauses {
			if usedClauses[i] || len([]rune(c)) < 6 {
				continue
			}
			if len(goals) >= 4 {
				break
			}
			idx++
			goals = append(goals, genericGoal(idx, c, c, start))
		}
	}

	notes := []string{
		"以上目标由本地 Mock 模型（规则模板）生成，可直接编辑后保存。",
		fmt.Sprintf("检查点截止日期按 %s 季度起始日 +20/+52/+84 天计算，可手动调整。", quarter),
		fmt.Sprintf("原文共标记 %d 处模糊表述，点击标记可查看改写建议。", len(spans)),
	}

	return domain.Suggestion{
		Model:       ModelName,
		Quarter:     quarter,
		GeneratedAt: now,
		Goals:       goals,
		VagueSpans:  spans,
		Notes:       notes,
	}
}

// QuarterStart returns the first day of the quarter label (e.g. 2027Q1).
func QuarterStart(quarter string) time.Time {
	year := time.Now().Year()
	if len(quarter) >= 4 {
		if y, err := strconv.Atoi(quarter[:4]); err == nil {
			year = y
		}
	}
	q := 1
	if len(quarter) >= 6 {
		if n, err := strconv.Atoi(quarter[5:]); err == nil && n >= 1 && n <= 4 {
			q = n
		}
	}
	month := time.Month((q-1)*3 + 1)
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}

// Deadline returns the YYYY-MM-DD date start+offsetDays.
func Deadline(start time.Time, offsetDays int) string {
	return start.AddDate(0, 0, offsetDays).Format("2006-01-02")
}

// DetectVague returns all non-overlapping vague spans with rune offsets.
func DetectVague(text string) []domain.VagueSpan {
	runes := []rune(text)
	var raw []domain.VagueSpan
	for _, vt := range VagueLexicon {
		termRunes := []rune(vt.Term)
		for i := 0; i+len(termRunes) <= len(runes); i++ {
			if string(runes[i:i+len(termRunes)]) != vt.Term {
				continue
			}
			sentence := sentenceAt(runes, i)
			raw = append(raw, domain.VagueSpan{
				Start: i, End: i + len(termRunes), Term: vt.Term,
				Sentence: sentence, Reason: vt.Reason, Suggestion: vt.Suggestion,
			})
			i += len(termRunes) - 1
		}
	}
	sort.SliceStable(raw, func(i, j int) bool {
		if raw[i].Start != raw[j].Start {
			return raw[i].Start < raw[j].Start
		}
		return raw[i].End > raw[j].End
	})
	var kept []domain.VagueSpan
	for _, sp := range raw {
		overlap := false
		for _, k := range kept {
			if sp.Start < k.End && k.Start < sp.End {
				overlap = true
				break
			}
		}
		if !overlap {
			kept = append(kept, sp)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Start < kept[j].Start })
	return kept
}

func sentenceAt(runes []rune, pos int) string {
	start := pos
	for start > 0 && !isSentenceSep(runes[start-1]) {
		start--
	}
	end := pos
	for end < len(runes) && !isSentenceSep(runes[end]) {
		end++
	}
	return strings.TrimSpace(string(runes[start:end]))
}

func isSentenceSep(r rune) bool {
	return r == '，' || r == '。' || r == '；' || r == ';' || r == ',' || r == '\n' || r == '！' || r == '？'
}

func splitClauses(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool { return isSentenceSep(r) })
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func matchClause(clauses []string, keywords []string) (int, string) {
	bestIdx, bestScore := -1, 0
	for i, c := range clauses {
		score := 0
		for _, kw := range keywords {
			if strings.Contains(c, kw) {
				score += len([]rune(kw))
			}
		}
		if score > bestScore {
			bestScore, bestIdx = score, i
		}
	}
	if bestIdx >= 0 {
		return bestIdx, clauses[bestIdx]
	}
	return -1, ""
}

func extractMS(text string) (float64, bool) {
	for _, m := range numberUnitRe.FindAllStringSubmatch(text, -1) {
		if m[2] == "ms" || m[2] == "毫秒" {
			v, err := strconv.ParseFloat(m[1], 64)
			if err == nil {
				return v, true
			}
		}
	}
	return 0, false
}

func round10(v float64) int {
	return int((v/10)+0.5) * 10
}

type theme struct {
	keywords []string
	build    func(idx int, clause, fullText string, start time.Time) domain.SuggestedGoal
}

var themes = []theme{
	{
		keywords: []string{"性能", "延迟", "响应", "速度", "慢", "压测", "吞吐", "QPS", "TPS", "P95", "P99", "耗时", "缓存", "连接池"},
		build: func(idx int, clause, full string, start time.Time) domain.SuggestedGoal {
			metric := "核心接口 P95 延迟"
			baseline := "当前基线待压测确认（Mock 占位）"
			target := "P95 延迟较基线下降 ≥ 40%，且不高于 200ms"
			if ms, ok := extractMS(full); ok {
				baseline = fmt.Sprintf("约 %dms（来自输入中的数值，需压测复核）", int(ms+0.5))
				target = fmt.Sprintf("≤ %dms（约为基线的 50%%）", round10(ms*0.5))
			}
			if strings.Contains(full, "P99") {
				metric = "核心接口 P99 延迟"
			}
			return domain.SuggestedGoal{
				ClientID:  fmt.Sprintf("mock-goal-%d", idx),
				Title:     "核心链路性能指标达标",
				Statement: clause,
				Metric:    metric, Baseline: baseline, TargetValue: target, Weight: 0.35,
				SourceHint: "识别到性能/延迟类表述",
				Checkpoints: []domain.SuggestedCheckpoint{
					{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "性能基线测量与瓶颈定位", Deadline: Deadline(start, 20), Deliverable: "压测报告、瓶颈清单"},
					{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "关键优化落地与压测验证", Deadline: Deadline(start, 52), Deliverable: "优化上线记录、前后对比压测报告"},
					{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "全量发布与性能复盘", Deadline: Deadline(start, 84), Deliverable: "复盘报告、性能看板"},
				},
			}
		},
	},
	{
		keywords: []string{"稳定", "可用", "故障", "宕机", "告警", "监控", "错误率", "容灾", "事故", "线上", "降级", "重试"},
		build: func(idx int, clause, _ string, start time.Time) domain.SuggestedGoal {
			return domain.SuggestedGoal{
				ClientID:    fmt.Sprintf("mock-goal-%d", idx),
				Title:       "核心服务稳定性与可观测性提升",
				Statement:   clause,
				Metric:      "核心链路可用率 / P0 故障数",
				Baseline:    "可用率 99.90%；季度 P0 故障 2 起（Mock 基线）",
				TargetValue: "可用率 ≥ 99.95%；P0 故障 0 起；告警 5 分钟内响应",
				Weight:      0.3, SourceHint: "识别到稳定性/监控类表述",
				Checkpoints: []domain.SuggestedCheckpoint{
					{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "稳定性基线盘点与告警梳理", Deadline: Deadline(start, 20), Deliverable: "故障清单、告警覆盖表"},
					{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "容灾演练与监控看板上线", Deadline: Deadline(start, 52), Deliverable: "演练记录、监控看板"},
					{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "季度稳定性复盘固化", Deadline: Deadline(start, 84), Deliverable: "复盘报告、值班手册"},
				},
			}
		},
	},
	{
		keywords: []string{"代码质量", "测试", "单测", "单元测试", "覆盖率", "缺陷", "bug", "Bug", "评审", "review", "重构", "技术债", "静态扫描"},
		build: func(idx int, clause, _ string, start time.Time) domain.SuggestedGoal {
			return domain.SuggestedGoal{
				ClientID:    fmt.Sprintf("mock-goal-%d", idx),
				Title:       "代码质量与自动化测试覆盖达标",
				Statement:   clause,
				Metric:      "核心模块单元测试覆盖率 / 线上缺陷数",
				Baseline:    "覆盖率约 58%；季度缺陷 7 个（Mock 基线）",
				TargetValue: "覆盖率 ≥ 80%；线上缺陷 ≤ 3 个；核心代码评审覆盖率 100%",
				Weight:      0.25, SourceHint: "识别到质量/测试类表述",
				Checkpoints: []domain.SuggestedCheckpoint{
					{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "测试缺口盘点与评审规范", Deadline: Deadline(start, 20), Deliverable: "缺口清单、评审 Checklist"},
					{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "核心模块单测与 CI 扫描接入", Deadline: Deadline(start, 52), Deliverable: "覆盖率报告、CI 配置"},
					{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "缺陷复盘与质量门禁固化", Deadline: Deadline(start, 84), Deliverable: "缺陷复盘、质量门禁规则"},
				},
			}
		},
	},
	{
		keywords: []string{"交付", "排期", "需求", "迭代", "工期", "效率", "上线", "项目", "流程"},
		build: func(idx int, clause, _ string, start time.Time) domain.SuggestedGoal {
			return domain.SuggestedGoal{
				ClientID:    fmt.Sprintf("mock-goal-%d", idx),
				Title:       "需求交付效率提升",
				Statement:   clause,
				Metric:      "需求平均交付周期 / 按期交付率",
				Baseline:    "平均交付周期约 18 天；按期率 75%（Mock 基线）",
				TargetValue: "平均交付周期 ≤ 12 天；按期交付率 ≥ 90%",
				Weight:      0.2, SourceHint: "识别到交付/效率类表述",
				Checkpoints: []domain.SuggestedCheckpoint{
					{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "交付流程基线与瓶颈分析", Deadline: Deadline(start, 20), Deliverable: "交付数据基线、流程痛点清单"},
					{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "流程改造与迭代节奏试运行", Deadline: Deadline(start, 52), Deliverable: "新流程说明、两个迭代数据"},
					{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "效率复盘与机制固化", Deadline: Deadline(start, 84), Deliverable: "效率复盘报告、SOP"},
				},
			}
		},
	},
	{
		keywords: []string{"协作", "沟通", "带教", "分享", "文档", "团队", "新人", "培训", "知识"},
		build: func(idx int, clause, _ string, start time.Time) domain.SuggestedGoal {
			return domain.SuggestedGoal{
				ClientID:    fmt.Sprintf("mock-goal-%d", idx),
				Title:       "团队协作与知识沉淀",
				Statement:   clause,
				Metric:      "核心流程文档覆盖率 / 技术分享场次",
				Baseline:    "关键文档 12 篇；季度分享 2 场（Mock 基线）",
				TargetValue: "核心流程文档覆盖率 100%；季度技术分享 ≥ 4 场；新人上手周期 ≤ 2 周",
				Weight:      0.15, SourceHint: "识别到协作/团队类表述",
				Checkpoints: []domain.SuggestedCheckpoint{
					{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "知识缺口盘点与分享计划", Deadline: Deadline(start, 20), Deliverable: "文档清单、分享排期"},
					{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "核心文档补齐与前两场分享", Deadline: Deadline(start, 52), Deliverable: "文档库链接、分享记录"},
					{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "新人带教与季度知识复盘", Deadline: Deadline(start, 84), Deliverable: "带教记录、复盘材料"},
				},
			}
		},
	},
}

func genericGoal(idx int, clause, fullText string, start time.Time) domain.SuggestedGoal {
	short := clause
	if r := []rune(short); len(r) > 18 {
		short = string(r[:18]) + "…"
	}
	return domain.SuggestedGoal{
		ClientID:    fmt.Sprintf("mock-goal-%d", idx),
		Title:       fmt.Sprintf("「%s」可衡量交付", short),
		Statement:   clause,
		Metric:      "举措完成率 / 可复核交付物数量",
		Baseline:    "暂无基线（需员工补充数据）",
		TargetValue: "检查点按期完成率 ≥ 90%；产出可复核交付物 ≥ 2 项",
		Weight:      0.2, SourceHint: "未命中主题模板，按原文条款生成通用目标",
		Checkpoints: []domain.SuggestedCheckpoint{
			{ID: fmt.Sprintf("mock-cp-%d-1", idx), Title: "明确指标与基线", Deadline: Deadline(start, 15), Deliverable: "指标定义、基线数据"},
			{ID: fmt.Sprintf("mock-cp-%d-2", idx), Title: "举措执行与中期检查", Deadline: Deadline(start, 48), Deliverable: "中期进展记录"},
			{ID: fmt.Sprintf("mock-cp-%d-3", idx), Title: "结果验收与复盘", Deadline: Deadline(start, 84), Deliverable: "验收材料、复盘记录"},
		},
	}
}

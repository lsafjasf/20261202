package rewrite

import (
	"context"
	"fmt"
	"strings"

	"feedbackrewrite/internal/domain"
)

// MockModelName 是本地确定性 Mock 模型的标识。
const MockModelName = "local-mock-rewrite-v1"

// Rewriter 是反馈改写能力的抽象；接入真实模型时替换该实现即可。
type Rewriter interface {
	ExtractFacts(rawText string) []domain.Fact
	Generate(ctx context.Context, req GenerateRequest) (*GenerateResult, error)
}

// GenerateRequest 描述一次改写生成的全部约束。
type GenerateRequest struct {
	Style          string
	RecipientLabel string
	Salutation     string
	Template       domain.Template
	Facts          []domain.Fact
	Constraints    []domain.FactConstraint
}

// GenerateResult 是模型输出：句子、整体修改说明、事实核对报告与事实快照。
type GenerateResult struct {
	Sentences     []domain.Sentence
	Notes         []string
	FactReports   []domain.FactReport
	FactSnapshots []domain.FactSnapshot
	ReplacedCount int
}

// Mock 是纯规则的本地模型，不发起任何网络请求。
type Mock struct{}

func NewMock() *Mock { return &Mock{} }

// ExtractFacts 把原始反馈按句切分并抽取事实点与锚点。
func (m *Mock) ExtractFacts(rawText string) []domain.Fact {
	sentences := splitSentences(rawText)
	facts := make([]domain.Fact, 0, len(sentences))
	for i, src := range sentences {
		facts = append(facts, domain.Fact{
			ID:             fmt.Sprintf("F%d", i+1),
			Content:        ensurePeriod(src),
			Anchors:        extractAnchors(src),
			SourceSentence: src,
		})
	}
	return facts
}

// neutralReplacements 把主观/口语表达替换为客观表述；
// 键均避开日期、数量与领域锚点词，保证事实锚点不被改写破坏。
var neutralReplacements = []struct {
	Old string
	New string
}{
	{"搞砸了", "未达到预期结果"},
	{"太差了", "未达到约定标准"},
	{"很离谱", "与预期存在明显偏差"},
	{"不负责任", "交付前缺少充分确认"},
	{"拖拖拉拉", "进度晚于计划"},
	{"大家都挺着急的", "团队面临较大压力"},
	{"都很着急", "存在较大压力"},
	{"很着急", "存在压力"},
	{"结果到", "截至"},
	{"比计划晚了", "较计划延迟"},
	{"晚了", "延迟"},
	{"复盘也很认真", "复盘质量较高"},
	{"不太行", "未达到岗位要求"},
	{"敷衍了事", "交付投入不足"},
	{"推诿", "协作响应不够及时"},
	{"乱七八糟", "缺少结构化整理"},
}

var fillerPrefixes = []string{
	"我觉得", "我认为", "我感觉", "说实话", "总的来说", "基本上", "其实", "那个", "这个", "就是说", "反正",
}

// appliedReplacement 记录一次实际发生的措辞替换。
type appliedReplacement struct {
	Old string
	New string
}

func applyNeutral(src string) (string, []appliedReplacement) {
	text := src
	var applied []appliedReplacement
	for _, rep := range neutralReplacements {
		if strings.Contains(text, rep.Old) {
			text = strings.ReplaceAll(text, rep.Old, rep.New)
			applied = append(applied, appliedReplacement{Old: rep.Old, New: rep.New})
		}
	}
	return text, applied
}

func removeFillerPrefixes(src string) string {
	text := strings.TrimSpace(src)
	changed := true
	for changed {
		changed = false
		for _, filler := range fillerPrefixes {
			if strings.HasPrefix(text, filler) {
				text = strings.TrimSpace(strings.TrimPrefix(text, filler))
				text = strings.TrimLeft(text, "，,、 ")
				changed = true
				break
			}
		}
	}
	return text
}

// compressClauses 按逗号切分并保留含事实锚点的分句，实现简洁风格的压缩。
func compressClauses(src string, anchors []string) string {
	clauses := strings.FieldsFunc(src, func(r rune) bool {
		return strings.ContainsRune("，,、；;", r)
	})
	kept := make([]string, 0, len(clauses))
	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		keep := len(anchors) == 0
		for _, anchor := range anchors {
			if containsAnchor(clause, anchor) {
				keep = true
				break
			}
		}
		if keep {
			kept = append(kept, clause)
		}
	}
	if len(kept) == 0 {
		return src
	}
	return strings.Join(kept, "，")
}

// suggestionFor 根据事实中的信号给出可执行改进动作与支持资源。
func suggestionFor(source string) (action, support string) {
	switch {
	case strings.Contains(source, "回调失败") || strings.Contains(source, "投诉") ||
		strings.Contains(source, "故障") || strings.Contains(source, "回滚") || strings.Contains(source, "追问"):
		return "针对失败场景补充监控告警，并完成一次闭环复盘", "我可以提供复盘检查清单并一起参加复盘会"
	case strings.Contains(source, "晚") || strings.Contains(source, "延迟") ||
		strings.Contains(source, "延期") || strings.Contains(source, "提测") || strings.Contains(source, "上线"):
		return "后续关键节点提前 3 天同步风险与排期变化", "我会和你一起维护风险清单并做每日站会对齐"
	case strings.Contains(source, "加班") || strings.Contains(source, "小时"):
		return "评估排期合理性，避免长期依赖额外工时补齐进度", "我可以协助优先级排序和资源协调"
	case strings.Contains(source, "响应时间") || strings.Contains(source, "标准") || strings.Contains(source, "工单"):
		return "按团队标准管控响应时长，统一回复口径", "导师会每天抽查会话并给出反馈"
	case strings.Contains(source, "代码评审") || strings.Contains(source, "异常分支"):
		return "代码评审时重点覆盖异常分支与边界条件", "我可以提供评审 checklist 并参与关键评审"
	case strings.Contains(source, "培训") || strings.Contains(source, "话术") || strings.Contains(source, "文档"):
		return "把培训要点沉淀为可检索的常用文档", "我可以安排导师一起整理模板"
	default:
		return "下周一起梳理改进项并设定可衡量的小目标", "我会安排每周一次 15 分钟的进展对齐"
	}
}

type factGroup struct {
	Source string
	Facts  []domain.Fact
}

// groupActiveFacts 按原始句把分支范围内的事实分组，保持原文顺序。
func groupActiveFacts(facts []domain.Fact, constraints []domain.FactConstraint) []factGroup {
	scope := make(map[string]bool)
	for _, c := range constraints {
		scope[c.FactID] = true
	}
	groups := make([]factGroup, 0)
	index := make(map[string]int)
	for _, fact := range facts {
		if len(constraints) > 0 && !scope[fact.ID] {
			continue
		}
		key := fact.SourceSentence
		if key == "" {
			key = "custom:" + fact.ID
		}
		if pos, ok := index[key]; ok {
			groups[pos].Facts = append(groups[pos].Facts, fact)
			continue
		}
		source := fact.SourceSentence
		if source == "" {
			source = strings.TrimSuffix(fact.Content, "。")
		}
		index[key] = len(groups)
		groups = append(groups, factGroup{Source: source, Facts: []domain.Fact{fact}})
	}
	return groups
}

// Generate 按风格与模板把原始反馈改写为带修改说明的句子序列。
func (m *Mock) Generate(ctx context.Context, req GenerateRequest) (*GenerateResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, ok := catalogStyle(req.Style); !ok {
		return nil, fmt.Errorf("未知改写方式 %q", req.Style)
	}
	salutation := strings.TrimSpace(req.Salutation)
	if salutation == "" {
		salutation = "你好"
	}

	groups := groupActiveFacts(req.Facts, req.Constraints)
	sentences := make([]domain.Sentence, 0, len(groups)+3)
	notes := make([]string, 0, 6)
	snapshots := make([]domain.FactSnapshot, 0, len(groups))
	replacedTotal := 0

	addSentence := func(section, text, source string, factIDs []string, address bool, changeType, note string) {
		sentences = append(sentences, domain.Sentence{
			ID:          fmt.Sprintf("s%d", len(sentences)+1),
			Index:       len(sentences) + 1,
			Section:     section,
			Text:        ensurePeriod(text),
			SourceText:  source,
			FactIDs:     append([]string(nil), factIDs...),
			AddressUsed: address,
			ChangeType:  changeType,
			ChangeNote:  note,
		})
	}

	// 1. 称谓开场。
	greeting := salutation + "，" + strings.TrimSpace(req.Template.Opening)
	addSentence(domain.SectionGreeting, greeting, "", nil, true, domain.ChangeGreeting,
		fmt.Sprintf("使用收件人称谓「%s」开场，明确沟通对象为%s；开场语气对齐模板「%s %s」。",
			salutation, recipientDesc(req.RecipientLabel), req.Template.Name, req.Template.Version))

	// 2. 逐事实组改写。
	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		anchorList := make([]string, 0)
		factIDs := make([]string, 0, len(group.Facts))
		for _, f := range group.Facts {
			factIDs = append(factIDs, f.ID)
			anchorList = append(anchorList, f.Anchors...)
			snapshots = append(snapshots, domain.FactSnapshot{FactID: f.ID, Content: f.Content, Anchors: append([]string(nil), f.Anchors...)})
		}
		text, changeType, note, replaced := rewriteGroup(req.Style, group.Source, anchorList)
		replacedTotal += replaced
		addSentence(domain.SectionFact, text, group.Source, factIDs, false, changeType, note)
	}

	// 3. 影响归纳（模板要求且非简洁风格）。
	if req.Template.Impact && req.Style != domain.StyleConcise && len(groups) > 0 {
		impactText, impactIDs := buildImpact(groups)
		if impactText != "" {
			addSentence(domain.SectionImpact, impactText, "", impactIDs, false, domain.ChangeRestructured,
				"仅基于已保留的事实归纳影响范围，没有新增原文之外的结论。")
		}
	}

	// 4. 风格化改进/行动句。
	switch req.Style {
	case domain.StyleImprovement:
		for _, group := range groups {
			action, support := suggestionFor(group.Source)
			factIDs := make([]string, 0, len(group.Facts))
			for _, f := range group.Facts {
				factIDs = append(factIDs, f.ID)
			}
			addSentence(domain.SectionSuggestion,
				fmt.Sprintf("下一步建议%s；%s。", action, support),
				group.Source, factIDs, false, domain.ChangeActionable,
				fmt.Sprintf("针对事实点「%s」补充可执行改进动作与管理者支持，事实表述保持不变。", truncateRunes(group.Facts[0].Content, 18)))
		}
	case domain.StyleConcise:
		if !hasExpectation(groups) && len(groups) > 0 {
			action, _ := suggestionFor(groups[0].Source)
			addSentence(domain.SectionSuggestion, "下一步："+action+"。", "",
				groupFactIDs(groups[0]), false, domain.ChangeConcise,
				"简洁风格只保留一个明确下一步，避免信息分散。")
		}
	}

	// 5. 模板收束。
	addSentence(domain.SectionClosing, req.Template.Closing, "", nil, false, domain.ChangeClosing,
		fmt.Sprintf("沿用模板「%s %s」的收束语，保持反馈的支持性与可跟进性。", req.Template.Name, req.Template.Version))

	reports := BuildFactReports(sentences, req.Facts, req.Constraints)
	preserved := 0
	for _, report := range reports {
		if report.Required && report.Preserved {
			preserved++
		}
	}
	required := 0
	for _, report := range reports {
		if report.Required {
			required++
		}
	}
	notes = append(notes,
		fmt.Sprintf("按「%s」方式改写，套用模板「%s %s」，模型 %s。", styleLabel(req.Style), req.Template.Name, req.Template.Version, MockModelName),
		fmt.Sprintf("分支范围内共追踪 %d 个事实约束，其中 %d 个已完整保留锚点；范围外事实未纳入本分支。", required, preserved),
		fmt.Sprintf("共完成 %d 处口语/主观表达的客观化替换，逐句修改说明见句子卡片。", replacedTotal),
		fmt.Sprintf("称谓「%s」已写入开场句；若后续修改称谓或事实，所有引用相关内容的句子会被自动标记。", salutation),
	)

	return &GenerateResult{
		Sentences:     sentences,
		Notes:         notes,
		FactReports:   reports,
		FactSnapshots: snapshots,
		ReplacedCount: replacedTotal,
	}, nil
}

func rewriteGroup(style, source string, anchors []string) (text, changeType, note string, replaced int) {
	switch style {
	case domain.StyleConcise:
		cleaned := removeFillerPrefixes(source)
		neutral, applied := applyNeutral(cleaned)
		compressed := compressClauses(neutral, anchors)
		changeType = domain.ChangeConcise
		var parts []string
		for _, rep := range applied {
			parts = append(parts, fmt.Sprintf("将口语化表述「%s」压缩为客观表达「%s」", rep.Old, rep.New))
		}
		parts = append(parts, "删除铺垫与情绪分句，保留全部事实锚点："+strings.Join(anchors, "、"))
		return compressed, changeType, strings.Join(parts, "；"), len(applied)
	case domain.StyleImprovement:
		neutral, applied := applyNeutral(source)
		if len(applied) > 0 {
			changeType = domain.ChangeSoftened
		} else {
			changeType = domain.ChangePreserved
		}
		parts := make([]string, 0, len(applied)+1)
		for _, rep := range applied {
			parts = append(parts, fmt.Sprintf("将主观表述「%s」改为客观描述「%s」，降低对抗感", rep.Old, rep.New))
		}
		parts = append(parts, "原样保留事实锚点："+strings.Join(anchors, "、"))
		return neutral, changeType, strings.Join(parts, "；"), len(applied)
	default: // fact_clear
		neutral, applied := applyNeutral(source)
		if len(applied) > 0 {
			changeType = domain.ChangeClarified
		} else {
			changeType = domain.ChangePreserved
		}
		parts := make([]string, 0, len(applied)+1)
		for _, rep := range applied {
			parts = append(parts, fmt.Sprintf("把不可核对的评价「%s」替换为可核对的事实表述「%s」", rep.Old, rep.New))
		}
		parts = append(parts, "按事实清晰要求保留时间、数量与专有名词锚点："+strings.Join(anchors, "、"))
		return neutral, changeType, strings.Join(parts, "；"), len(applied)
	}
}

func buildImpact(groups []factGroup) (string, []string) {
	var parts []string
	triggerIDs := make([]string, 0)
	add := func(condition bool, summary string, ids []string) {
		if !condition {
			return
		}
		parts = append(parts, summary)
		triggerIDs = append(triggerIDs, ids...)
	}
	allSource := ""
	for _, g := range groups {
		allSource += g.Source + "；"
	}
	add(strings.ContainsAny(allSource, "晚延迟") || strings.Contains(allSource, "延期"),
		"进度偏差已经影响后续排期", groupFactIDs(groups[0]))
	qualityIDs := make([]string, 0)
	for _, g := range groups {
		if strings.Contains(g.Source, "失败") || strings.Contains(g.Source, "投诉") ||
			strings.Contains(g.Source, "故障") || strings.Contains(g.Source, "追问") {
			qualityIDs = append(qualityIDs, groupFactIDs(g)...)
		}
	}
	add(len(qualityIDs) > 0, "质量与客户侧影响已经出现，需要闭环", uniqueStrings(qualityIDs))
	overtimeIDs := make([]string, 0)
	for _, g := range groups {
		if strings.Contains(g.Source, "加班") || strings.Contains(g.Source, "小时") {
			overtimeIDs = append(overtimeIDs, groupFactIDs(g)...)
		}
	}
	add(len(overtimeIDs) > 0, "关键节点依赖额外工时补齐，排期合理性需要关注", uniqueStrings(overtimeIDs))
	if len(parts) == 0 {
		return "", nil
	}
	return "综合上述事实，影响主要体现在：" + strings.Join(parts, "；") + "。", uniqueStrings(triggerIDs)
}

func hasExpectation(groups []factGroup) bool {
	for _, g := range groups {
		if strings.Contains(g.Source, "希望") || strings.Contains(g.Source, "建议") ||
			strings.Contains(g.Source, "以后") || strings.Contains(g.Source, "应当") || strings.Contains(g.Source, "应该") {
			return true
		}
	}
	return false
}

func groupFactIDs(g factGroup) []string {
	ids := make([]string, 0, len(g.Facts))
	for _, f := range g.Facts {
		ids = append(ids, f.ID)
	}
	return ids
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func recipientDesc(label string) string {
	if strings.TrimSpace(label) == "" {
		return "指定收件人"
	}
	return "「" + label + "」"
}

func styleLabel(value string) string {
	switch value {
	case domain.StyleFactClear:
		return "事实清晰"
	case domain.StyleImprovement:
		return "支持改进"
	case domain.StyleConcise:
		return "简洁直接"
	default:
		return value
	}
}

func catalogStyle(value string) (domain.Style, bool) {
	switch value {
	case domain.StyleFactClear, domain.StyleImprovement, domain.StyleConcise:
		return domain.Style{Value: value}, true
	default:
		return domain.Style{}, false
	}
}

// BuildFactReports 依据当前事实与分支约束，核对每个事实锚点在改写文本中的保留情况。
func BuildFactReports(sentences []domain.Sentence, facts []domain.Fact, constraints []domain.FactConstraint) []domain.FactReport {
	required := make(map[string]bool)
	for _, c := range constraints {
		required[c.FactID] = c.Required
	}
	constrained := len(constraints) > 0
	reports := make([]domain.FactReport, 0, len(facts))
	for _, fact := range facts {
		if constrained {
			if _, ok := required[fact.ID]; !ok {
				continue
			}
		}
		report := domain.FactReport{
			FactID:         fact.ID,
			Content:        fact.Content,
			Required:       !constrained || required[fact.ID],
			SentenceIDs:    []string{},
			MatchedAnchors: []string{},
			MissingAnchors: []string{},
		}
		hitSentences := make(map[string]bool)
		for _, anchor := range fact.Anchors {
			matched := false
			for _, s := range sentences {
				if containsAnchor(s.Text, anchor) {
					matched = true
					hitSentences[s.ID] = true
				}
			}
			if matched {
				report.MatchedAnchors = append(report.MatchedAnchors, anchor)
			} else {
				report.MissingAnchors = append(report.MissingAnchors, anchor)
			}
		}
		for _, s := range sentences {
			for _, fid := range s.FactIDs {
				if fid == fact.ID {
					hitSentences[s.ID] = true
				}
			}
		}
		for _, s := range sentences {
			if hitSentences[s.ID] {
				report.SentenceIDs = append(report.SentenceIDs, s.ID)
			}
		}
		if len(fact.Anchors) == 0 {
			report.Preserved = len(report.SentenceIDs) > 0
		} else {
			report.Preserved = len(report.MissingAnchors) == 0
		}
		reports = append(reports, report)
	}
	return reports
}

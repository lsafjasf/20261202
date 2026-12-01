package agenda

// MaterialKind describes a discussion material type and its base duration.
type MaterialKind struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	BaseMin int    `json:"baseMin"`
}

// ExtraBlock is an additional goal-specific agenda block.
type ExtraBlock struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Goal        string `json:"goal"`
	DurationMin int    `json:"durationMin"`
	// AttendeeBoost adds one minute per attendee above AttendeeThreshold.
	AttendeeThreshold int `json:"attendeeThreshold"`
}

// Goal is a meeting-goal preset that drives the mock planner.
type Goal struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	Description      string `json:"description"`
	PlannedMin       int    `json:"plannedMin"`
	OpeningTitle     string `json:"openingTitle"`
	OpeningGoal      string `json:"openingGoal"`
	OpeningMin       int    `json:"openingMin"`
	OpeningThreshold int    `json:"openingThreshold"`
	ClosingTitle     string `json:"closingTitle"`
	ClosingGoal      string `json:"closingGoal"`
	ClosingMin       int    `json:"closingMin"`
	ClosingThreshold int    `json:"closingThreshold"`
	// MaterialExtra is added to every material block for this goal.
	MaterialExtra int          `json:"materialExtra"`
	Extras        []ExtraBlock `json:"extras,omitempty"`
}

// MaterialKinds is the canonical material catalogue.
func MaterialKinds() []MaterialKind {
	return []MaterialKind{
		{ID: "doc", Label: "文档", BaseMin: 8},
		{ID: "sheet", Label: "表格", BaseMin: 10},
		{ID: "slides", Label: "演示文稿", BaseMin: 10},
		{ID: "link", Label: "链接资料", BaseMin: 6},
	}
}

var materialKindMap = func() map[string]MaterialKind {
	m := make(map[string]MaterialKind, len(MaterialKinds()))
	for _, k := range MaterialKinds() {
		m[k.ID] = k
	}
	return m
}()

// Goals returns the supported meeting-goal presets.
func Goals() []Goal {
	return []Goal{
		{
			ID:           "weekly",
			Label:        "每周进度同步",
			Description:  "同步进展、暴露风险、对齐本周计划",
			PlannedMin:   45,
			OpeningTitle: "开场：同步会议目标与议程",
			OpeningGoal:  "对齐本次同步的范围与预期产出，确认时间安排和发言规则。",
			OpeningMin:   5, OpeningThreshold: 4,
			ClosingTitle: "收尾：行动项、负责人与截止时间",
			ClosingGoal:  "确认每条行动项的负责人与截止时间，形成可跟踪的会议结论。",
			ClosingMin:   8, ClosingThreshold: 5,
			MaterialExtra: 0,
		},
		{
			ID:           "decision",
			Label:        "方案决策评审",
			Description:  "基于资料对比方案，做出明确决策",
			PlannedMin:   60,
			OpeningTitle: "开场：明确决策问题与判断标准",
			OpeningGoal:  "说清本次要决策的问题、约束条件和评判标准，避免讨论发散。",
			OpeningMin:   5, OpeningThreshold: 4,
			ClosingTitle: "决策：确认方案与后续责任人",
			ClosingGoal:  "在资料讨论基础上选定方案，明确决策结论、风险跟进人和时间点。",
			ClosingMin:   10, ClosingThreshold: 5,
			MaterialExtra: 3,
		},
		{
			ID:           "review",
			Label:        "资料评审",
			Description:  "逐份评审待讨论资料，收集修改意见",
			PlannedMin:   60,
			OpeningTitle: "开场：说明评审范围与通过标准",
			OpeningGoal:  "明确评审对象、评审维度和通过/修改标准，安排资料讲解顺序。",
			OpeningMin:   5, OpeningThreshold: 4,
			ClosingTitle: "评审结论：修改意见与通过方式",
			ClosingGoal:  "汇总每份资料的结论、修改项和复审安排，确认交付口径。",
			ClosingMin:   8, ClosingThreshold: 5,
			MaterialExtra: 2,
		},
		{
			ID:           "brainstorm",
			Label:        "头脑风暴",
			Description:  "围绕主题发散想法并收敛优先级",
			PlannedMin:   90,
			OpeningTitle: "开场：破冰与发散规则说明",
			OpeningGoal:  "营造安全发言氛围，说明发散阶段不评判、想法优先的规则。",
			OpeningMin:   8, OpeningThreshold: 5,
			ClosingTitle: "收敛：投票排序与下一步",
			ClosingGoal:  "对发散想法投票排序，选出优先推进项并指定下一步负责人。",
			ClosingMin:   12, ClosingThreshold: 6,
			MaterialExtra: 0,
			Extras: []ExtraBlock{
				{
					Key: "ideation", Kind: "extra",
					Title:       "发散讨论：围绕主题提出想法",
					Goal:        "结合资料与参会人经验，尽量多地提出候选想法，暂不做可行性评判。",
					DurationMin: 15, AttendeeThreshold: 4,
				},
			},
		},
	}
}

var goalMap = func() map[string]Goal {
	m := make(map[string]Goal, len(Goals()))
	for _, g := range Goals() {
		m[g.ID] = g
	}
	return m
}()

// ResolveGoal returns the preset for id, falling back to the first goal.
func ResolveGoal(id string) (Goal, bool) {
	g, ok := goalMap[id]
	return g, ok
}

// MaterialKindLabel returns the label for a kind id.
func MaterialKindLabel(kind string) string {
	if k, ok := materialKindMap[kind]; ok {
		return k.Label
	}
	return kind
}

// Package mock provides the deterministic local "model" used by the
// quality workbench. It performs no network access and always returns the
// same analysis for the same input, so demonstrations and tests are stable.
package mock

import (
	"fmt"
	"strings"
	"time"

	"csvquality/internal/model"
	"csvquality/internal/report"
)

// ModelName is the identifier reported to the UI and call log.
const ModelName = "local-mock-quality-v1"

// Model is the stateless local mock responder.
type Model struct{}

// New creates the mock model.
func New() *Model { return &Model{} }

// Name returns the model identifier.
func (m *Model) Name() string { return ModelName }

// InsightInput is the context for a per-issue explanation.
type InsightInput struct {
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Message   string         `json:"message"`
	FieldName string         `json:"fieldName"`
	Value     string         `json:"value"`
	Expected  string         `json:"expected"`
	Detail    map[string]any `json:"detail"`
}

// InsightOutput is the mock model response.
type InsightOutput struct {
	Model       string   `json:"model"`
	Op          string   `json:"op"`
	Text        string   `json:"text"`
	Suggestions []string `json:"suggestions"`
	Confidence  float64  `json:"confidence"`
	TokensIn    int      `json:"tokensIn"`
	TokensOut   int      `json:"tokensOut"`
	LatencyMS   int64    `json:"latencyMs"`
}

// Inspect produces a deterministic explanation and fix suggestions.
func (m *Model) Inspect(in InsightInput) InsightOutput {
	start := time.Now()
	tokensIn := len(in.Message) + len(in.FieldName) + len(in.Value) + 64
	var text string
	var suggestions []string
	switch in.Kind {
	case model.KindMissing:
		text = fmt.Sprintf("【本地 Mock 分析】字段「%s」在定位行存在缺失。缺失通常来自导入时的空单元格、未填写或使用了 NA/未知 等占位标记。建议先回源表核对该单元格；若业务允许为空，可在映射中确认该字段非必填后忽略，并填写审计理由。", in.FieldName)
		suggestions = []string{
			"回查原始 CSV 对应行的单元格，补齐真实值",
			"若该字段允许为空，批量忽略并记录理由",
			"在缺失规则的标记词表中补充业务占位符（如「暂无」）",
		}
	case model.KindDuplicate:
		text = fmt.Sprintf("【本地 Mock 分析】检测到重复记录：%s。重复一般由重复导入、合并表或主键未去重造成。建议用稳定主键（如客户ID）去重；若重复行确属不同业务记录，可忽略并注明依据。", in.Message)
		suggestions = []string{
			"按业务主键（如客户ID/订单号）保留最新一条",
			"检查是否重复导入同一文件",
			"确认后忽略重复项，忽略理由进入审计日志",
		}
	case model.KindFormat:
		text = fmt.Sprintf("【本地 Mock 分析】字段「%s」的值 %q 不符合规则要求：%s。这类异常多由手工录入、旧系统格式不一致或列类型迁移引起。可修正数据，或调整规则版本（如日期布局、正则）后只重跑该规则。", in.FieldName, truncate(in.Value, 40), in.Expected)
		suggestions = []string{
			"按期望格式修正该单元格",
			"若格式本身合法（如带分隔符的手机号），编辑规则配置并升级规则版本",
			"列重命名/类型迁移后复用同一稳定字段标识，忽略理由会保留",
		}
	case model.KindOutlier:
		bound := ""
		if v, ok := in.Detail["upperBound"]; ok {
			bound = fmt.Sprintf("正常区间约 [%v, %v]", in.Detail["lowerBound"], v)
		}
		text = fmt.Sprintf("【本地 Mock 分析】字段「%s」的数值 %q 偏离统计分布%s，属于疑似异常而非确定错误。IQR/Z-Score 只能提示，需结合业务判断：可能是真实大额订单，也可能是单位或录入错误。", in.FieldName, truncate(in.Value, 40), bound)
		suggestions = []string{
			"结合业务单据核对该数值",
			"若为真实极值，忽略并写明业务依据",
			"调整离群规则灵敏度（IQR k 或 Z 阈值）并升级规则版本",
		}
	default:
		text = "【本地 Mock 分析】该问题需要人工核对。"
		suggestions = []string{"查看定位信息并回源核对"}
	}
	out := InsightOutput{
		Model:       ModelName,
		Op:          "issue_insight",
		Text:        text,
		Suggestions: suggestions,
		Confidence:  0.86,
		TokensIn:    tokensIn,
		TokensOut:   len(text) / 2,
	}
	out.LatencyMS = time.Since(start).Milliseconds() + 18
	return out
}

// SummaryInput is the dataset-level context for a quality summary.
type SummaryInput struct {
	DatasetName string
	RowCount    int
	Counts      map[string]int
	Ignored     int
	ReranRules  int
	ReusedRules int
}

// SummaryOutput is the mock dataset summary.
type SummaryOutput struct {
	Model      string   `json:"model"`
	Op         string   `json:"op"`
	Text       string   `json:"text"`
	Priorities []string `json:"priorities"`
	TokensIn   int      `json:"tokensIn"`
	TokensOut  int      `json:"tokensOut"`
	LatencyMS  int64    `json:"latencyMs"`
}

// Summarize produces a deterministic prioritized quality brief.
func (m *Model) Summarize(in SummaryInput) SummaryOutput {
	start := time.Now()
	labels := map[string]string{
		model.KindMissing:   report.KindLabel(model.KindMissing),
		model.KindDuplicate: report.KindLabel(model.KindDuplicate),
		model.KindFormat:    report.KindLabel(model.KindFormat),
		model.KindOutlier:   report.KindLabel(model.KindOutlier),
	}
	var parts []string
	total := 0
	for _, k := range []string{model.KindMissing, model.KindDuplicate, model.KindFormat, model.KindOutlier} {
		c := in.Counts[k]
		total += c
		if c > 0 {
			parts = append(parts, fmt.Sprintf("%s %d 条", labels[k], c))
		}
	}
	text := fmt.Sprintf("【本地 Mock 质检摘要】数据集「%s」共 %d 行，当前发现 %d 个问题（%s），其中已忽略 %d 条。最近一次增量检查重跑 %d 条规则、复用 %d 条规则。建议优先处理重复记录与格式异常（通常可自动化修复），缺失值按字段重要性补齐，疑似异常数值结合业务确认后忽略或修正。",
		in.DatasetName, in.RowCount, total, strings.Join(parts, "、"), in.Ignored, in.ReranRules, in.ReusedRules)
	priorities := []string{}
	if in.Counts[model.KindDuplicate] > 0 {
		priorities = append(priorities, "先去重：重复记录数量少但影响统计，优先按主键处理")
	}
	if in.Counts[model.KindFormat] > 0 {
		priorities = append(priorities, "修格式：邮箱/手机号/日期/数值格式可批量清洗或升级规则")
	}
	if in.Counts[model.KindMissing] > 0 {
		priorities = append(priorities, "补缺失：定位到具体行列后回源补齐，或带理由忽略")
	}
	if in.Counts[model.KindOutlier] > 0 {
		priorities = append(priorities, "核异常：离群值需业务确认，避免误删真实大额数据")
	}
	if len(priorities) == 0 {
		priorities = append(priorities, "当前数据质量良好，可导出结果归档")
	}
	out := SummaryOutput{
		Model:      ModelName,
		Op:         "quality_summary",
		Text:       text,
		Priorities: priorities,
		TokensIn:   128 + total*4,
		TokensOut:  len(text) / 2,
	}
	out.LatencyMS = time.Since(start).Milliseconds() + 24
	return out
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

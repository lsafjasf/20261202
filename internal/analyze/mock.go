package analyze

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"gapanalysis/internal/model"
)

// MockModelName identifies the built-in local mock advisor. No network and no
// external dependency is involved; every call is recorded for audit.
const MockModelName = "local-mock-gap-advisor-v1"

// AdviceRequest is the structured prompt payload handed to the mock model.
type AdviceRequest struct {
	Kind           string
	TopicName      string
	Department     string
	Classification string
	Count          int
	Threshold      int
	Keywords       []string
	SampleTitles   []string
	ExcludedCount  int
	GapTopics      []string
	SparseTopics   []string
	Sufficient     int
}

// Advisor is the model boundary. The only implementation in this project is
// the local mock; a real model client could satisfy the same interface.
type Advisor interface {
	Advise(req AdviceRequest) model.Advice
	DrainCalls() []model.ModelCallRecord
}

// MockAdvisor generates rule-based, context-aware suggestions that mimic a
// model response while remaining fully deterministic and offline.
type MockAdvisor struct {
	mu    sync.Mutex
	calls []model.ModelCallRecord
	seq   int
}

// NewMockAdvisor creates a mock advisor.
func NewMockAdvisor() *MockAdvisor {
	return &MockAdvisor{calls: []model.ModelCallRecord{}}
}

// Advise builds a prompt preview and a templated Chinese suggestion.
func (m *MockAdvisor) Advise(req AdviceRequest) model.Advice {
	now := time.Now()
	prompt := buildPrompt(req)
	suggestion, actions := generate(req)
	tokens := estimateTokens(prompt + suggestion)
	latency := 9 + len(prompt)%23

	adv := model.Advice{
		Model:         MockModelName,
		Kind:          req.Kind,
		Suggestion:    suggestion,
		Actions:       actions,
		PromptPreview: truncate(prompt, 420),
		Tokens:        tokens,
		LatencyMS:     latency,
		GeneratedAt:   now,
	}

	m.mu.Lock()
	m.seq++
	m.calls = append(m.calls, model.ModelCallRecord{
		ID:        fmt.Sprintf("mc-%04d", m.seq),
		At:        now,
		Model:     MockModelName,
		Purpose:   purposeOf(req),
		Prompt:    prompt,
		Output:    suggestion,
		Tokens:    tokens,
		LatencyMS: latency,
	})
	m.mu.Unlock()

	return adv
}

// DrainCalls returns and clears buffered model call records.
func (m *MockAdvisor) DrainCalls() []model.ModelCallRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.calls
	m.calls = []model.ModelCallRecord{}
	return out
}

func purposeOf(req AdviceRequest) string {
	if req.Kind == "overall" {
		return "overall-gap-summary"
	}
	return "topic-gap-advice:" + req.Classification
}

func buildPrompt(req AdviceRequest) string {
	if req.Kind == "overall" {
		var b strings.Builder
		fmt.Fprintf(&b, "你是内容选题缺口分析助手。请对本轮全部计划主题做总体缺口分析：覆盖充分 %d 个；内容偏少 %s；完全缺失 %s。",
			req.Sufficient, joinOrDash(req.SparseTopics), joinOrDash(req.GapTopics))
		b.WriteString("请给出简短总体分析与 3 条可执行建议。")
		return b.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "你是内容选题缺口分析助手。部门=%s；主题=%s；分类=%s；",
		orDash(req.Department), req.TopicName, classificationLabel(req.Classification))
	fmt.Fprintf(&b, "已纳入文章=%d（充分阈值=%d）；关键词=%s；",
		req.Count, req.Threshold, strings.Join(req.Keywords, "、"))
	if len(req.SampleTitles) > 0 {
		fmt.Fprintf(&b, "覆盖样例标题：%s；", strings.Join(limitTitles(req.SampleTitles, 4), " / "))
	}
	if req.ExcludedCount > 0 {
		fmt.Fprintf(&b, "另有 %d 篇候选被运营排除；", req.ExcludedCount)
	}
	if req.Kind == "overall" {
		fmt.Fprintf(&b, "全局：充分=%d，偏少=%s，缺失=%s。",
			req.Sufficient, strings.Join(req.SparseTopics, "、"), strings.Join(req.GapTopics, "、"))
	}
	b.WriteString("请给出简短分析与 3 条可执行建议。")
	return b.String()
}

func generate(req AdviceRequest) (string, []string) {
	kw := strings.Join(uniqueNonEmpty(req.Keywords), "、")
	if kw == "" {
		kw = req.TopicName
	}
	switch req.Kind {
	case "overall":
		return overallSuggestion(req)
	default:
		return topicSuggestion(req, kw)
	}
}

func topicSuggestion(req AdviceRequest, kw string) (string, []string) {
	dept := orDefault(req.Department, "对应部门")
	switch req.Classification {
	case model.ClassMissing:
		s := fmt.Sprintf("「%s」当前没有任何已纳入的文章覆盖，属于完全缺失主题；关键词方向为 %s，建议由%s优先立项补内容。",
			req.TopicName, kw, dept)
		actions := []string{
			fmt.Sprintf("围绕「%s」拆解 2-3 个具体选题（场景/方法/案例各一）", req.TopicName),
			fmt.Sprintf("为关键词 %s 补充资料来源并建立选题卡片", kw),
			"先产出 1 篇深度文章验证读者反馈，再规划系列",
		}
		return s, actions
	case model.ClassSparse:
		s := fmt.Sprintf("「%s」仅有 %d 篇纳入文章，低于充分阈值 %d 篇，属于内容偏少；现有覆盖可作为基础，建议沿关键词 %s 做横向补齐。",
			req.TopicName, req.Count, req.Threshold, kw)
		actions := []string{
			fmt.Sprintf("基于已有标题延展 %d 篇同系列内容，补齐关键词 %s", req.Threshold-req.Count+1, kw),
			"把已有文章中的高频问题整理成 FAQ/清单类选题",
			fmt.Sprintf("与%s相关主题交叉引用，提升主题矩阵完整度", dept),
		}
		return s, actions
	case model.ClassSufficient:
		s := fmt.Sprintf("「%s」已有 %d 篇纳入文章（阈值 %d），覆盖充分；建议从“补数量”转向“提质量”，做系列化与跨部门联动。",
			req.TopicName, req.Count, req.Threshold)
		actions := []string{
			"梳理现有文章的内容矩阵，淘汰重复角度并更新过时数据",
			"将高阅读文章改编为合集、图谱或工具类资产",
			"联合相关部门做跨主题专题，扩大覆盖纵深",
		}
		return s, actions
	default:
		return "该主题已标记为不适用，不参与缺口计算。", []string{"如业务范围变化，可在主题治理中恢复该主题"}
	}
}

func overallSuggestion(req AdviceRequest) (string, []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "本轮分析覆盖 %d 个生效主题：覆盖充分 %d 个；", req.Sufficient+len(req.SparseTopics)+len(req.GapTopics), req.Sufficient)
	if len(req.SparseTopics) > 0 {
		fmt.Fprintf(&b, "内容偏少 %s；", strings.Join(req.SparseTopics, "、"))
	}
	if len(req.GapTopics) > 0 {
		fmt.Fprintf(&b, "完全缺失 %s。", strings.Join(req.GapTopics, "、"))
	} else {
		b.WriteString("无完全缺失主题。")
	}
	b.WriteString("建议优先补齐缺失主题、并为偏少主题各增加 1-2 篇，同时保留充分主题的更新节奏。")
	actions := []string{
		fmt.Sprintf("本周优先立项缺失主题：%s", joinOrDash(req.GapTopics)),
		fmt.Sprintf("为偏少主题安排补充内容：%s", joinOrDash(req.SparseTopics)),
		"对排除/不适用项核对依据，避免范围误判影响结论",
	}
	return b.String(), actions
}

func classificationLabel(c string) string {
	switch c {
	case model.ClassSufficient:
		return "覆盖充分"
	case model.ClassSparse:
		return "内容偏少"
	case model.ClassMissing:
		return "完全缺失"
	case model.ClassNA:
		return "不适用"
	default:
		return c
	}
}

func estimateTokens(s string) int {
	// Rough mock token estimate: Chinese chars count ~1 token each, ASCII ~4 chars/token.
	tokens := 0
	for _, r := range s {
		if r > 0x2E80 {
			tokens++
		}
	}
	tokens += len(s) / 4
	if tokens < 1 {
		tokens = 1
	}
	return tokens
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func limitTitles(titles []string, n int) []string {
	if len(titles) <= n {
		return titles
	}
	return titles[:n]
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未分配部门"
	}
	return s
}

func orDefault(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func joinOrDash(in []string) string {
	if len(in) == 0 {
		return "无"
	}
	return strings.Join(in, "、")
}

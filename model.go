package main

import (
	"strings"
	"time"
)

// 本文件是本地 mock 模型:用规则从任务更新和会议摘要中
// 识别延期、依赖、资源三类风险,并给出等级与建议动作。
// 真实环境中可替换为 LLM 调用,接口保持不变。

type IngestInput struct {
	Kind string `json:"kind"` // task_update | meeting_summary
	Ref  string `json:"ref"`  // 来源标识
	Text string `json:"text"`
	At   string `json:"at"` // RFC3339,可选,缺省为当前时间
}

type rule struct {
	category   string
	keywords   []string
	suggestion string
}

var rules = []rule{
	{
		category:   "delay",
		keywords:   []string{"延期", "推迟", "延迟", "赶不上", "延误", "delay"},
		suggestion: "重新评估排期并同步相关方,必要时调整里程碑。",
	},
	{
		category:   "dependency",
		keywords:   []string{"依赖", "阻塞", "等待", "卡住", "blocked", "对方未交付"},
		suggestion: "升级依赖方沟通,明确交付时间并准备备选方案。",
	},
	{
		category:   "resource",
		keywords:   []string{"人手不足", "资源紧张", "离职", "请假", "借调", "超负荷"},
		suggestion: "盘点人力缺口,协调增援或缩减本期范围。",
	},
}

var highWords = []string{"严重", "紧急", "重大影响", "无法交付", "全部"}
var lowWords = []string{"轻微", "可能", "风险较小", "观察"}

// analyze 是 mock 模型的入口:按句子扫描关键词,产出风险列表。
func analyze(in IngestInput) []Risk {
	at := time.Now()
	if in.At != "" {
		if t, err := time.Parse(time.RFC3339, in.At); err == nil {
			at = t
		}
	}
	source := in.Kind
	if source != "task_update" && source != "meeting_summary" {
		source = "task_update"
	}

	var out []Risk
	for _, sent := range splitSentences(in.Text) {
		for _, rl := range rules {
			if !containsAny(sent, rl.keywords) {
				continue
			}
			level := "medium"
			switch {
			case containsAny(sent, highWords):
				level = "high"
			case containsAny(sent, lowWords):
				level = "low"
			}
			out = append(out, Risk{
				Title:      titleOf(sent),
				Category:   rl.category,
				Suggestion: rl.suggestion,
				Signals: []Signal{{
					Source:   source,
					Ref:      in.Ref,
					Level:    level,
					Evidence: sent,
					At:       at,
				}},
			})
			break // 一句话只归入最匹配的一个类别
		}
	}
	return out
}

func splitSentences(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == '。' || r == '!' || r == '！' || r == '?' || r == '？' || r == '\n' || r == ';' || r == '；'
	})
	var out []string
	for _, f := range fields {
		if s := strings.TrimSpace(f); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// titleOf 截取句子前 24 个字符作为风险标题。
func titleOf(sent string) string {
	r := []rune(sent)
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return sent
}

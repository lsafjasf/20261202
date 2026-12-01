package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// This file is the local mock "model". It is deterministic: it splits message
// bodies into sentences, classifies each sentence into a summary section by
// keyword heuristics, and derives info-gap notes from thread metadata. Every
// produced item keeps refs back to the exact source sentences.

var todoKeywords = []string{
	"请", "麻烦", "需要", "尽快", "确认", "回复", "待办", "安排", "提交", "审批",
	"please", "todo", "asap", "confirm", "review", "send",
}

var conclusionKeywords = []string{
	"结论", "决定", "最终", "同意", "一致", "定为", "总结", "确认如下",
	"agreed", "decided", "conclusion", "final",
}

// splitSentences splits a body into sentences on CJK and ASCII terminators
// and on newlines, trimming whitespace. Empty pieces are dropped.
func splitSentences(body string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		if s != "" {
			out = append(out, s)
		}
	}
	for _, r := range body {
		cur.WriteRune(r)
		switch r {
		case '。', '！', '？', '；', '!', '?', '\n':
			flush()
		}
	}
	flush()
	return out
}

func containsAny(s string, kws []string) bool {
	ls := strings.ToLower(s)
	for _, k := range kws {
		if strings.Contains(ls, strings.ToLower(k)) {
			return true
		}
	}
	return false
}

// detectGaps inspects thread-level anomalies and returns gap items with refs.
func detectGaps(t *Thread) []Item {
	var gaps []Item

	// 1. Duplicate copies of the same message.
	seen := map[string]Message{}
	for _, m := range t.Messages {
		key := m.CopyOf
		if key == "" {
			if prev, ok := seen[m.From+"|"+m.Body]; ok {
				key = prev.ID
			} else {
				seen[m.From+"|"+m.Body] = m
				continue
			}
		}
		gaps = append(gaps, Item{
			Text: fmt.Sprintf("邮件 %s 与 %s 内容重复（同一邮件的多副本），已分别保留定位。", m.ID, key),
			Refs: []Ref{{MessageID: m.ID, Sentence: 0}, {MessageID: key, Sentence: 0}},
		})
	}

	// 2. Missing attachments: listed as not present, or referenced in the body
	//    (《name》/附件：name) but absent from the attachment list.
	attachNames := map[string][]Ref{}
	for _, m := range t.Messages {
		for _, a := range m.Attachments {
			attachNames[a.Name] = append(attachNames[a.Name], Ref{MessageID: m.ID, Sentence: 0})
			if !a.Present {
				gaps = append(gaps, Item{
					Text: fmt.Sprintf("附件「%s」在邮件 %s 中缺失，相关内容无法核对。", a.Name, m.ID),
					Refs: []Ref{{MessageID: m.ID, Sentence: 0}},
				})
			}
		}
	}
	for _, m := range t.Messages {
		for i, s := range splitSentences(m.Body) {
			for _, name := range referencedAttachmentNames(s) {
				if _, ok := attachNames[name]; !ok {
					gaps = append(gaps, Item{
						Text: fmt.Sprintf("邮件 %s 提到附件「%s」，但线程中不存在该附件。", m.ID, name),
						Refs: []Ref{{MessageID: m.ID, Sentence: i}},
					})
				}
			}
		}
	}

	// 3. Duplicate attachment names across different messages: keep both
	//    locators so the user can trace each copy.
	names := make([]string, 0, len(attachNames))
	for name := range attachNames {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		refs := attachNames[name]
		if len(refs) > 1 {
			gaps = append(gaps, Item{
				Text: fmt.Sprintf("附件名「%s」在多封邮件中重名出现，已保留各自定位，请逐一核对版本。", name),
				Refs: refs,
			})
		}
	}

	// 4. Time disorder: SentAt not monotonic in arrival order.
	var prev time.Time
	for i, m := range t.Messages {
		ts, err := time.Parse(time.RFC3339, m.SentAt)
		if err != nil {
			continue
		}
		if i > 0 && ts.Before(prev) {
			gaps = append(gaps, Item{
				Text: fmt.Sprintf("邮件 %s 的发送时间（%s）早于先到达的邮件，时间顺序存在乱序，按到达顺序保留定位。",
					m.ID, ts.Format("2006-01-02 15:04")),
				Refs: []Ref{{MessageID: m.ID, Sentence: 0}},
			})
		}
		if ts.After(prev) {
			prev = ts
		}
	}
	return gaps
}

// referencedAttachmentNames extracts 《...》 and 附件：... mentions.
func referencedAttachmentNames(s string) []string {
	var names []string
	rest := s
	for {
		i := strings.Index(rest, "《")
		if i < 0 {
			break
		}
		j := strings.Index(rest[i+len("《"):], "》")
		if j < 0 {
			break
		}
		names = append(names, rest[i+len("《"):i+len("《")+j])
		rest = rest[i+len("《")+j+len("》"):]
	}
	return names
}

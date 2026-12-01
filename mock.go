package main

import (
	"strings"
)

// MockExtract 模拟本地模型：从讨论记录文本中提取选项、观点、最终决定与待跟进动作。
// 约定的轻量格式（均为可选，未识别到的行归入观点）：
//
//	选项A：重写日记存储        -> 选项
//	张三：我支持方案A，因为…   -> 观点（自动判断立场，保留提出人）
//	决定：采用方案A            -> 最终决定
//	决定人：李四               -> 决定人
//	行动：迁移数据 @王五 截止:2026-12-10  -> 待跟进动作
func MockExtract(topic, title, text string) *Record {
	r := &Record{Topic: topic, Title: title}
	seq := 0
	next := func(prefix string) string { seq++; return prefix + "-" + itoa(seq) }

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		head, body, ok := splitHead(line)
		switch {
		case ok && isOptionHead(head):
			r.Options = append(r.Options, Option{ID: next("opt"), Title: head, Description: body})
		case ok && isDecisionHead(head):
			r.Decision = body
		case ok && isDeciderHead(head):
			r.DecidedBy = body
		case ok && isActionHead(head):
			r.Actions = append(r.Actions, parseAction(next("act"), body))
		default:
			r.Viewpoints = append(r.Viewpoints, parseViewpoint(next("vp"), line))
		}
	}
	return r
}

func splitHead(line string) (head, body string, ok bool) {
	for _, sep := range []string{"：", ":"} {
		if i := strings.Index(line, sep); i > 0 {
			return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+len(sep):]), true
		}
	}
	return "", "", false
}

func isOptionHead(h string) bool {
	return strings.HasPrefix(h, "选项") || strings.HasPrefix(h, "方案")
}

func isDecisionHead(h string) bool {
	return h == "决定" || h == "最终决定" || h == "结论" || h == "决策"
}

func isDeciderHead(h string) bool {
	return h == "决定人" || h == "决策人"
}

func isActionHead(h string) bool {
	return h == "行动" || h == "待办" || h == "跟进" || h == "待跟进"
}

// parseAction 解析 "任务描述 @负责人 截止:2026-12-10"。
func parseAction(id, body string) Action {
	a := Action{ID: id, Task: body, Status: "open"}
	if i := strings.LastIndex(body, "@"); i >= 0 {
		a.Task = strings.TrimSpace(body[:i])
		rest := strings.TrimSpace(body[i+1:])
		if j := strings.IndexAny(rest, " ，,;；"); j >= 0 {
			a.Owner = rest[:j]
			rest = strings.TrimSpace(rest[j+1:])
		} else {
			a.Owner = rest
			rest = ""
		}
		if k := strings.Index(rest, "截止"); k >= 0 {
			due := strings.TrimLeft(rest[k+len("截止"):], ":： ")
			a.Due = strings.TrimSpace(due)
		}
	}
	return a
}

// parseViewpoint 解析 "提出人：内容" 并按关键词判断立场；无提出人时记为"未署名"。
func parseViewpoint(id, line string) Viewpoint {
	vp := Viewpoint{ID: id, Proposer: "未署名", Stance: StanceNeutral, Content: line}
	if head, body, ok := splitHead(line); ok && len([]rune(head)) <= 8 && body != "" {
		vp.Proposer = head
		vp.Content = body
	}
	c := vp.Content
	switch {
	case containsAny(c, "反对", "不同意", "不赞成", "保留意见", "异议", "风险太大"):
		vp.Stance = StanceOppose
	case containsAny(c, "支持", "同意", "赞成", "认可"):
		vp.Stance = StanceSupport
	}
	return vp
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

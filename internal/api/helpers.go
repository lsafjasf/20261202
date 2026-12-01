package api

import (
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gapanalysis/internal/analyze"
	"gapanalysis/internal/model"
	webassets "gapanalysis/web"
)

func itoa(n int) string { return strconv.Itoa(n) }

// nextID allocates a readable sequential ID with the given prefix by scanning
// existing IDs of the form "<prefix>-<number>".
func nextID(st *model.State, prefix string) string {
	max := 0
	consider := func(id string) {
		p := prefix + "-"
		if !strings.HasPrefix(id, p) {
			return
		}
		n, err := strconv.Atoi(strings.TrimPrefix(id, p))
		if err == nil && n > max {
			max = n
		}
	}
	for _, a := range st.Articles {
		consider(a.ID)
	}
	for _, t := range st.Topics {
		consider(t.ID)
	}
	for _, op := range st.MergeOps {
		consider(op.ID)
	}
	for _, op := range st.SplitOps {
		consider(op.ID)
	}
	return prefix + "-" + fmtSeq(max+1)
}

func fmtSeq(n int) string {
	if n < 10000 {
		return strings.Repeat("0", 4-len(strconv.Itoa(n))) + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// topicLine is one parsed planned-topic import row.
type topicLine struct {
	Name       string
	Department string
	Keywords   []string
}

// parseTopicLines accepts formats:
//
//	主题名称
//	部门 | 主题名称
//	部门 | 主题名称 | 关键词1,关键词2
//	部门:主题名称 | 关键词...
//
// Keywords may be separated by commas (ASCII/Chinese), semicolons or顿号.
func parseTopicLines(text string) []topicLine {
	out := []topicLine{}
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		department, name, kwText := "", line, ""
		if strings.Contains(line, "|") {
			parts := splitPipe(line)
			if len(parts) >= 2 {
				department = strings.TrimSpace(parts[0])
				name = strings.TrimSpace(parts[1])
			}
			if len(parts) >= 3 {
				kwText = strings.TrimSpace(strings.Join(parts[2:], " "))
			}
		} else if idx := strings.IndexAny(line, ":："); idx > 0 && idx < len(line)-1 {
			department = strings.TrimSpace(line[:idx])
			rest := strings.TrimSpace(line[idx+1:])
			if strings.Contains(rest, "|") {
				segs := splitPipe(rest)
				name = strings.TrimSpace(segs[0])
				if len(segs) > 1 {
					kwText = strings.Join(segs[1:], " ")
				}
			} else {
				name = rest
			}
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		kws := splitKeywords(kwText)
		if department == "" {
			department = "未分配部门"
		}
		out = append(out, topicLine{Name: name, Department: department, Keywords: kws})
	}
	return out
}

func splitPipe(line string) []string {
	parts := strings.Split(line, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func splitKeywords(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	for _, sep := range []string{"，", "、", ";", "；", ",", "/"} {
		text = strings.ReplaceAll(text, sep, ",")
	}
	parts := strings.Split(text, ",")
	out := []string{}
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		out = append(out, p)
	}
	return out
}

// parseTitleLines splits article import text into non-empty trimmed titles.
func parseTitleLines(text string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range strings.Split(text, "\n") {
		t := strings.TrimSpace(raw)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		key := analyze.NormalizeTitle(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

func nowPtr() *time.Time {
	t := time.Now()
	return &t
}

// frontendHandler serves the embedded native frontend with no external deps.
func frontendHandler() http.Handler {
	sub, err := fs.Sub(webassets.FS, ".")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(sub))
}

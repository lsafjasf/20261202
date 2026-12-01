package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// GET /api/export?topic=&format=json|md|csv 导出（可按主题过滤）当前有效记录。
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	recs := s.store.List(q.Get("topic"), StatusActive)
	switch q.Get("format") {
	case "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="decisions.md"`)
		for _, rec := range recs {
			fmt.Fprintf(w, "## [%s] %s（v%d）\n\n", rec.Topic, rec.Title, rec.Version)
			fmt.Fprintf(w, "- 最终决定：%s（决定人：%s）\n", rec.Decision, rec.DecidedBy)
			fmt.Fprintln(w, "- 选项：")
			for _, o := range rec.Options {
				fmt.Fprintf(w, "  - %s：%s\n", o.Title, o.Description)
			}
			fmt.Fprintln(w, "- 观点：")
			for _, vp := range rec.Viewpoints {
				fmt.Fprintf(w, "  - %s（%s）：%s\n", vp.Proposer, stanceLabel(vp.Stance), vp.Content)
			}
			fmt.Fprintln(w, "- 待跟进：")
			for _, a := range rec.Actions {
				fmt.Fprintf(w, "  - [%s] %s @%s 截止:%s\n", a.Status, a.Task, a.Owner, a.Due)
			}
			fmt.Fprintln(w)
		}
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="decisions.csv"`)
		cw := csv.NewWriter(w)
		cw.Write([]string{"主题", "标题", "版本", "最终决定", "决定人", "观点提出人", "观点立场", "观点内容", "待跟进", "负责人", "截止"})
		for _, rec := range recs {
			for _, vp := range rec.Viewpoints {
				cw.Write([]string{rec.Topic, rec.Title, fmt.Sprint(rec.Version), rec.Decision, rec.DecidedBy,
					vp.Proposer, stanceLabel(vp.Stance), vp.Content, "", "", ""})
			}
			for _, a := range rec.Actions {
				cw.Write([]string{rec.Topic, rec.Title, fmt.Sprint(rec.Version), rec.Decision, rec.DecidedBy,
					"", "", "", a.Task, a.Owner, a.Due})
			}
		}
		cw.Flush()
	default:
		w.Header().Set("Content-Disposition", `attachment; filename="decisions.json"`)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.Encode(recs)
	}
}

func stanceLabel(s string) string {
	switch s {
	case StanceSupport:
		return "支持"
	case StanceOppose:
		return "异议"
	default:
		return "中立"
	}
}

var _ = strings.TrimSpace

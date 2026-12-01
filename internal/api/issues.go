package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"csvquality/internal/model"
	"csvquality/internal/quality"
	"csvquality/internal/report"
)

type issueListResponse struct {
	Items    []*model.Issue `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
	Counts   issueCounts    `json:"counts"`
}

func (s *Server) handleListIssues(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	stateFilter := strings.TrimSpace(q.Get("state"))
	query := strings.ToLower(strings.TrimSpace(q.Get("q")))
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	s.readJSON(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		var items []*model.Issue
		for _, iss := range ds.Issues {
			if !matchIssueFilter(iss, kind, stateFilter, query) {
				continue
			}
			items = append(items, iss)
		}
		sortIssuesPage(items)
		total := len(items)
		start := (page - 1) * pageSize
		end := start + pageSize
		if start > total {
			start = total
		}
		if end > total {
			end = total
		}
		pageItems := items[start:end]
		return issueListResponse{
			Items: pageItems, Total: total, Page: page, PageSize: pageSize,
			Counts: countIssues(ds),
		}, nil
	})
}

func matchIssueFilter(iss *model.Issue, kind, stateFilter, query string) bool {
	if kind != "" && kind != "all" && iss.Kind != kind {
		return false
	}
	switch stateFilter {
	case "", "open":
		if iss.State == model.IssueResolved {
			return false
		}
	case "all":
		// no state restriction
	case model.IssueActive, model.IssueIgnored, model.IssueResolved:
		if iss.State != stateFilter {
			return false
		}
	default:
		if iss.State != stateFilter {
			return false
		}
	}
	if query != "" {
		hay := strings.ToLower(strings.Join([]string{
			iss.Key, iss.FieldName, iss.ColumnName, iss.Value, iss.Message, iss.Title, iss.RowID,
		}, " "))
		if !strings.Contains(hay, query) {
			return false
		}
	}
	return true
}

var severityRank = map[string]int{"high": 0, "medium": 1, "low": 2}

func sortIssuesPage(items []*model.Issue) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if severityRank[a.Severity] != severityRank[b.Severity] {
			return severityRank[a.Severity] < severityRank[b.Severity]
		}
		if a.LineNo != b.LineNo {
			return a.LineNo < b.LineNo
		}
		if a.ColumnIndex != b.ColumnIndex {
			return a.ColumnIndex < b.ColumnIndex
		}
		return a.Key < b.Key
	})
}

type ignoreRequest struct {
	Reason string `json:"reason"`
	Actor  string `json:"actor"`
}

func (s *Server) handleIgnoreIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	key := r.PathValue("key")
	var req ignoreRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		writeAPIError(w, http.StatusBadRequest, "忽略必须填写理由，理由会进入审计日志")
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		iss, err := quality.IgnoreIssue(ds, key, req.Reason, actorFrom(r, req.Actor), "single", now)
		if err != nil {
			return nil, mapQualityError(err)
		}
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "issue_ignore", TargetType: "issue", TargetID: key,
			Summary: "忽略" + report.KindLabel(iss.Kind) + "问题：" + issueLocation(iss) + "；理由：" + req.Reason,
			Reason:  req.Reason,
			Detail: map[string]any{
				"kind": iss.Kind, "ruleId": iss.RuleID, "fieldId": iss.FieldID,
				"fieldName": iss.FieldName, "lineNo": iss.LineNo, "rowId": iss.RowID, "scope": "single",
			},
		})
		return map[string]any{"issue": iss, "counts": countIssues(ds)}, nil
	})
}

func (s *Server) handleUnignoreIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	key := r.PathValue("key")
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		iss, err := quality.UnignoreIssue(ds, key, now)
		if err != nil {
			return nil, mapQualityError(err)
		}
		prevReason := ""
		if iss.Ignored != nil {
			prevReason = iss.Ignored.Reason
		}
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, ""),
			Action: "issue_unignore", TargetType: "issue", TargetID: key,
			Summary: "取消忽略" + report.KindLabel(iss.Kind) + "问题：" + issueLocation(iss),
			Detail:  map[string]any{"kind": iss.Kind, "previousReason": prevReason},
		})
		return map[string]any{"issue": iss, "counts": countIssues(ds)}, nil
	})
}

type bulkIgnoreRequest struct {
	Keys   []string `json:"keys"`
	Reason string   `json:"reason"`
	Actor  string   `json:"actor"`
}

func (s *Server) handleBulkIgnore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req bulkIgnoreRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		writeAPIError(w, http.StatusBadRequest, "批量忽略必须填写统一理由")
		return
	}
	if len(req.Keys) == 0 {
		writeAPIError(w, http.StatusBadRequest, "未选择任何问题")
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		ignored, missing, err := quality.BulkIgnore(ds, req.Keys, req.Reason, actorFrom(r, req.Actor), now)
		if err != nil {
			return nil, httpError(http.StatusBadRequest, err.Error())
		}
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "issue_ignore_bulk", TargetType: "issue", TargetID: "bulk-" + strconv.Itoa(len(req.Keys)),
			Summary: "批量忽略 " + strconv.Itoa(ignored) + " 个问题；统一理由：" + req.Reason,
			Reason:  req.Reason,
			Detail:  map[string]any{"requested": len(req.Keys), "ignored": ignored, "missing": missing, "keys": req.Keys},
		})
		return map[string]any{"ignored": ignored, "missing": missing, "counts": countIssues(ds)}, nil
	})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "" {
		format = report.FormatCSV
	}
	scope := r.URL.Query().Get("scope")
	includeResolved := scope == "all"
	var payload []byte
	var filename string
	var issueCount int
	s.store.Read(func(st *model.State) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return
		}
		payload, filename, err = report.Export(ds, report.Options{Format: format, IncludeResolved: includeResolved})
		if err == nil {
			for _, iss := range ds.Issues {
				if includeResolved || iss.State != model.IssueResolved {
					issueCount++
				}
			}
		}
	})
	if payload == nil {
		writeAPIError(w, http.StatusNotFound, "数据集不存在或导出失败")
		return
	}
	scopeLabel := "当前有效"
	if includeResolved {
		scopeLabel = "含已消失"
	}
	_ = s.store.Update(func(st *model.State) error {
		if _, err := datasetFromState(st, id); err == nil {
			st.AddAudit(model.AuditEvent{
				At: s.now(), DatasetID: id, Actor: actorFrom(r, ""),
				Action: "export", TargetType: "dataset", TargetID: id,
				Summary: "导出" + strings.ToUpper(format) + " 结果（" + itoa(issueCount) + " 条问题，" + scopeLabel + "）：" + filename,
				Detail:  map[string]any{"format": format, "includeResolved": includeResolved, "count": issueCount, "filename": filename},
			})
		}
		return nil
	})
	contentType := "text/csv; charset=utf-8"
	if format == report.FormatJSON {
		contentType = "application/json; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func mapQualityError(err error) error {
	switch {
	case err == quality.ErrIssueNotFound:
		return httpError(http.StatusNotFound, err.Error())
	case err == quality.ErrIssueResolved:
		return httpError(http.StatusConflict, err.Error())
	default:
		return httpError(http.StatusBadRequest, err.Error())
	}
}

func issueLocation(iss *model.Issue) string {
	if iss.FieldName != "" {
		return "字段「" + iss.FieldName + "」CSV 第 " + strconv.Itoa(iss.LineNo) + " 行"
	}
	return "CSV 第 " + strconv.Itoa(iss.LineNo) + " 行"
}

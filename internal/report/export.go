// Package report builds export artifacts (CSV/JSON) for quality issues.
package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"csvquality/internal/model"
)

// FormatCSV and FormatJSON are the supported export formats.
const (
	FormatCSV  = "csv"
	FormatJSON = "json"
)

// Options controls export scope.
type Options struct {
	Format string
	// IncludeResolved includes issues no longer detected. Default exports
	// current findings (active + ignored).
	IncludeResolved bool
}

// Export returns the file bytes and suggested download filename.
func Export(ds *model.Dataset, opts Options) ([]byte, string, error) {
	issues := orderedIssues(ds, opts.IncludeResolved)
	switch strings.ToLower(opts.Format) {
	case FormatCSV:
		return toCSV(ds, issues)
	case FormatJSON:
		return toJSON(ds, issues)
	default:
		return nil, "", fmt.Errorf("不支持的导出格式: %s", opts.Format)
	}
}

func orderedIssues(ds *model.Dataset, includeResolved bool) []*model.Issue {
	var out []*model.Issue
	for _, iss := range ds.Issues {
		if !includeResolved && iss.State == model.IssueResolved {
			continue
		}
		out = append(out, iss)
	}
	sortIssues(out)
	return out
}

func sortIssues(items []*model.Issue) {
	severityRank := map[string]int{"high": 0, "medium": 1, "low": 2}
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			if lessIssue(items[j], items[j-1], severityRank) {
				items[j], items[j-1] = items[j-1], items[j]
			} else {
				break
			}
		}
	}
}

func lessIssue(a, b *model.Issue, sev map[string]int) bool {
	if sev[a.Severity] != sev[b.Severity] {
		return sev[a.Severity] < sev[b.Severity]
	}
	if a.LineNo != b.LineNo {
		return a.LineNo < b.LineNo
	}
	if a.ColumnIndex != b.ColumnIndex {
		return a.ColumnIndex < b.ColumnIndex
	}
	return a.Key < b.Key
}

func toCSV(ds *model.Dataset, issues []*model.Issue) ([]byte, string, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf") // UTF-8 BOM for Excel
	w := csv.NewWriter(&buf)
	header := []string{
		"问题ID", "问题类别", "状态", "严重度", "规则ID", "规则名称", "规则版本",
		"稳定字段ID", "字段名称", "CSV列名", "数据行序号", "CSV物理行号",
		"原始值", "问题标题", "问题描述", "期望格式/处理建议",
		"忽略理由", "忽略人", "忽略时间", "首次发现时间", "最近发现时间",
	}
	if err := w.Write(header); err != nil {
		return nil, "", err
	}
	rules := map[string]*model.Rule{}
	for _, r := range ds.Rules {
		rules[r.ID] = r
	}
	for _, iss := range issues {
		ruleName := iss.RuleID
		if r, ok := rules[iss.RuleID]; ok {
			ruleName = r.Name
		}
		row := []string{
			iss.Key,
			KindLabel(iss.Kind),
			StateLabel(iss.State),
			SeverityLabel(iss.Severity),
			iss.RuleID,
			ruleName,
			fmt.Sprintf("v%d", iss.RuleVersion),
			iss.FieldID,
			iss.FieldName,
			iss.ColumnName,
			fmt.Sprintf("%d", iss.RowIndex+1),
			fmt.Sprintf("%d", iss.LineNo),
			iss.Value,
			iss.Title,
			iss.Message,
			iss.Expected,
			ignoreReason(iss),
			ignoreActor(iss),
			ignoreAt(iss),
			formatTime(iss.FirstSeenAt),
			formatTime(iss.LastSeenAt),
		}
		if err := w.Write(row); err != nil {
			return nil, "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf("quality-issues-%s-%s.csv", ds.ID, time.Now().Format("20060102-150405"))
	return buf.Bytes(), name, nil
}

type jsonExport struct {
	DatasetID   string         `json:"datasetId"`
	DatasetName string         `json:"datasetName"`
	ExportedAt  time.Time      `json:"exportedAt"`
	Count       int            `json:"count"`
	Issues      []*model.Issue `json:"issues"`
}

func toJSON(ds *model.Dataset, issues []*model.Issue) ([]byte, string, error) {
	payload := jsonExport{
		DatasetID:   ds.ID,
		DatasetName: ds.Name,
		ExportedAt:  time.Now().UTC(),
		Count:       len(issues),
		Issues:      issues,
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf("quality-issues-%s-%s.json", ds.ID, time.Now().Format("20060102-150405"))
	return b, name, nil
}

// KindLabel returns the Chinese category label.
func KindLabel(kind string) string {
	switch kind {
	case model.KindMissing:
		return "缺失值"
	case model.KindDuplicate:
		return "重复记录"
	case model.KindFormat:
		return "格式异常"
	case model.KindOutlier:
		return "疑似异常数值"
	default:
		return kind
	}
}

// StateLabel returns the Chinese lifecycle label.
func StateLabel(state string) string {
	switch state {
	case model.IssueActive:
		return "待处理"
	case model.IssueIgnored:
		return "已忽略"
	case model.IssueResolved:
		return "已消失"
	default:
		return state
	}
}

// SeverityLabel returns the Chinese severity label.
func SeverityLabel(sev string) string {
	switch sev {
	case "high":
		return "高"
	case "medium":
		return "中"
	case "low":
		return "低"
	default:
		return sev
	}
}

func ignoreReason(iss *model.Issue) string {
	if iss.Ignored != nil {
		return iss.Ignored.Reason
	}
	return ""
}

func ignoreActor(iss *model.Issue) string {
	if iss.Ignored != nil {
		return iss.Ignored.Actor
	}
	return ""
}

func ignoreAt(iss *model.Issue) string {
	if iss.Ignored != nil {
		return formatTime(iss.Ignored.At)
	}
	return ""
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

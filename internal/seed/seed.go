// Package seed builds the first-run demo workspace from the bundled
// sample CSV. The demo already contains planted issues of every kind and
// one audited ignore decision.
package seed

import (
	"fmt"
	"strings"
	"time"

	"csvquality/internal/csvx"
	"csvquality/internal/mock"
	"csvquality/internal/model"
	"csvquality/internal/quality"
	"csvquality/web"
)

// DemoDatasetID is the stable ID of the seeded workspace.
const DemoDatasetID = "ds_demo"

// BuildDemo constructs a fully checked demo state.
func BuildDemo() *model.State {
	now := time.Now().UTC()
	st := model.NewState()

	table, err := csvx.Parse(strings.NewReader(web.SampleCSV()))
	if err != nil {
		panic("seed sample csv: " + err.Error())
	}

	rev := &model.Revision{
		ID:         "rev_demo_0001",
		Filename:   "客户订单示例.csv",
		UploadedAt: now,
		Header:     append([]string{}, table.Header...),
		RowCount:   len(table.Records),
		SHA256:     quality.HashString("header:"+strings.Join(table.Header, "\x1f"), "rows:"+fmt.Sprint(table.Records)),
	}
	for i, rec := range table.Records {
		lineNo := i + 2
		if i < len(table.Lines) && table.Lines[i] > 0 {
			lineNo = table.Lines[i]
		}
		rev.Rows = append(rev.Rows, model.Row{
			RowID:  fmt.Sprintf("r%06d", i+1),
			LineNo: lineNo,
			Cells:  append([]string{}, rec...),
		})
	}

	fields := quality.BuildFields(table, now)
	mapping := quality.BuildInitialMapping(table, fields, 1, now)
	mapping.RevisionID = rev.ID
	rules := quality.ProvisionRules(fields, now)

	if levelField := findFieldByName(fields, "会员等级"); levelField != nil {
		rules = append(rules, &model.Rule{
			ID:       "rule_custom_member_level",
			Kind:     model.KindFormat,
			Name:     "格式检查 · 会员等级（A/B/C）",
			Version:  1,
			Enabled:  true,
			Builtin:  false,
			FieldIDs: []string{levelField.ID},
			Config: model.RuleConfig{
				FormatType: "regex",
				Pattern:    "^[ABC]$",
			},
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	ds := &model.Dataset{
		ID:         DemoDatasetID,
		Name:       "客户订单示例.csv",
		CreatedAt:  now,
		UpdatedAt:  now,
		RevisionID: rev.ID,
		Revision:   rev,
		Fields:     fields,
		Mapping:    mapping,
		Rules:      rules,
		Issues:     map[string]*model.Issue{},
		RunStates:  map[string]*model.RuleRunState{},
	}

	rec := quality.Run(ds, now, "seed", false)

	// Seed one audited ignore so the audit trail and ignore persistence
	// are visible on first load.
	ignoreTarget := findIssue(ds, model.KindMissing, "客户姓名", 10)
	if ignoreTarget != nil {
		reason := "演示数据：C1011 为内部测试账号，姓名暂缺，运营承诺 2026-12-05 前补齐"
		if _, err := quality.IgnoreIssue(ds, ignoreTarget.Key, reason, "demo-user", "single", now); err == nil {
			st.AddAudit(model.AuditEvent{
				At: now, DatasetID: ds.ID, Actor: "demo-user",
				Action: "issue_ignore", TargetType: "issue", TargetID: ignoreTarget.Key,
				Summary: fmt.Sprintf("忽略问题：%s 第 %d 条数据「%s」缺失", ignoreTarget.FieldName, ignoreTarget.RowIndex+1, ignoreTarget.FieldName),
				Reason:  reason,
				Detail: map[string]any{
					"kind":   ignoreTarget.Kind,
					"lineNo": ignoreTarget.LineNo,
					"rowId":  ignoreTarget.RowID,
				},
			})
		}
	}

	st.AddAudit(model.AuditEvent{
		At: now, DatasetID: ds.ID, Actor: "system",
		Action: "dataset_import", TargetType: "dataset", TargetID: ds.ID,
		Summary: fmt.Sprintf("导入示例表格 %s：%d 列、%d 行", rev.Filename, len(rev.Header), rev.RowCount),
		Detail:  map[string]any{"filename": rev.Filename, "columns": len(rev.Header), "rows": rev.RowCount, "sha256": rev.SHA256},
	})
	st.AddAudit(model.AuditEvent{
		At: now, DatasetID: ds.ID, Actor: "system",
		Action: "run", TargetType: "dataset", TargetID: ds.ID,
		Summary: fmt.Sprintf("首次质量检查：重跑 %d 条规则、复用 %d 条，生成 %d 个问题", rec.Reran, rec.Reused, rec.TotalIssues),
		Detail:  map[string]any{"reranRules": rec.Reran, "reusedRules": rec.Reused, "totalIssues": rec.TotalIssues, "trigger": rec.Trigger},
	})

	mm := mock.New()
	counts := quality.CountKindIssues(ds)
	ignored := 0
	for _, iss := range ds.Issues {
		if iss.State == model.IssueIgnored {
			ignored++
		}
	}
	out := mm.Summarize(mock.SummaryInput{
		DatasetName: ds.Name, RowCount: rev.RowCount, Counts: counts,
		Ignored: ignored, ReranRules: rec.Reran, ReusedRules: rec.Reused,
	})
	st.ModelCalls = append(st.ModelCalls, model.ModelCall{
		ID:        "mc-seed-summary",
		At:        now,
		Model:     mm.Name(),
		Op:        out.Op,
		DatasetID: ds.ID,
		Prompt:    fmt.Sprintf("summarize quality issues for %s", ds.Name),
		Output:    out.Text,
		TokensIn:  out.TokensIn,
		TokensOut: out.TokensOut,
		LatencyMS: out.LatencyMS,
	})

	st.Datasets[ds.ID] = ds
	st.DatasetOrder = []string{ds.ID}
	return st
}

func findFieldByName(fields []*model.Field, name string) *model.Field {
	for _, f := range fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func findIssue(ds *model.Dataset, kind, fieldName string, rowIndex int) *model.Issue {
	for _, iss := range ds.Issues {
		if iss.Kind == kind && iss.FieldName == fieldName && iss.RowIndex == rowIndex {
			return iss
		}
	}
	return nil
}

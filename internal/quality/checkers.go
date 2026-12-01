package quality

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
)

type boundColumn struct {
	Field       *model.Field
	ColumnIndex int
	ColumnName  string
}

// resolveColumns maps a rule's bound stable fields to current CSV columns.
// Field IDs are the stable anchor; column indices come from the current
// mapping, so renames/reorderings only change the binding resolution.
func resolveColumns(ds *model.Dataset, fieldIDs []string) []boundColumn {
	if ds.Mapping == nil || ds.Revision == nil {
		return nil
	}
	byField := map[string]model.MappingEntry{}
	for _, e := range ds.Mapping.Entries {
		if e.FieldID != "" {
			if _, exists := byField[e.FieldID]; !exists {
				byField[e.FieldID] = e
			}
		}
	}
	fieldByID := map[string]*model.Field{}
	for _, f := range ds.Fields {
		fieldByID[f.ID] = f
	}
	var cols []boundColumn
	if len(fieldIDs) == 0 {
		for _, e := range ds.Mapping.Entries {
			if e.FieldID == "" {
				continue
			}
			if f, ok := fieldByID[e.FieldID]; ok {
				cols = append(cols, boundColumn{Field: f, ColumnIndex: e.ColumnIndex, ColumnName: e.ColumnName})
			}
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i].ColumnIndex < cols[j].ColumnIndex })
		return cols
	}
	for _, fid := range fieldIDs {
		e, ok := byField[fid]
		if !ok {
			continue
		}
		if f, ok := fieldByID[fid]; ok {
			cols = append(cols, boundColumn{Field: f, ColumnIndex: e.ColumnIndex, ColumnName: e.ColumnName})
		}
	}
	return cols
}

func cellAt(row model.Row, col int) string {
	if col >= 0 && col < len(row.Cells) {
		return row.Cells[col]
	}
	return ""
}

func buildIssue(ds *model.Dataset, rule *model.Rule, col boundColumn, row model.Row, rowIndex int, discriminator, title, message, expected string, severity string, detail map[string]any) *model.Issue {
	fieldID := ""
	fieldName := ""
	if col.Field != nil {
		fieldID = col.Field.ID
		fieldName = col.Field.Name
	}
	key := IssueKey(ds.ID, rule.ID, fieldID, row.RowID, discriminator)
	return &model.Issue{
		Key:         key,
		DatasetID:   ds.ID,
		RuleID:      rule.ID,
		RuleVersion: rule.Version,
		Kind:        rule.Kind,
		Severity:    severity,
		FieldID:     fieldID,
		FieldName:   fieldName,
		ColumnIndex: col.ColumnIndex,
		ColumnName:  col.ColumnName,
		RowID:       row.RowID,
		RowIndex:    rowIndex,
		LineNo:      row.LineNo,
		Value:       cellAt(row, col.ColumnIndex),
		Title:       title,
		Message:     message,
		Expected:    expected,
		Detail:      detail,
		State:       model.IssueActive,
	}
}

// executeRule runs the checker for one rule and returns fresh issues plus
// the number of scanned cells. It never touches the issue store.
func executeRule(ds *model.Dataset, rule *model.Rule) ([]*model.Issue, int, error) {
	switch rule.Kind {
	case model.KindMissing:
		return checkMissing(ds, rule)
	case model.KindDuplicate:
		return checkDuplicate(ds, rule)
	case model.KindFormat:
		return checkFormat(ds, rule)
	case model.KindOutlier:
		return checkOutlier(ds, rule)
	default:
		return nil, 0, fmt.Errorf("未知规则类型: %s", rule.Kind)
	}
}

func checkMissing(ds *model.Dataset, rule *model.Rule) ([]*model.Issue, int, error) {
	tokens := rule.Config.MissingTokens
	if len(tokens) == 0 {
		tokens = DefaultMissingTokens
	}
	cols := resolveColumns(ds, rule.FieldIDs)
	var issues []*model.Issue
	scanned := 0
	for _, col := range cols {
		for rowIdx, row := range ds.Revision.Rows {
			scanned++
			value := cellAt(row, col.ColumnIndex)
			if !csvx.IsMissing(value, tokens) {
				continue
			}
			shown := strings.TrimSpace(value)
			if shown == "" {
				shown = "（空单元格）"
			}
			iss := buildIssue(ds, rule, col, row, rowIdx, "missing",
				"缺失值",
				fmt.Sprintf("字段「%s」第 %d 条数据（CSV 第 %d 行）为空或属于缺失标记 %q", col.Field.Name, rowIdx+1, row.LineNo, strings.TrimSpace(value)),
				"该字段应有值；如确无数据请忽略并填写理由",
				"medium",
				map[string]any{"missingToken": strings.TrimSpace(value)},
			)
			iss.Value = value
			issues = append(issues, iss)
		}
	}
	return issues, scanned, nil
}

func checkDuplicate(ds *model.Dataset, rule *model.Rule) ([]*model.Issue, int, error) {
	keyFieldIDs := rule.Config.KeyFieldIDs
	if len(keyFieldIDs) == 0 {
		keyFieldIDs = rule.FieldIDs
	}
	cols := resolveColumns(ds, keyFieldIDs)
	if len(cols) == 0 {
		cols = resolveColumns(ds, nil)
	}
	type groupMember struct {
		row      model.Row
		rowIndex int
	}
	groups := map[string][]groupMember{}
	var order []string
	scanned := 0
	for rowIdx, row := range ds.Revision.Rows {
		scanned += len(cols)
		parts := make([]string, 0, len(cols))
		for _, col := range cols {
			v := cellAt(row, col.ColumnIndex)
			if rule.Config.TrimSpace {
				v = strings.TrimSpace(v)
			}
			if !rule.Config.CaseSensitive {
				v = strings.ToLower(v)
			}
			parts = append(parts, v)
		}
		key := strings.Join(parts, "\x1f")
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], groupMember{row: row, rowIndex: rowIdx})
	}

	var issues []*model.Issue
	for _, key := range order {
		members := groups[key]
		if len(members) < 2 {
			continue
		}
		groupHash := ShortHash(key)
		displayKey := duplicateDisplayKey(ds, cols, members[0].row)
		for mi, m := range members {
			otherLines := make([]int, 0, len(members)-1)
			otherRows := make([]int, 0, len(members)-1)
			for j, other := range members {
				if j == mi {
					continue
				}
				otherLines = append(otherLines, other.row.LineNo)
				otherRows = append(otherRows, other.rowIndex+1)
			}
			col := boundColumn{Field: nil, ColumnIndex: -1, ColumnName: "整行"}
			iss := buildIssue(ds, rule, col, m.row, m.rowIndex, "dup:"+groupHash,
				"重复记录",
				fmt.Sprintf("第 %d 条数据（CSV 第 %d 行）与第 %s 条数据重复（同组共 %d 条，CSV 行 %v），重复键：%s",
					m.rowIndex+1, m.row.LineNo, intsJoin(otherRows, "、"), len(members), otherLines, displayKey),
				"重复记录通常只保留一条；确认后可忽略或删除多余行",
				"high",
				map[string]any{
					"groupSize":  len(members),
					"groupHash":  groupHash,
					"keyDisplay": displayKey,
					"otherLines": otherLines,
					"otherRows":  otherRows,
					"keyFields":  fieldNames(cols),
				},
			)
			iss.Value = displayKey
			issues = append(issues, iss)
		}
	}
	return issues, scanned, nil
}

func duplicateDisplayKey(ds *model.Dataset, cols []boundColumn, row model.Row) string {
	parts := make([]string, 0, len(cols))
	for _, col := range cols {
		v := cellAt(row, col.ColumnIndex)
		if strings.TrimSpace(v) == "" {
			v = "∅"
		}
		label := col.ColumnName
		if col.Field != nil {
			label = col.Field.Name
		}
		parts = append(parts, label+"="+v)
	}
	return strings.Join(parts, "，")
}

func fieldNames(cols []boundColumn) []string {
	out := make([]string, 0, len(cols))
	for _, c := range cols {
		if c.Field != nil {
			out = append(out, c.Field.Name)
		} else {
			out = append(out, c.ColumnName)
		}
	}
	return out
}

func checkFormat(ds *model.Dataset, rule *model.Rule) ([]*model.Issue, int, error) {
	cols := resolveColumns(ds, rule.FieldIDs)
	if len(cols) == 0 {
		return nil, 0, fmt.Errorf("规则「%s」未绑定到任何已映射字段", rule.Name)
	}
	if rule.Config.FormatType == "regex" && rule.Config.Pattern != "" {
		if _, err := csvx.CompilePattern(rule.Config.Pattern); err != nil {
			return nil, 0, fmt.Errorf("规则「%s」正则无效: %w", rule.Name, err)
		}
	}
	var issues []*model.Issue
	scanned := 0
	tokens := DefaultMissingTokens
	for _, col := range cols {
		for rowIdx, row := range ds.Revision.Rows {
			scanned++
			value := cellAt(row, col.ColumnIndex)
			if csvx.IsMissing(value, tokens) {
				continue // emptiness is owned by the missing checker
			}
			expected, ok := csvx.ValidateFormat(value, rule.Config.FormatType, rule.Config.Pattern, rule.Config.DateLayout)
			if ok {
				continue
			}
			iss := buildIssue(ds, rule, col, row, rowIdx, "format:"+rule.Config.FormatType,
				"格式异常",
				fmt.Sprintf("字段「%s」第 %d 条数据（CSV 第 %d 行）的值 %q 不符合 %s 格式", col.Field.Name, rowIdx+1, row.LineNo, strings.TrimSpace(value), formatLabel(rule.Config)),
				expected,
				"medium",
				map[string]any{"formatType": rule.Config.FormatType, "pattern": rule.Config.Pattern, "dateLayout": rule.Config.DateLayout},
			)
			issues = append(issues, iss)
		}
	}
	return issues, scanned, nil
}

func formatLabel(cfg model.RuleConfig) string {
	switch cfg.FormatType {
	case model.TypeEmail:
		return "邮箱"
	case model.TypePhone:
		return "手机号"
	case model.TypeDate:
		layout := cfg.DateLayout
		if layout == "" {
			layout = "2006-01-02"
		}
		return "日期(" + layout + ")"
	case model.TypeInteger:
		return "整数"
	case model.TypeNumber:
		return "数值"
	case model.TypeBoolean:
		return "布尔值"
	case "regex":
		return "自定义正则"
	default:
		return cfg.FormatType
	}
}

func checkOutlier(ds *model.Dataset, rule *model.Rule) ([]*model.Issue, int, error) {
	cols := resolveColumns(ds, rule.FieldIDs)
	if len(cols) == 0 {
		return nil, 0, fmt.Errorf("规则「%s」未绑定到任何已映射字段", rule.Name)
	}
	var issues []*model.Issue

	totalScanned := 0
	for _, col := range cols {
		type sample struct {
			row      model.Row
			rowIndex int
			value    float64
			raw      string
		}
		var samples []sample
		scanned := 0
		for rowIdx, row := range ds.Revision.Rows {
			scanned++
			raw := strings.TrimSpace(cellAt(row, col.ColumnIndex))
			if csvx.IsMissing(raw, DefaultMissingTokens) {
				continue
			}
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				continue // non-numeric values are reported by format rules
			}
			samples = append(samples, sample{row: row, rowIndex: rowIdx, value: v, raw: raw})
		}
		totalScanned += scanned
		if len(samples) < 6 {
			continue
		}
		method := rule.Config.Method
		if method == "" {
			method = "iqr"
		}
		sens := rule.Config.Sensitivity
		if sens <= 0 {
			if method == "zscore" {
				sens = DefaultZSensitivity
			} else {
				sens = DefaultIQRSensitivity
			}
		}

		sorted := make([]float64, len(samples))
		for i, s := range samples {
			sorted[i] = s.value
		}
		sort.Float64s(sorted)

		var lower, upper float64
		stats := map[string]any{"method": method, "sensitivity": sens, "sampleCount": len(samples)}
		if method == "zscore" {
			mean := 0.0
			for _, v := range sorted {
				mean += v
			}
			mean /= float64(len(sorted))
			variance := 0.0
			for _, v := range sorted {
				d := v - mean
				variance += d * d
			}
			std := math.Sqrt(variance / float64(len(sorted)))
			if std == 0 {
				continue
			}
			lower, upper = mean-sens*std, mean+sens*std
			stats["mean"] = round2(mean)
			stats["std"] = round2(std)
			stats["threshold"] = sens
		} else {
			q1 := percentile(sorted, 0.25)
			q3 := percentile(sorted, 0.75)
			iqr := q3 - q1
			lower, upper = q1-sens*iqr, q3+sens*iqr
			stats["q1"] = round2(q1)
			stats["q3"] = round2(q3)
			stats["iqr"] = round2(iqr)
			stats["k"] = sens
			stats["lowerBound"] = round2(lower)
			stats["upperBound"] = round2(upper)
		}

		for _, s := range samples {
			if s.value >= lower && s.value <= upper {
				continue
			}
			direction := "高于"
			bound := upper
			if s.value < lower {
				direction = "低于"
				bound = lower
			}
			detail := cloneStats(stats)
			detail["value"] = s.value
			detail["bound"] = round2(bound)
			detail["direction"] = direction
			iss := buildIssue(ds, rule, col, s.row, s.rowIndex, "outlier:"+method,
				"疑似异常数值",
				fmt.Sprintf("字段「%s」第 %d 条数据（CSV 第 %d 行）数值 %s %s正常范围 [%s, %s]（%s）",
					col.Field.Name, s.rowIndex+1, s.row.LineNo, s.raw, direction,
					formatNum(lower), formatNum(upper), methodLabel(method)),
				"请核对原始录入；若业务上合理可忽略并填写理由",
				"low",
				detail,
			)
			issues = append(issues, iss)
		}
	}
	return issues, totalScanned, nil
}

func cloneStats(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := p * float64(len(sorted)-1)
	lo := math.Floor(idx)
	hi := math.Ceil(idx)
	if lo == hi {
		return sorted[int(idx)]
	}
	frac := idx - lo
	return sorted[int(lo)]*(1-frac) + sorted[int(hi)]*frac
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func formatNum(v float64) string {
	if v == math.Trunc(v) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(round2(v), 'f', -1, 64)
}

func methodLabel(method string) string {
	if method == "zscore" {
		return "Z-Score"
	}
	return "IQR 四分位距"
}

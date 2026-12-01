package quality

import (
	"strings"
	"time"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
)

// DefaultMissingTokens are the tokens treated as missing besides "".
var DefaultMissingTokens = []string{"NA", "N/A", "NULL", "null", "None", "NONE", "-", "--", "?", "未知", "缺失", "待补", "nan", "NaN"}

// DefaultSensitivity for outlier rules: IQR multiplier 1.5.
const DefaultIQRSensitivity = 1.5

// DefaultZSensitivity is the z-score threshold.
const DefaultZSensitivity = 3.0

// DefaultMissingRule checks every mapped field for missing cells.
func DefaultMissingRule(now time.Time) *model.Rule {
	return &model.Rule{
		ID:        "rule_missing",
		Kind:      model.KindMissing,
		Name:      "缺失值检查",
		Version:   1,
		Enabled:   true,
		Builtin:   true,
		FieldIDs:  nil, // empty => all mapped fields
		Config:    model.RuleConfig{MissingTokens: append([]string{}, DefaultMissingTokens...)},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// DefaultDuplicateRule detects full-record duplicates across mapped columns.
func DefaultDuplicateRule(now time.Time) *model.Rule {
	return &model.Rule{
		ID:        "rule_duplicate",
		Kind:      model.KindDuplicate,
		Name:      "重复记录检查",
		Version:   1,
		Enabled:   true,
		Builtin:   true,
		FieldIDs:  nil,
		Config:    model.RuleConfig{TrimSpace: true, CaseSensitive: false},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// FormatRuleForField creates the versioned format rule for a typed field.
func FormatRuleForField(f *model.Field, now time.Time) *model.Rule {
	formatType := f.Type
	if formatType != model.TypeEmail && formatType != model.TypePhone &&
		formatType != model.TypeDate && formatType != model.TypeInteger &&
		formatType != model.TypeNumber && formatType != model.TypeBoolean {
		formatType = "regex"
	}
	name := "格式检查 · " + f.Name
	cfg := model.RuleConfig{FormatType: formatType}
	if formatType == model.TypeDate {
		cfg.DateLayout = "2006-01-02"
	}
	if formatType == "regex" {
		cfg.Pattern = ".*"
	}
	return &model.Rule{
		ID:        RuleIDForField(model.KindFormat, f.ID),
		Kind:      model.KindFormat,
		Name:      name,
		Version:   1,
		Enabled:   true,
		Builtin:   false,
		FieldIDs:  []string{f.ID},
		Config:    cfg,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// OutlierRuleForField creates the numeric outlier rule for a numeric field.
func OutlierRuleForField(f *model.Field, now time.Time) *model.Rule {
	return &model.Rule{
		ID:        RuleIDForField(model.KindOutlier, f.ID),
		Kind:      model.KindOutlier,
		Name:      "疑似异常值 · " + f.Name,
		Version:   1,
		Enabled:   true,
		Builtin:   false,
		FieldIDs:  []string{f.ID},
		Config:    model.RuleConfig{Method: "iqr", Sensitivity: DefaultIQRSensitivity},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// ProvisionRules builds the initial rule set for a freshly imported dataset:
// the two built-in cross-field rules plus one format/outlier rule per
// inferred typed field.
func ProvisionRules(fields []*model.Field, now time.Time) []*model.Rule {
	rules := []*model.Rule{DefaultMissingRule(now), DefaultDuplicateRule(now)}
	for _, f := range fields {
		switch f.Type {
		case model.TypeEmail, model.TypePhone, model.TypeDate,
			model.TypeInteger, model.TypeNumber, model.TypeBoolean:
			rules = append(rules, FormatRuleForField(f, now))
			if f.Type == model.TypeInteger || f.Type == model.TypeNumber {
				rules = append(rules, OutlierRuleForField(f, now))
			}
		}
	}
	return rules
}

// BuildFields creates stable field registry entries for a first import.
func BuildFields(table *csvx.Table, now time.Time) []*model.Field {
	fields := make([]*model.Field, 0, len(table.Header))
	for i, col := range table.Header {
		values := make([]string, len(table.Records))
		for r, rec := range table.Records {
			if i < len(rec) {
				values[r] = rec[i]
			}
		}
		fields = append(fields, &model.Field{
			ID:          NewID("fld"),
			Name:        col,
			Type:        csvx.InferType(values, DefaultMissingTokens),
			AutoCreated: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}
	return fields
}

// BuildInitialMapping binds every column 1:1 to the freshly created fields.
func BuildInitialMapping(table *csvx.Table, fields []*model.Field, version int, now time.Time) *model.Mapping {
	entries := make([]model.MappingEntry, len(table.Header))
	for i, col := range table.Header {
		entries[i] = model.MappingEntry{ColumnIndex: i, ColumnName: col, FieldID: fields[i].ID}
	}
	return &model.Mapping{Version: version, CommittedAt: now, Entries: entries}
}

// AutoMapping matches a re-uploaded column set to the existing stable
// fields. Strategy, in order: exact previous column name, positional
// alignment, canonical field name, normalized name. Unmatched columns get
// an empty FieldID and are surfaced for manual binding.
func AutoMapping(table *csvx.Table, fields []*model.Field, prev *model.Mapping) []model.MappingEntry {
	fieldByName := map[string]*model.Field{}
	for _, f := range fields {
		fieldByName[normalizeName(f.Name)] = f
	}
	prevByColName := map[string]string{}
	prevByIndex := map[int]string{}
	if prev != nil {
		for _, e := range prev.Entries {
			prevByColName[strings.TrimSpace(e.ColumnName)] = e.FieldID
			prevByIndex[e.ColumnIndex] = e.FieldID
		}
	}
	used := map[string]bool{}
	entries := make([]model.MappingEntry, len(table.Header))
	for i, col := range table.Header {
		fieldID := ""
		if fid, ok := prevByColName[strings.TrimSpace(col)]; ok && fid != "" && !used[fid] {
			fieldID = fid
		} else if fid, ok := prevByIndex[i]; ok && fid != "" && !used[fid] {
			fieldID = fid
		} else if f, ok := fieldByName[normalizeName(col)]; ok && !used[f.ID] {
			fieldID = f.ID
		}
		if fieldID != "" {
			used[fieldID] = true
		}
		entries[i] = model.MappingEntry{ColumnIndex: i, ColumnName: col, FieldID: fieldID}
	}
	return entries
}

func normalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '_' || r == '-' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

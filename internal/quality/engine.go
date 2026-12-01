package quality

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"csvquality/internal/model"
)

// PlanEntry is the dry-run decision for one rule.
type PlanEntry struct {
	RuleID  string `json:"ruleId"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
	WillRun bool   `json:"willRun"`
	Code    string `json:"code"`
	Reason  string `json:"reason"`
}

type signatures struct {
	ConfigHash     string
	TypeSig        string
	BindSig        string
	DataSig        string
	MappingVersion int
}

// Plan computes which rules would re-execute without mutating anything.
func Plan(ds *model.Dataset) []PlanEntry {
	entries := make([]PlanEntry, 0, len(ds.Rules))
	for _, rule := range ds.Rules {
		pe := PlanEntry{RuleID: rule.ID, Name: rule.Name, Kind: rule.Kind, Enabled: rule.Enabled}
		if !rule.Enabled {
			pe.WillRun = false
			pe.Code = "disabled"
			pe.Reason = "规则已停用，检查时跳过"
			entries = append(entries, pe)
			continue
		}
		sigs := computeSignatures(ds, rule)
		state := ds.RunStates[rule.ID]
		code, reason := dirtyReason(rule, state, sigs, false)
		pe.Code = code
		pe.Reason = reason
		pe.WillRun = code != "unchanged"
		entries = append(entries, pe)
	}
	return entries
}

// Run executes the incremental check. Dirty rules (new version/config,
// field type migration, mapping/binding change or data change) re-run;
// clean rules reuse their cached issues. Ignore decisions are keyed by the
// stable issue key and survive every merge.
func Run(ds *model.Dataset, now time.Time, trigger string, force bool) *model.RunRecord {
	if ds.Issues == nil {
		ds.Issues = map[string]*model.Issue{}
	}
	if ds.RunStates == nil {
		ds.RunStates = map[string]*model.RuleRunState{}
	}
	rec := &model.RunRecord{ID: NewRunID(), At: now, Trigger: trigger, Force: force}

	for _, rule := range ds.Rules {
		entry := model.RuleRunEntry{RuleID: rule.ID, Name: rule.Name, Kind: rule.Kind}

		if !rule.Enabled {
			entry.Status = "skipped"
			entry.Reason = "规则已停用，跳过执行"
			entry.IssueCount = resolveRuleIssues(ds, rule.ID, now)
			rec.Skipped++
			rec.Rules = append(rec.Rules, entry)
			continue
		}

		sigs := computeSignatures(ds, rule)
		prev := ds.RunStates[rule.ID]
		code, reason := dirtyReason(rule, prev, sigs, force)

		if code == "unchanged" && prev != nil {
			entry.Status = "reused"
			entry.Reason = "指纹一致（规则 v" + itoa(rule.Version) + "），复用上次结果"
			entry.IssueCount = CountRuleIssues(ds, rule.ID)
			entry.ScannedCells = prev.ScannedCells
			refreshIssueSnapshots(ds, rule.ID)
			rec.Reused++
			if prev.Status == "" {
				prev.Status = "reused"
			}
			rec.Rules = append(rec.Rules, entry)
			continue
		}

		start := time.Now()
		fresh, scanned, err := executeRule(ds, rule)
		dur := time.Since(start).Milliseconds()
		if err != nil {
			entry.Status = "error"
			entry.Reason = reason
			entry.Error = err.Error()
			rec.Rules = append(rec.Rules, entry)
			continue
		}

		mergeIssues(ds, rule, prev, fresh, now)

		keys := make([]string, 0, len(fresh))
		for _, iss := range fresh {
			keys = append(keys, iss.Key)
		}
		state := &model.RuleRunState{
			RuleID:         rule.ID,
			RuleVersion:    rule.Version,
			ConfigHash:     sigs.ConfigHash,
			MappingVersion: sigs.MappingVersion,
			RevisionID:     ds.RevisionID,
			TypeSig:        sigs.TypeSig,
			BindSig:        sigs.BindSig,
			DataSig:        sigs.DataSig,
			Status:         "ran",
			DirtyReason:    code,
			RanAt:          now,
			DurationMS:     dur,
			ScannedCells:   scanned,
			IssueCount:     len(fresh),
			IssueKeys:      keys,
		}
		ds.RunStates[rule.ID] = state
		rule.LastRunAt = &now

		entry.Status = "ran"
		entry.Reason = reason
		entry.IssueCount = len(fresh)
		entry.DurationMS = dur
		entry.ScannedCells = scanned
		rec.Reran++
		rec.Rules = append(rec.Rules, entry)
	}

	rec.TotalIssues = 0
	for _, iss := range ds.Issues {
		if iss.State != model.IssueResolved {
			rec.TotalIssues++
		}
	}
	ds.Runs = append(ds.Runs, *rec)
	if len(ds.Runs) > 30 {
		ds.Runs = ds.Runs[len(ds.Runs)-30:]
	}
	ds.UpdatedAt = now
	return rec
}

// mergeIssues upserts freshly produced issues and preserves ignore state
// for stable keys. Keys that disappeared are marked resolved.
func mergeIssues(ds *model.Dataset, rule *model.Rule, prev *model.RuleRunState, fresh []*model.Issue, now time.Time) {
	newKeys := map[string]bool{}
	for _, iss := range fresh {
		newKeys[iss.Key] = true
		old, exists := ds.Issues[iss.Key]
		if exists {
			iss.FirstSeenAt = old.FirstSeenAt
			if old.State == model.IssueIgnored && old.Ignored != nil {
				iss.State = model.IssueIgnored
				iss.Ignored = old.Ignored
			} else {
				iss.State = model.IssueActive
				iss.Ignored = nil
			}
		} else {
			iss.FirstSeenAt = now
			iss.State = model.IssueActive
		}
		iss.LastSeenAt = now
		ds.Issues[iss.Key] = iss
	}

	var previousKeys []string
	if prev != nil {
		previousKeys = prev.IssueKeys
	} else {
		for key, iss := range ds.Issues {
			if iss.RuleID == rule.ID {
				previousKeys = append(previousKeys, key)
			}
		}
	}
	for _, key := range previousKeys {
		if newKeys[key] {
			continue
		}
		if iss, ok := ds.Issues[key]; ok && iss.State != model.IssueResolved {
			iss.State = model.IssueResolved
			iss.LastSeenAt = now
		}
	}
}

// resolveRuleIssues marks all live issues of a disabled rule as resolved.
func resolveRuleIssues(ds *model.Dataset, ruleID string, now time.Time) int {
	n := 0
	for _, iss := range ds.Issues {
		if iss.RuleID != ruleID {
			continue
		}
		if iss.State != model.IssueResolved {
			iss.State = model.IssueResolved
			iss.LastSeenAt = now
		}
		n++
	}
	return n
}

func computeSignatures(ds *model.Dataset, rule *model.Rule) signatures {
	cfgBytes, _ := json.Marshal(rule.Config)
	fieldIDs := append([]string{}, rule.FieldIDs...)
	sort.Strings(fieldIDs)
	configHash := HashString("cfg", rule.Kind, itoa(rule.Version), string(cfgBytes), stringsJoin(fieldIDs))

	// The fields a rule reads: explicit bindings, key config, or all mapped.
	boundIDs := rule.FieldIDs
	if rule.Kind == model.KindDuplicate && len(rule.Config.KeyFieldIDs) > 0 {
		boundIDs = rule.Config.KeyFieldIDs
	}
	cols := resolveColumns(ds, boundIDs)

	typeColParts := make([]string, 0, len(cols))
	bindParts := make([]string, 0, len(cols))
	dataParts := make([]string, 0, len(cols))
	for _, col := range cols {
		bindParts = append(bindParts, col.Field.ID+"@"+itoa(col.ColumnIndex))
		var values []string
		for _, row := range ds.Revision.Rows {
			values = append(values, cellAt(row, col.ColumnIndex))
		}
		dataParts = append(dataParts, col.Field.ID+"="+HashString(values...))
	}
	// Field types only influence the format/outlier checkers. Missing and
	// duplicate checks work on raw cell strings, so a type migration must
	// not invalidate those cross-field rules.
	if rule.Kind == model.KindFormat || rule.Kind == model.KindOutlier {
		for _, col := range cols {
			ftype := model.TypeString
			if col.Field != nil {
				ftype = col.Field.Type
			}
			typeColParts = append(typeColParts, col.Field.ID+"="+ftype)
		}
	}

	mappingVersion := 0
	if ds.Mapping != nil {
		mappingVersion = ds.Mapping.Version
	}
	return signatures{
		ConfigHash:     configHash,
		TypeSig:        HashString("types", rule.Kind, stringsJoin(typeColParts)),
		BindSig:        HashString("bind", stringsJoin(bindParts)),
		DataSig:        HashString("data", rule.Kind, stringsJoin(dataParts)),
		MappingVersion: mappingVersion,
	}
}

// dirtyReason compares the rule's current signatures with its last run
// state and returns a stable code plus a human-readable explanation.
func dirtyReason(rule *model.Rule, prev *model.RuleRunState, sigs signatures, force bool) (string, string) {
	if force {
		return "manual_force", "手动触发强制全量重跑"
	}
	if prev == nil {
		return "new_rule", "新规则首次执行"
	}
	if prev.RuleVersion != rule.Version {
		return "rule_version", fmt.Sprintf("规则版本变化 v%d → v%d，仅重跑该规则", prev.RuleVersion, rule.Version)
	}
	if prev.ConfigHash != sigs.ConfigHash {
		return "rule_config", "规则配置变化，重跑该规则"
	}
	if prev.TypeSig != sigs.TypeSig {
		return "type_changed", "绑定字段发生类型迁移，仅重跑依赖该字段的规则"
	}
	if prev.BindSig != sigs.BindSig {
		return "mapping_changed", "字段映射/列位置变化，仅重跑受影响规则"
	}
	if prev.DataSig != sigs.DataSig {
		return "data_changed", "导入数据内容变化，重跑读取该数据的规则"
	}
	return "unchanged", "规则版本、映射、字段类型与数据指纹均未变化"
}

func stringsJoin(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "|"
		}
		out += p
	}
	return out
}

func itoa(v int) string {
	return fmt.Sprintf("%d", v)
}

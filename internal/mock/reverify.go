package mock

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/seed"
)

// ReverifyBackfill re-validates every cause of one anomaly after a data
// backfill. It updates model-derived evidence and verification state, but
// never touches the analyst Decision / DecisionNote / DecidedBy fields.
func (m *Model) ReverifyBackfill(st *model.State, a *model.Anomaly, sc seed.BackfillScenario) CallRecord {
	start := time.Now()
	now := time.Now().Format(time.RFC3339)
	metric := metricByID(st, a.MetricID)
	unit := "%"
	baseline := a.ExpectedValue
	if metric != nil {
		unit = metric.Unit
		baseline = metric.Baseline
	}

	changedCauses := 0
	for i := range a.Causes {
		c := &a.Causes[i]
		oldFP := c.EvidenceFingerprint
		var evidenceChanges []model.CauseChange

		refreshMetricEvidenceCurrent(a, c, unit, baseline, now, &evidenceChanges)
		refreshDimensionEvidenceCurrent(a, c, now, &evidenceChanges)
		refreshPipelineEvidenceCurrent(c, sc, now, &evidenceChanges)

		if eff, ok := sc.CategoryEffects[c.Category]; ok {
			if math.Abs(c.Confidence-eff.Confidence) > 0.005 {
				c.Changes = append(c.Changes, model.CauseChange{
					At: now, Trigger: model.ReopenDataBackfill, Kind: "confidence",
					Summary: fmt.Sprintf("回刷重新验证：置信度 %.2f → %.2f", c.Confidence, eff.Confidence),
					Before:  fmt.Sprintf("%.2f", c.Confidence), After: fmt.Sprintf("%.2f", eff.Confidence),
				})
			}
			c.Confidence = eff.Confidence
			c.VerifyState = eff.Verdict
			c.VerifyNote = eff.Note
			c.Changes = append(c.Changes, model.CauseChange{
				At: now, Trigger: model.ReopenDataBackfill, Kind: "verdict",
				Summary: fmt.Sprintf("重新验证结论：%s。%s", verdictLabel(eff.Verdict), eff.Note),
			})
		} else {
			c.VerifyState = model.VerifySupported
			c.VerifyNote = "回刷后证据仍与当前数据一致。"
		}

		newFP := Fingerprint(c.Evidence)
		if newFP != oldFP {
			c.EvidenceChanged = true
			c.EvidenceChangedAt = now
			c.EvidenceFingerprint = newFP
			for j := range evidenceChanges {
				evidenceChanges[j].At = now
				evidenceChanges[j].Trigger = model.ReopenDataBackfill
			}
			c.Changes = append(c.Changes, evidenceChanges...)
			changedCauses++
		} else {
			c.EvidenceFingerprint = newFP
		}
	}
	a.DataVersion = st.DataVersion
	a.UpdatedAt = now

	prompt := fmt.Sprintf("[mock-model:%s] 数据回刷重新验证：场景=%s 窗口=%s~%s；修正点 %d 个、维度切片 %d 个；对异常 %s 的 %d 条原因重新核对证据指纹。",
		modelName, sc.Key, sc.RangeStart, sc.RangeEnd, len(sc.CorrectedPoints), len(sc.CorrectedSlices), a.ID, len(a.Causes))
	out, _ := json.Marshal(map[string]any{
		"op": "reverify_backfill", "scenario": sc.Key,
		"evidenceChangedCauses": changedCauses,
		"note":                  "人工确认/排除结论原样保留，仅更新证据与模型验证状态。",
	})
	output := string(out)
	return CallRecord{
		Op: "reverify_backfill", Prompt: prompt, Output: output,
		TokensIn: utf8.RuneCountInString(prompt), TokensOut: utf8.RuneCountInString(output),
		LatencyMS: maxInt64(1, time.Since(start).Milliseconds()),
	}
}

func refreshMetricEvidenceCurrent(a *model.Anomaly, c *model.Cause, unit string, baseline float64, now string, changes *[]model.CauseChange) {
	for j := range c.Evidence {
		e := &c.Evidence[j]
		if e.Kind != "metric" {
			continue
		}
		oldValue := e.Value
		newDetail := fmt.Sprintf("异常点 %s 回刷后读数 %.1f%s（初次检测 %.1f%s），基线 %.1f%s，当前偏差 %.1fpp。",
			formatRFC(a.PointTime), a.ActualValue, unit, a.DetectedActualValue, unit,
			baseline, unit, baseline-a.ActualValue)
		newValue := fmt.Sprintf("%.1f%s（回刷后）", a.ActualValue, unit)
		if oldValue != newValue || e.Detail != newDetail {
			*changes = append(*changes, model.CauseChange{
				Kind:    "evidence_value",
				Summary: fmt.Sprintf("证据「%s」数值更新：%s → %s", e.Title, oldValue, newValue),
				Before:  oldValue, After: newValue,
			})
		}
		e.Detail = newDetail
		e.Value = newValue
		e.UpdatedAt = now
		return
	}
}

func refreshDimensionEvidenceCurrent(a *model.Anomaly, c *model.Cause, now string, changes *[]model.CauseChange) {
	for j := range c.Evidence {
		e := &c.Evidence[j]
		if e.Kind != "dimension" || !strings.HasPrefix(e.Ref, "dim:") {
			continue
		}
		parts := strings.SplitN(e.Ref, ":", 3)
		if len(parts) != 3 {
			continue
		}
		fresh := dimensionEvidence(a, parts[1], parts[2], e.ID)
		if fresh.Title == "" {
			continue
		}
		if e.Value != fresh.Value || e.Detail != fresh.Detail {
			*changes = append(*changes, model.CauseChange{
				Kind:    "evidence_value",
				Summary: fmt.Sprintf("证据「%s」随回刷更新：%s → %s", e.Title, e.Value, fresh.Value),
				Before:  e.Value, After: fresh.Value,
			})
		}
		fresh.Status = e.Status
		fresh.InvalidReason = e.InvalidReason
		fresh.UpdatedAt = now
		c.Evidence[j] = fresh
		return
	}
}

func refreshPipelineEvidenceCurrent(c *model.Cause, sc seed.BackfillScenario, now string, changes *[]model.CauseChange) {
	for j := range c.Evidence {
		e := &c.Evidence[j]
		if e.Kind != "pipeline" {
			continue
		}
		oldValue := e.Value
		newValue := fmt.Sprintf("完整度 %.1f%%", sc.CompletenessAfter*100)
		newDetail := fmt.Sprintf("回刷重跑 ETL 后补回约 %d 笔延迟事件，实时指标完整度 %.0f%% → %.1f%%；晚高峰口径恢复。",
			sc.RecoveredEvents, sc.CompletenessBefore*100, sc.CompletenessAfter*100)
		if oldValue != newValue || e.Detail != newDetail {
			*changes = append(*changes, model.CauseChange{
				Kind:    "evidence_value",
				Summary: fmt.Sprintf("证据「%s」更新：%s → %s", e.Title, oldValue, newValue),
				Before:  oldValue, After: newValue,
			})
		}
		e.Value = newValue
		e.Detail = newDetail
		e.UpdatedAt = now
		return
	}
}

// ReverifyWithdraw re-validates causes linked to a withdrawn event: the
// event evidence is invalidated and confidence is downgraded. Human
// decisions remain untouched.
func (m *Model) ReverifyWithdraw(a *model.Anomaly, ev *model.Event, reason string) CallRecord {
	start := time.Now()
	now := time.Now().Format(time.RFC3339)
	affected := 0
	for i := range a.Causes {
		c := &a.Causes[i]
		oldFP := c.EvidenceFingerprint
		linked := false
		for _, id := range c.LinkedEventIDs {
			if id == ev.ID {
				linked = true
			}
		}
		invalidated := 0
		for j := range c.Evidence {
			e := &c.Evidence[j]
			if e.Ref == ev.ID && e.Status == model.EvidenceActive {
				e.Status = model.EvidenceInvalid
				e.InvalidReason = fmt.Sprintf("关联事件已撤回：%s", reason)
				e.UpdatedAt = now
				e.Detail = e.Detail + fmt.Sprintf("（该事件已于 %s 撤回，原因：%s，本证据失效）", formatRFC(now), reason)
				invalidated++
				c.Changes = append(c.Changes, model.CauseChange{
					At: now, Trigger: model.ReopenEventWithdrawn, Kind: "evidence_invalid",
					Summary: fmt.Sprintf("证据「%s」因事件「%s」撤回而失效", e.Title, ev.Title),
					Before:  model.EvidenceActive, After: model.EvidenceInvalid,
				})
			}
		}
		if !linked && invalidated == 0 {
			continue
		}
		affected++
		beforeConf := c.Confidence
		afterConf := math.Round(math.Max(0.12, beforeConf*0.4)*100) / 100
		c.Confidence = afterConf
		c.VerifyState = model.VerifyContradicted
		c.VerifyNote = fmt.Sprintf("关联事件「%s」已撤回（原因：%s），对应证据失效；mock 重新验证将置信度 %.2f 下调至 %.2f，请分析员复核人工结论。",
			ev.Title, reason, beforeConf, afterConf)
		c.Changes = append(c.Changes, model.CauseChange{
			At: now, Trigger: model.ReopenEventWithdrawn, Kind: "confidence",
			Summary: fmt.Sprintf("事件撤回后重新验证：置信度 %.2f → %.2f", beforeConf, afterConf),
			Before:  fmt.Sprintf("%.2f", beforeConf), After: fmt.Sprintf("%.2f", afterConf),
		})
		c.Changes = append(c.Changes, model.CauseChange{
			At: now, Trigger: model.ReopenEventWithdrawn, Kind: "verdict",
			Summary: "重新验证结论：证据矛盾（关联事件撤回）。",
		})
		newFP := Fingerprint(c.Evidence)
		if newFP != oldFP {
			c.EvidenceChanged = true
			c.EvidenceChangedAt = now
			c.EvidenceFingerprint = newFP
		}
	}
	a.UpdatedAt = now

	prompt := fmt.Sprintf("[mock-model:%s] 事件撤回重新验证：event=%s title=%s reason=%s；异常 %s 受影响原因 %d 条。",
		modelName, ev.ID, ev.Title, reason, a.ID, affected)
	out, _ := json.Marshal(map[string]any{
		"op": "reverify_withdraw", "eventId": ev.ID,
		"affectedCauses": affected,
		"note":           "撤回事件对应证据标记失效；人工确认项保留并标记证据已变化。",
	})
	output := string(out)
	return CallRecord{
		Op: "reverify_withdraw", Prompt: prompt, Output: output,
		TokensIn: utf8.RuneCountInString(prompt), TokensOut: utf8.RuneCountInString(output),
		LatencyMS: maxInt64(1, time.Since(start).Milliseconds()),
	}
}

func verdictLabel(v string) string {
	switch v {
	case model.VerifyStrengthened:
		return "证据增强"
	case model.VerifySupported:
		return "证据仍支持"
	case model.VerifyWeakened:
		return "证据减弱"
	case model.VerifyContradicted:
		return "证据矛盾"
	default:
		return "仍不确定"
	}
}

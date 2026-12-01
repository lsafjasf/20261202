package api

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"anomalyexplainer/internal/mock"
	"anomalyexplainer/internal/model"
	"anomalyexplainer/internal/seed"
	"anomalyexplainer/internal/store"
)

type decisionRequest struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
	Analyst  string `json:"analyst"`
}

type noteRequest struct {
	Text    string `json:"text"`
	Analyst string `json:"analyst"`
}

type concludeRequest struct {
	Summary string `json:"summary"`
	Analyst string `json:"analyst"`
}

type reopenRequest struct {
	Reason  string `json:"reason"`
	Analyst string `json:"analyst"`
}

type backfillRequest struct {
	Scenario string `json:"scenario"`
	Analyst  string `json:"analyst"`
}

type withdrawRequest struct {
	Reason  string `json:"reason"`
	Analyst string `json:"analyst"`
}

func actorFor(st *model.State, requested string) string {
	if name := strings.TrimSpace(requested); name != "" {
		st.Analyst = name
		return name
	}
	if st.Analyst != "" {
		return st.Analyst
	}
	return "值班分析员"
}

func triggerLabel(t string) string {
	switch t {
	case model.ReopenDataBackfill:
		return "数据回刷"
	case model.ReopenEventWithdrawn:
		return "相关事件撤回"
	case model.ReopenManual:
		return "分析员手动重开"
	default:
		return t
	}
}

// anomalyHasHumanWork reports whether the analyst has already engaged with
// the anomaly (formal conclusion, any confirm/exclude decision or note).
func anomalyHasHumanWork(a *model.Anomaly) bool {
	if a.Status == model.AnomalyConcluded {
		return true
	}
	if len(a.Notes) > 0 {
		return true
	}
	for _, c := range a.Causes {
		if c.Decision != model.DecisionPending {
			return true
		}
	}
	return false
}

// reopenOrNoteChange applies the reopen state transition after a data/event
// change. Human decisions on causes are never touched here. It reports whether
// the anomaly enters (or re-enters) the reopened state as a result.
func reopenOrNoteChange(st *model.State, a *model.Anomaly, trigger, actor, summary string) bool {
	now := store.Now()
	shouldReopen := a.Status == model.AnomalyConcluded ||
		(a.Status == model.AnomalyAnalyzing && anomalyHasHumanWork(a))
	if shouldReopen || a.Status == model.AnomalyReopened {
		a.Status = model.AnomalyReopened
		a.ReopenReason = trigger
		a.ReopenedAt = now
		a.ReopenSummary = summary
		a.Reopens = append(a.Reopens, model.ReopenRecord{
			At: now, Trigger: trigger, Actor: actor, Summary: summary,
		})
	}
	if shouldReopen {
		store.AddAudit(st, "anomaly.reopened", "anomaly", a.ID, actor,
			"异常结论因"+triggerLabel(trigger)+"被重开："+summary,
			map[string]any{"trigger": trigger})
		return true
	}
	store.AddAudit(st, "anomaly.reverified", "anomaly", a.ID, actor,
		"数据/事件变化后已重新验证原因："+summary,
		map[string]any{"trigger": trigger})
	return false
}

func latestChangeSummary(c model.Cause) string {
	if len(c.Changes) > 0 {
		return c.Changes[len(c.Changes)-1].Summary
	}
	return c.VerifyNote
}

func anomalyLinksEvent(a *model.Anomaly, eventID string) bool {
	for _, c := range a.Causes {
		for _, id := range c.LinkedEventIDs {
			if id == eventID {
				return true
			}
		}
		for _, e := range c.Evidence {
			if e.Ref == eventID {
				return true
			}
		}
	}
	return false
}

func overlappingAnomalies(st *model.State, rangeStart, rangeEnd string) []*model.Anomaly {
	rs, err1 := time.Parse(time.RFC3339, rangeStart)
	re, err2 := time.Parse(time.RFC3339, rangeEnd)
	if err1 != nil || err2 != nil {
		return nil
	}
	var out []*model.Anomaly
	for i := range st.Anomalies {
		a := &st.Anomalies[i]
		as, errS := time.Parse(time.RFC3339, a.Start)
		ae, errE := time.Parse(time.RFC3339, a.End)
		if errS != nil || errE != nil {
			continue
		}
		if !ae.Before(rs) && !as.After(re) {
			out = append(out, a)
		}
	}
	return out
}

func applySliceCorrection(a *model.Anomaly, corr model.SliceCorrection) {
	for i := range a.Dimensions {
		d := &a.Dimensions[i]
		if d.Key != corr.DimensionKey {
			continue
		}
		for j := range d.Slices {
			s := &d.Slices[j]
			if s.Name != corr.SliceName {
				continue
			}
			s.Value = corr.Value
			s.Delta = corr.Delta
			if corr.Note != "" {
				s.Note = corr.Note
			}
		}
	}
}

func (s *Server) handleDecision(w http.ResponseWriter, r *http.Request) {
	anomalyID := r.PathValue("id")
	causeID := r.PathValue("causeId")
	var req decisionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Decision != model.DecisionPending && req.Decision != model.DecisionConfirmed && req.Decision != model.DecisionExcluded {
		writeAPIError(w, http.StatusBadRequest, "decision 必须是 confirmed / excluded / pending")
		return
	}
	s.mutate(w, r, func(st *model.State) (any, error) {
		a := store.FindAnomaly(st, anomalyID)
		if a == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "异常不存在：" + anomalyID}
		}
		var c *model.Cause
		for i := range a.Causes {
			if a.Causes[i].ID == causeID {
				c = &a.Causes[i]
				break
			}
		}
		if c == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "原因不存在：" + causeID}
		}
		actor := actorFor(st, req.Analyst)
		now := store.Now()
		c.Decision = req.Decision
		c.DecisionNote = strings.TrimSpace(req.Note)
		if req.Decision == model.DecisionPending {
			c.DecidedBy = ""
			c.DecidedAt = ""
		} else {
			c.DecidedBy = actor
			c.DecidedAt = now
		}
		a.UpdatedAt = now

		verb := map[string]string{
			model.DecisionConfirmed: "确认",
			model.DecisionExcluded:  "排除",
			model.DecisionPending:   "撤销对",
		}[req.Decision]
		store.AddAudit(st, "cause.decision", "cause", c.ID, actor,
			fmt.Sprintf("分析员 %s %s原因「%s」", actor, verb, c.Title),
			map[string]any{"anomalyId": a.ID, "decision": req.Decision, "note": c.DecisionNote})
		return map[string]any{"anomaly": a, "causeId": c.ID, "decision": c.Decision}, nil
	})
}

func (s *Server) handleAddNote(w http.ResponseWriter, r *http.Request) {
	anomalyID := r.PathValue("id")
	var req noteRequest
	if !decodeBody(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeAPIError(w, http.StatusBadRequest, "备注内容不能为空")
		return
	}
	if len([]rune(text)) > 2000 {
		writeAPIError(w, http.StatusBadRequest, "备注最长 2000 字")
		return
	}
	s.mutate(w, r, func(st *model.State) (any, error) {
		a := store.FindAnomaly(st, anomalyID)
		if a == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "异常不存在：" + anomalyID}
		}
		actor := actorFor(st, req.Analyst)
		note := model.Note{
			ID:        fmt.Sprintf("note-%d", time.Now().UnixNano()),
			Author:    actor,
			Text:      text,
			CreatedAt: store.Now(),
		}
		a.Notes = append(a.Notes, note)
		a.UpdatedAt = note.CreatedAt
		store.AddAudit(st, "note.add", "anomaly", a.ID, actor,
			fmt.Sprintf("保存分析备注（%d 字）", len([]rune(text))),
			map[string]any{"noteId": note.ID})
		return map[string]any{"anomaly": a, "note": note}, nil
	})
}

func (s *Server) handleConclude(w http.ResponseWriter, r *http.Request) {
	anomalyID := r.PathValue("id")
	var req concludeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	s.mutate(w, r, func(st *model.State) (any, error) {
		a := store.FindAnomaly(st, anomalyID)
		if a == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "异常不存在：" + anomalyID}
		}
		actor := actorFor(st, req.Analyst)
		now := store.Now()
		a.Status = model.AnomalyConcluded
		a.ConcludedAt = now
		a.ConcludedBy = actor
		a.ConclusionSummary = strings.TrimSpace(req.Summary)
		a.ReopenReason = ""
		a.ReopenedAt = ""
		a.ReopenSummary = ""
		a.UpdatedAt = now
		store.AddAudit(st, "anomaly.conclude", "anomaly", a.ID, actor,
			fmt.Sprintf("分析员 %s 完成异常结论", actor),
			map[string]any{"summary": a.ConclusionSummary})
		return map[string]any{"anomaly": a}, nil
	})
}

func (s *Server) handleReopen(w http.ResponseWriter, r *http.Request) {
	anomalyID := r.PathValue("id")
	var req reopenRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	s.mutate(w, r, func(st *model.State) (any, error) {
		a := store.FindAnomaly(st, anomalyID)
		if a == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "异常不存在：" + anomalyID}
		}
		actor := actorFor(st, req.Analyst)
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			reason = "分析员手动重新打开结论，继续补充分析"
		}
		reopenOrNoteChange(st, a, model.ReopenManual, actor, reason)
		return map[string]any{"anomaly": a}, nil
	})
}

func (s *Server) handleBackfill(w http.ResponseWriter, r *http.Request) {
	var req backfillRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	sc := seed.TrackingCorrection()
	if req.Scenario != "" && req.Scenario != sc.Key && req.Scenario != sc.ID {
		writeAPIError(w, http.StatusBadRequest, "未知回刷场景："+req.Scenario)
		return
	}

	var calls []mock.CallRecord
	s.mutate(w, r, func(st *model.State) (any, error) {
		for i := range st.Backfills {
			if st.Backfills[i].Scenario == sc.Key {
				rec := st.Backfills[i]
				rec.AlreadyApplied = true
				return map[string]any{"record": rec, "alreadyApplied": true}, nil
			}
		}
		actor := actorFor(st, req.Analyst)
		now := store.Now()
		versionFrom := st.DataVersion
		st.DataVersion++

		changedPoints := make([]model.PointChange, 0, len(sc.CorrectedPoints))
		for _, pc := range sc.CorrectedPoints {
			m := store.FindMetric(st, pc.MetricID)
			if m == nil {
				continue
			}
			for i := range m.Series {
				if m.Series[i].T != pc.T {
					continue
				}
				before := m.Series[i].V
				m.Series[i].V = pc.After
				m.Series[i].Backfilled = true
				changedPoints = append(changedPoints, model.PointChange{
					MetricID: pc.MetricID, T: pc.T, Before: before, After: pc.After,
				})
				break
			}
		}

		scoped := overlappingAnomalies(st, sc.RangeStart, sc.RangeEnd)
		reopened := []string{}
		flagged := []model.CauseFlag{}
		scopedIDs := make([]string, 0, len(scoped))
		for _, a := range scoped {
			scopedIDs = append(scopedIDs, a.ID)
			for _, corr := range sc.CorrectedSlices {
				applySliceCorrection(a, corr)
			}
			if m := store.FindMetric(st, a.MetricID); m != nil {
				if p := seed.PointAt(m, a.PointTime); p != nil {
					a.ActualValue = p.V
				}
			}
			a.DataVersion = st.DataVersion
			calls = append(calls, s.model.ReverifyBackfill(st, a, sc))

			summary := fmt.Sprintf("回刷场景「%s」：%s", sc.Title, sc.Summary)
			if reopenOrNoteChange(st, a, model.ReopenDataBackfill, actor, summary) {
				reopened = append(reopened, a.ID)
			}
			for _, c := range a.Causes {
				if c.EvidenceChanged && c.Decision != model.DecisionPending {
					flagged = append(flagged, model.CauseFlag{
						AnomalyID: a.ID, CauseID: c.ID, CauseTitle: c.Title,
						Decision: c.Decision, Summary: latestChangeSummary(c),
					})
				}
			}
		}

		rec := model.BackfillRecord{
			ID:       fmt.Sprintf("bf-%d", time.Now().UnixNano()),
			Scenario: sc.Key, Title: sc.Title, At: now,
			RangeStart: sc.RangeStart, RangeEnd: sc.RangeEnd, Summary: sc.Summary,
			DataVersionFrom: versionFrom, DataVersionTo: st.DataVersion,
			ChangedPoints:     changedPoints,
			CorrectedSlices:   sc.CorrectedSlices,
			ReopenedAnomalies: reopened,
			FlaggedCauses:     flagged,
		}
		st.Backfills = append(st.Backfills, rec)
		store.AddAudit(st, "data.backfill", "dataset", sc.Key, actor,
			fmt.Sprintf("执行数据回刷「%s」：修正 %d 个指标点，覆盖异常 %d 个，重开结论 %d 个，人工项证据变化标记 %d 条",
				sc.Title, len(changedPoints), len(scoped), len(reopened), len(flagged)),
			map[string]any{
				"scenario": sc.Key, "changedPoints": len(changedPoints),
				"scopedAnomalies": scopedIDs, "reopened": reopened, "flagged": len(flagged),
			})
		return map[string]any{
			"record": rec, "alreadyApplied": false,
			"scopedAnomalies": scopedIDs, "reopenedAnomalies": reopened,
			"flaggedCauses": flagged,
		}, nil
	})
	for _, cr := range calls {
		s.logCall(cr)
	}
}

func (s *Server) handleWithdrawEvent(w http.ResponseWriter, r *http.Request) {
	eventID := r.PathValue("id")
	var req withdrawRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}

	var calls []mock.CallRecord
	s.mutate(w, r, func(st *model.State) (any, error) {
		ev := store.FindEvent(st, eventID)
		if ev == nil {
			return nil, &HTTPError{Status: http.StatusNotFound, Msg: "事件不存在：" + eventID}
		}
		actor := actorFor(st, req.Analyst)
		if ev.Status == model.EventWithdrawn {
			return map[string]any{"event": ev, "alreadyWithdrawn": true}, nil
		}
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			reason = "人工撤回（未填写原因）"
		}
		now := store.Now()
		ev.Status = model.EventWithdrawn
		ev.WithdrawnAt = now
		ev.WithdrawReason = reason
		ev.WithdrawnBy = actor

		var affected []*model.Anomaly
		for i := range st.Anomalies {
			a := &st.Anomalies[i]
			if anomalyLinksEvent(a, ev.ID) {
				affected = append(affected, a)
			}
		}
		reopened := []string{}
		flagged := []model.CauseFlag{}
		affectedIDs := make([]string, 0, len(affected))
		for _, a := range affected {
			affectedIDs = append(affectedIDs, a.ID)
			calls = append(calls, s.model.ReverifyWithdraw(a, ev, reason))
			summary := fmt.Sprintf("相关事件「%s」被撤回（原因：%s），其证据标记失效并重新验证原因", ev.Title, reason)
			if reopenOrNoteChange(st, a, model.ReopenEventWithdrawn, actor, summary) {
				reopened = append(reopened, a.ID)
			}
			for _, c := range a.Causes {
				if c.EvidenceChanged && c.Decision != model.DecisionPending {
					flagged = append(flagged, model.CauseFlag{
						AnomalyID: a.ID, CauseID: c.ID, CauseTitle: c.Title,
						Decision: c.Decision, Summary: latestChangeSummary(c),
					})
				}
			}
		}
		store.AddAudit(st, "event.withdraw", "event", ev.ID, actor,
			fmt.Sprintf("撤回相关事件「%s」（原因：%s），影响异常 %d 个", ev.Title, reason, len(affected)),
			map[string]any{"reason": reason, "affectedAnomalies": affectedIDs, "reopened": reopened})
		return map[string]any{
			"event": ev, "alreadyWithdrawn": false,
			"affectedAnomalies": affectedIDs, "reopenedAnomalies": reopened,
			"flaggedCauses": flagged,
		}, nil
	})
	for _, cr := range calls {
		s.logCall(cr)
	}
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	fresh := seed.BuildRaw()
	calls := s.model.AnalyzeAll(fresh)
	if err := s.store.Replace(fresh); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "重置失败："+err.Error())
		return
	}
	if err := s.store.ResetCalls(); err != nil {
		log.Printf("reset model calls: %v", err)
	}
	for _, cr := range calls {
		s.logCall(cr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": fresh, "modelCalls": len(calls)})
}

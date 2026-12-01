package api

import (
	"net/http"

	"csvquality/internal/mock"
	"csvquality/internal/model"
)

type insightRequest struct {
	DatasetID string `json:"datasetId"`
	IssueKey  string `json:"issueKey"`
	// Direct context (used when no stored issue is referenced).
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Message   string         `json:"message"`
	FieldName string         `json:"fieldName"`
	Value     string         `json:"value"`
	Expected  string         `json:"expected"`
	Detail    map[string]any `json:"detail"`
}

func (s *Server) handleMockInsight(w http.ResponseWriter, r *http.Request) {
	var req insightRequest
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	in := mock.InsightInput{
		Kind: req.Kind, Title: req.Title, Message: req.Message,
		FieldName: req.FieldName, Value: req.Value, Expected: req.Expected, Detail: req.Detail,
	}
	if req.IssueKey != "" && req.DatasetID != "" {
		var found *model.Issue
		var lookupErr error
		s.store.Read(func(st *model.State) {
			ds, err := datasetFromState(st, req.DatasetID)
			if err != nil {
				lookupErr = err
				return
			}
			found = ds.Issues[req.IssueKey]
		})
		if lookupErr != nil {
			writeAPIError(w, http.StatusNotFound, lookupErr.Error())
			return
		}
		if found == nil {
			writeAPIError(w, http.StatusNotFound, "问题不存在："+req.IssueKey)
			return
		}
		in = mock.InsightInput{
			Kind: found.Kind, Title: found.Title, Message: found.Message,
			FieldName: found.FieldName, Value: found.Value, Expected: found.Expected, Detail: found.Detail,
		}
	}
	if in.Kind == "" {
		writeAPIError(w, http.StatusBadRequest, "需要提供 issueKey 或问题上下文")
		return
	}
	out := s.model.Inspect(in)
	now := s.now()
	call := model.ModelCall{
		ID:        "mc_" + now.Format("20060102T150405.000000000"),
		At:        now,
		Model:     out.Model,
		Op:        out.Op,
		DatasetID: req.DatasetID,
		Prompt:    "inspect issue: " + in.Kind + " " + in.FieldName + " " + in.Value,
		Output:    out.Text,
		TokensIn:  out.TokensIn,
		TokensOut: out.TokensOut,
		LatencyMS: out.LatencyMS,
	}
	if err := s.store.Update(func(st *model.State) error {
		st.ModelCalls = append(st.ModelCalls, call)
		if len(st.ModelCalls) > 200 {
			st.ModelCalls = st.ModelCalls[len(st.ModelCalls)-200:]
		}
		return nil
	}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "记录模型调用失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"insight": out, "callId": call.ID})
}

type summaryRequest struct {
	DatasetID string `json:"datasetId"`
}

func (s *Server) handleMockSummary(w http.ResponseWriter, r *http.Request) {
	var req summaryRequest
	_ = decodeJSON(w, r, &req, 64<<10)
	if req.DatasetID == "" {
		writeAPIError(w, http.StatusBadRequest, "缺少 datasetId")
		return
	}
	var input mock.SummaryInput
	s.store.Read(func(st *model.State) {
		ds, err := datasetFromState(st, req.DatasetID)
		if err != nil {
			return
		}
		counts := map[string]int{}
		ignored := 0
		for _, iss := range ds.Issues {
			if iss.State == model.IssueIgnored {
				ignored++
			}
			if iss.State != model.IssueResolved {
				counts[iss.Kind]++
			}
		}
		reran, reused := 0, 0
		if len(ds.Runs) > 0 {
			last := ds.Runs[len(ds.Runs)-1]
			reran, reused = last.Reran, last.Reused
		}
		rows := 0
		if ds.Revision != nil {
			rows = ds.Revision.RowCount
		}
		input = mock.SummaryInput{
			DatasetName: ds.Name, RowCount: rows, Counts: counts,
			Ignored: ignored, ReranRules: reran, ReusedRules: reused,
		}
	})
	if input.DatasetName == "" {
		writeAPIError(w, http.StatusNotFound, "数据集不存在："+req.DatasetID)
		return
	}
	out := s.model.Summarize(input)
	now := s.now()
	call := model.ModelCall{
		ID:        "mc_" + now.Format("20060102T150405.000000000"),
		At:        now,
		Model:     out.Model,
		Op:        out.Op,
		DatasetID: req.DatasetID,
		Prompt:    "summarize quality issues for " + input.DatasetName,
		Output:    out.Text,
		TokensIn:  out.TokensIn,
		TokensOut: out.TokensOut,
		LatencyMS: out.LatencyMS,
	}
	if err := s.store.Update(func(st *model.State) error {
		st.ModelCalls = append(st.ModelCalls, call)
		if len(st.ModelCalls) > 200 {
			st.ModelCalls = st.ModelCalls[len(st.ModelCalls)-200:]
		}
		return nil
	}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "记录模型调用失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": out, "callId": call.ID})
}

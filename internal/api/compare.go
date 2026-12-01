package api

import (
	"errors"
	"net/http"

	"groupcompare/internal/engine"
	"groupcompare/internal/mockai"
	"groupcompare/internal/model"
	"groupcompare/internal/store"
)

func engineSummarize(g model.Group, ms model.MetricStore, start, end string) (model.MetricSummary, error) {
	return engine.Summarize(g, ms, model.Window{Start: start, End: end})
}

type compareReq struct {
	LeftID  string `json:"leftId"`
	RightID string `json:"rightId"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Metric  string `json:"metric"`
}

type compareResp struct {
	Left        model.Snapshot `json:"left"`
	Right       model.Snapshot `json:"right"`
	Window      model.Window   `json:"window"`
	Diffs       []model.Diff   `json:"diffs"`
	Metric      string         `json:"metric"`
	Explanation string         `json:"explanation"`
	Warnings    []string       `json:"warnings"`
}

func validMetric(m string) bool {
	return m == "" || m == "scale" || m == "retention" || m == "conversion"
}

func (s *Server) buildComparison(st *model.PersistedState, req compareReq) (compareResp, error) {
	if req.LeftID == req.RightID {
		return compareResp{}, engine.ErrSameGroup
	}
	lg, ok1 := st.Groups[req.LeftID]
	rg, ok2 := st.Groups[req.RightID]
	if !ok1 || !ok2 {
		return compareResp{}, engine.ErrGroupNotFound
	}
	window := model.Window{Start: req.Start, End: req.End}
	ls, err := engine.Summarize(lg, st.Metrics, window)
	if err != nil {
		return compareResp{}, err
	}
	rs, err := engine.Summarize(rg, st.Metrics, window)
	if err != nil {
		return compareResp{}, err
	}
	diffs := engine.BuildDiffs(ls, rs)
	var warnings []string
	if lg.Segment != rg.Segment {
		warnings = append(warnings, "两个群组分组口径不同，跨口径对比请谨慎并可手动标记不可比")
	}
	explanation := mockai.Explain(ls, rs, diffs, req.Metric)
	return compareResp{
		Left:   model.Snapshot{Group: lg, Summary: ls, CriteriaHash: lg.CriteriaHash, DataVersion: st.Metrics.DataVersion},
		Right:  model.Snapshot{Group: rg, Summary: rs, CriteriaHash: rg.CriteriaHash, DataVersion: st.Metrics.DataVersion},
		Window: window, Diffs: diffs, Metric: req.Metric,
		Explanation: explanation, Warnings: warnings,
	}, nil
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	var req compareReq
	if !decode(w, r, &req) || !validMetric(req.Metric) {
		writeError(w, http.StatusBadRequest, errors.New("请求参数不合法"))
		return
	}
	s.Store.Read(func(st *model.PersistedState) {
		resp, err := s.buildComparison(st, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})
}

type saveReq struct {
	compareReq
	Title string `json:"title"`
}

func (s *Server) handleSaveComparison(w http.ResponseWriter, r *http.Request) {
	var req saveReq
	if !decode(w, r, &req) || !validMetric(req.Metric) {
		writeError(w, http.StatusBadRequest, errors.New("请求参数不合法"))
		return
	}
	var saved *model.Comparison
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		resp, err := s.buildComparison(st, req.compareReq)
		if err != nil {
			return err
		}
		id := s.Store.NextID("cmp")
		title := req.Title
		if title == "" {
			title = resp.Left.Group.Name + " vs " + resp.Right.Group.Name
		}
		c := &model.Comparison{
			ID: id, Title: title, Left: resp.Left, Right: resp.Right,
			Window: resp.Window, Diffs: resp.Diffs, Metric: resp.Metric,
			Explanation: resp.Explanation, Status: engine.StatusCurrent,
			DriftNotes: resp.Warnings, CreatedAt: model.Now(), UpdatedAt: model.Now(),
		}
		engine.RefreshStatus(c, st.Groups, st.Metrics)
		st.Comparisons[id] = c
		saved = c
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleListComparisons(w http.ResponseWriter, r *http.Request) {
	s.Store.Read(func(st *model.PersistedState) {
		writeJSON(w, http.StatusOK, map[string]any{
			"comparisons": store.SortedComparisons(st),
		})
	})
}

func (s *Server) handleGetComparison(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.Store.Read(func(st *model.PersistedState) {
		c, ok := st.Comparisons[id]
		if !ok {
			writeError(w, http.StatusNotFound, errors.New("对比记录不存在"))
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
}

type recomputeReq struct {
	Start  string `json:"start"`
	End    string `json:"end"`
	Metric string `json:"metric"`
	Reason string `json:"reason"`
}

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req recomputeReq
	if !decode(w, r, &req) || !validMetric(req.Metric) {
		writeError(w, http.StatusBadRequest, errors.New("请求参数不合法"))
		return
	}
	var updated *model.Comparison
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		c, ok := st.Comparisons[id]
		if !ok {
			return errors.New("对比记录不存在")
		}
		newWindow := model.Window{}
		if req.Start != "" && req.End != "" {
			newWindow = model.Window{Start: req.Start, End: req.End}
		}
		reason := req.Reason
		if reason == "" {
			reason = "分析员触发重算"
		}
		if _, err := engine.Recompute(c, st.Groups, st.Metrics, newWindow, reason); err != nil {
			return err
		}
		ls, rs := c.Left.Summary, c.Right.Summary
		c.Explanation = mockai.Explain(ls, rs, c.Diffs, req.Metric)
		if req.Metric != "" {
			c.Metric = req.Metric
		}
		updated = c
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type markReq struct {
	Incomparable      bool   `json:"incomparable"`
	Reason            string `json:"reason"`
	AcknowledgeWindow bool   `json:"acknowledgeWindow"`
}

func (s *Server) handleMark(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req markReq
	if !decode(w, r, &req) {
		return
	}
	var updated *model.Comparison
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		c, ok := st.Comparisons[id]
		if !ok {
			return errors.New("对比记录不存在")
		}
		c.ManualIncomparable = req.Incomparable
		c.ManualReason = req.Reason
		if req.AcknowledgeWindow {
			c.WindowIncomparable = false
		}
		engine.RefreshStatus(c, st.Groups, st.Metrics)
		updated = c
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		if _, ok := st.Comparisons[id]; !ok {
			return errors.New("对比记录不存在")
		}
		delete(st.Comparisons, id)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

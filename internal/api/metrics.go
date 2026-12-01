package api

import (
	"errors"
	"math"
	"net/http"

	"groupcompare/internal/engine"
	"groupcompare/internal/model"
)

// seedPoints 为新建群组生成 30 天确定性演示数据。
func seedPoints(id string) []model.DailyPoint {
	// 用 id 字符派生稳定基线，避免依赖随机数。
	var seed int
	for _, ch := range id {
		seed += int(ch)
	}
	baseScale := 5000 + float64(seed%7000)
	baseRet := 0.4 + float64(seed%20)/100
	baseConv := 0.1 + float64(seed%15)/100
	rows := make([]model.DailyPoint, 0, 30)
	for d := 1; d <= 30; d++ {
		wave := math.Sin(float64(d+seed) / 3.0)
		rows = append(rows, model.DailyPoint{
			Date:       "2026-11-" + twoDigit(d),
			Scale:      math.Round(baseScale * (1 + 0.05*wave)),
			Retention:  round4(baseRet + 0.02*wave),
			Conversion: round4(baseConv + 0.01*math.Cos(float64(d)/4.0)),
		})
	}
	return rows
}

func twoDigit(d int) string {
	if d < 10 {
		return "0" + string(rune('0'+d))
	}
	return string(rune('0'+d/10)) + string(rune('0'+d%10))
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	groupID := r.URL.Query().Get("groupId")
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")
	if groupID == "" || start == "" || end == "" {
		writeError(w, http.StatusBadRequest, errors.New("groupId、start、end 均为必填查询参数"))
		return
	}
	s.Store.Read(func(st *model.PersistedState) {
		g, ok := st.Groups[groupID]
		if !ok {
			writeError(w, http.StatusNotFound, engine.ErrGroupNotFound)
			return
		}
		summary, err := engineSummarize(g, st.Metrics, start, end)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"group":   g,
			"summary": summary,
			"points":  filterPoints(st.Metrics.Points[groupID], start, end),
		})
	})
}

func filterPoints(rows []model.DailyPoint, start, end string) []model.DailyPoint {
	out := make([]model.DailyPoint, 0, len(rows))
	for _, p := range rows {
		if p.Date >= start && p.Date <= end {
			out = append(out, p)
		}
	}
	return out
}

type backfillReq struct {
	GroupID  string  `json:"groupId"`
	ScaleAdj float64 `json:"scaleAdj"`
	RetAdj   float64 `json:"retAdj"`
	ConvAdj  float64 `json:"convAdj"`
	Note     string  `json:"note"`
}

// handleBackfill 模拟数据回填：调整某群组历史数据并推进数据版本，
// 随后所有历史对比会被标记为“不可直接用（stale）”，等待重算。
func (s *Server) handleBackfill(w http.ResponseWriter, r *http.Request) {
	var req backfillReq
	if !decode(w, r, &req) {
		return
	}
	if req.GroupID == "" {
		writeError(w, http.StatusBadRequest, errors.New("groupId 必填"))
		return
	}
	tag := model.Now()
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		rows, ok := st.Metrics.Points[req.GroupID]
		if !ok {
			return engine.ErrGroupNotFound
		}
		for i := range rows {
			rows[i].Scale = math.Round(rows[i].Scale * (1 + req.ScaleAdj))
			rows[i].Retention = round4(rows[i].Retention + req.RetAdj)
			rows[i].Conversion = round4(rows[i].Conversion + req.ConvAdj)
			rows[i].BackfillTag = tag
		}
		st.Metrics.Points[req.GroupID] = rows
		st.Metrics.DataVersion++
		st.Metrics.LastBackfill = tag
		st.Metrics.UpdatedAt = tag
		for _, c := range st.Comparisons {
			engine.RefreshStatus(c, st.Groups, st.Metrics)
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dataVersion": s.currentDataVersion(),
		"backfillTag": tag,
		"note":        req.Note,
	})
}

func (s *Server) currentDataVersion() int {
	v := 0
	s.Store.Read(func(st *model.PersistedState) { v = st.Metrics.DataVersion })
	return v
}

package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
)

type server struct {
	store *Store
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()
	s := &server{store: NewStore("data")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/weeks", s.handleWeeks)
	mux.HandleFunc("GET /api/summary", s.handleGetSummary)
	mux.HandleFunc("POST /api/summary/generate", s.handleGenerate)
	mux.HandleFunc("POST /api/summary/recompute", s.handleRecompute)
	mux.HandleFunc("PUT /api/summary", s.handleSave)
	mux.HandleFunc("POST /api/admin/bump", s.handleBump) // 演示用：模拟口径/数据版本变化
	mux.Handle("/", http.FileServer(http.Dir("static")))
	log.Printf("listening on http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string, dataVersion int) {
	writeJSON(w, code, map[string]any{"error": msg, "dataVersion": dataVersion})
}

// handleWeeks 返回可选周次与当前版本信息，供时间筛选。
func (s *server) handleWeeks(w http.ResponseWriter, r *http.Request) {
	data, err := s.store.LoadData()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	specs, err := s.store.LoadSpecs()
	if err != nil {
		writeErr(w, 500, err.Error(), data.DataVersion)
		return
	}
	writeJSON(w, 200, map[string]any{
		"weeks":       data.Weeks,
		"dataVersion": data.DataVersion,
		"specVersion": specs.SpecVersion,
	})
}

// handleGetSummary 返回当前摘要，并实时刷新过期/失效标记。
func (s *server) handleGetSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.store.LoadSummary()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	if sum == nil {
		writeJSON(w, 200, map[string]any{"summary": nil})
		return
	}
	specs, _ := s.store.LoadSpecs()
	data, _ := s.store.LoadData()
	if specs != nil && data != nil {
		RefreshStale(sum, specs, data)
	}
	writeJSON(w, 200, map[string]any{"summary": sum})
}

type generateReq struct {
	ThisWeek string `json:"thisWeek"`
	LastWeek string `json:"lastWeek"`
}

// handleGenerate 全量生成摘要；失败时保留上一版结论并提示数据版本。
func (s *server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求格式错误", 0)
		return
	}
	specs, err := s.store.LoadSpecs()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	data, err := s.store.LoadData()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	sum, err := GenerateSummary(specs, data, req.ThisWeek, req.LastWeek)
	if err != nil {
		prev, _ := s.store.LoadSummary() // 保留上一版结论
		writeJSON(w, 500, map[string]any{
			"error":       err.Error(),
			"dataVersion": data.DataVersion,
			"summary":     prev,
		})
		return
	}
	if err := s.store.SaveSummary(sum); err != nil {
		writeErr(w, 500, err.Error(), data.DataVersion)
		return
	}
	writeJSON(w, 200, map[string]any{"summary": sum})
}

// handleRecompute 只重算受影响段落，保留其余旧分析结论。
func (s *server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	sum, err := s.store.LoadSummary()
	if err != nil || sum == nil {
		writeErr(w, 400, "尚无摘要，请先生成", 0)
		return
	}
	specs, err := s.store.LoadSpecs()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	data, err := s.store.LoadData()
	if err != nil {
		writeErr(w, 500, err.Error(), 0)
		return
	}
	n, rerr := RecomputeAffected(sum, specs, data)
	if err := s.store.SaveSummary(sum); err != nil {
		writeErr(w, 500, err.Error(), data.DataVersion)
		return
	}
	resp := map[string]any{"summary": sum, "recomputed": n}
	if rerr != nil {
		resp["error"] = rerr.Error()
		resp["dataVersion"] = data.DataVersion
	}
	writeJSON(w, 200, resp)
}

type saveReq struct {
	Sections []struct {
		MetricID string `json:"metricId"`
		Analysis string `json:"analysis"`
	} `json:"sections"`
}

// handleSave 保存用户编辑后的分析文案。
func (s *server) handleSave(w http.ResponseWriter, r *http.Request) {
	var req saveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求格式错误", 0)
		return
	}
	sum, err := s.store.LoadSummary()
	if err != nil || sum == nil {
		writeErr(w, 400, "尚无摘要，请先生成", 0)
		return
	}
	edited := map[string]string{}
	for _, sec := range req.Sections {
		edited[sec.MetricID] = sec.Analysis
	}
	for i := range sum.Sections {
		if text, ok := edited[sum.Sections[i].MetricID]; ok {
			sum.Sections[i].Analysis = text
			sum.Sections[i].Edited = true
		}
	}
	if err := s.store.SaveSummary(sum); err != nil {
		writeErr(w, 500, err.Error(), sum.DataVersion)
		return
	}
	writeJSON(w, 200, map[string]any{"summary": sum})
}

// handleBump 演示用：模拟指标口径或数据快照版本变化。
// kind=spec&metric=<id> 提升某指标口径版本；kind=data 提升数据快照版本。
func (s *server) handleBump(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	switch kind {
	case "spec":
		specs, err := s.store.LoadSpecs()
		if err != nil {
			writeErr(w, 500, err.Error(), 0)
			return
		}
		specs.SpecVersion++
		id := r.URL.Query().Get("metric")
		for i := range specs.Metrics {
			if id == "" || specs.Metrics[i].ID == id {
				specs.Metrics[i].Version++
			}
		}
		if err := s.store.SaveSpecs(specs); err != nil {
			writeErr(w, 500, err.Error(), 0)
			return
		}
		writeJSON(w, 200, map[string]any{"specVersion": specs.SpecVersion})
	case "data":
		data, err := s.store.LoadData()
		if err != nil {
			writeErr(w, 500, err.Error(), 0)
			return
		}
		data.DataVersion++
		if err := s.store.SaveData(data); err != nil {
			writeErr(w, 500, err.Error(), 0)
			return
		}
		writeJSON(w, 200, map[string]any{"dataVersion": data.DataVersion})
	default:
		writeErr(w, 400, "kind 需为 spec 或 data", 0)
	}
}

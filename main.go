package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// riskView 是返回给前端的风险视图,附带冲突/过期标记。
type riskView struct {
	*Risk
	Conflict bool         `json:"conflict"`
	Stale    bool         `json:"stale"`
	Signals  []signalView `json:"signals"`
}

type signalView struct {
	Signal
	Stale bool `json:"stale"`
}

func toView(r *Risk, now time.Time) riskView {
	v := riskView{Risk: r, Conflict: r.HasConflict(), Stale: r.HasStale(now)}
	for _, s := range r.Signals {
		v.Signals = append(v.Signals, signalView{Signal: s, Stale: s.Stale(now)})
	}
	return v
}

type server struct {
	store *Store
}

func main() {
	store, err := LoadStore("data/risks.json")
	if err != nil {
		log.Fatal(err)
	}
	srv := &server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/risks", srv.listRisks)
	mux.HandleFunc("POST /api/ingest", srv.ingest)
	mux.HandleFunc("POST /api/risks/{id}/confirm", srv.setStatus("confirmed"))
	mux.HandleFunc("POST /api/risks/{id}/ignore", srv.setStatus("ignored"))
	mux.HandleFunc("POST /api/risks/{id}/reopen", srv.setStatus("open"))
	mux.HandleFunc("POST /api/risks/{id}/assign", srv.assign)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	log.Println("风险看板已启动: http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// listRisks 支持 category / level / status / conflict / stale 筛选。
func (s *server) listRisks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now()
	var out []riskView
	for _, risk := range s.store.List() {
		v := toView(risk, now)
		if c := q.Get("category"); c != "" && v.Category != c {
			continue
		}
		if l := q.Get("level"); l != "" && v.Level != l {
			continue
		}
		if st := q.Get("status"); st != "" && v.Status != st {
			continue
		}
		if q.Get("conflict") == "true" && !v.Conflict {
			continue
		}
		if q.Get("stale") == "true" && !v.Stale {
			continue
		}
		out = append(out, v)
	}
	if out == nil {
		out = []riskView{}
	}
	writeJSON(w, http.StatusOK, out)
}

// ingest 接收任务更新或会议摘要,调用 mock 模型识别风险并合并入库。
func (s *server) ingest(w http.ResponseWriter, r *http.Request) {
	var in IngestInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		writeErr(w, http.StatusBadRequest, "text 不能为空")
		return
	}
	found := analyze(in)
	saved, err := s.store.Upsert(found)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now()
	views := make([]riskView, 0, len(saved))
	for _, risk := range saved {
		views = append(views, toView(risk, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"risks": views, "count": len(views)})
}

func (s *server) setStatus(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := s.store.SetStatus(r.PathValue("id"), status)
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": status})
	}
}

// assign 指派负责人;负责人变化会触发重新确认。
func (s *server) assign(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Owner string `json:"owner"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Owner) == "" {
		writeErr(w, http.StatusBadRequest, "owner 不能为空")
		return
	}
	err := s.store.Assign(r.PathValue("id"), strings.TrimSpace(body.Owner))
	if errors.Is(err, ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "open"})
}

package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"gapanalysis/internal/analyze"
	"gapanalysis/internal/model"
	"gapanalysis/internal/store"
)

type recomputeRequest struct {
	Detail string `json:"detail"`
}

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	detail := "运营手动触发重新计算"
	if r.Body != nil && r.ContentLength != 0 {
		var req recomputeRequest
		if decodeBody(w, r, &req) {
			if req.Detail != "" {
				detail = req.Detail
			}
		} else {
			return
		}
	}
	rep, err := s.recompute(analyze.TriggerManual, detail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	s.addRecomputeAudit(rep)
	writeJSON(w, http.StatusOK, map[string]any{"report": rep})
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"reports": s.store.ReportIndex()})
}

func (s *Server) handleReportGet(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	rep, err := s.store.ReadSnapshot(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "报告快照不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	entries := []model.AuditEntry{}
	s.store.View(func(st *model.State) {
		for i := len(st.Audit) - 1; i >= 0; i-- {
			entries = append(entries, st.Audit[i])
			if len(entries) >= limit {
				break
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"audit": entries})
}

func (s *Server) handleModelCalls(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"calls": s.store.ReadModelCalls(100)})
}

func (s *Server) handleDemoLoad(w http.ResponseWriter, r *http.Request) {
	rep, err := s.SeedDemo()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "载入示例数据失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if entries, err := os.ReadDir(s.store.SnapshotDir()); err == nil {
		for _, e := range entries {
			_ = os.Remove(filepath.Join(s.store.SnapshotDir(), e.Name()))
		}
	}
	_ = os.Remove(s.store.CallLogPath())
	if err := s.store.ReplaceState(model.NewState()); err != nil {
		writeError(w, http.StatusInternalServerError, "重置失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

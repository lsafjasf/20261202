package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"skillgap/internal/analysis"
	"skillgap/internal/mockmodel"
	"skillgap/internal/store"
	"skillgap/internal/types"
)

type Handler struct {
	store *store.Store
}

func New(st *store.Store) *Handler {
	return &Handler{store: st}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", h.getState)
	mux.HandleFunc("GET /api/current", h.getCurrent)
	mux.HandleFunc("POST /api/import", h.importData)
	mux.HandleFunc("POST /api/analyze", h.analyze)
	mux.HandleFunc("GET /api/versions/{v}", h.getVersion)
	mux.HandleFunc("POST /api/reports", h.saveReport)
	mux.HandleFunc("GET /api/reports", h.listReports)
	mux.HandleFunc("GET /api/reports/{id}", h.getReport)
	mux.HandleFunc("GET /api/sample", h.sample)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// getState 返回版本列表与报告列表（不含完整快照，保持轻量）。
func (h *Handler) getState(w http.ResponseWriter, r *http.Request) {
	st := h.store.Snapshot()
	type versionMeta struct {
		Version          int                 `json:"version"`
		Source           string              `json:"source"`
		ImportedAt       string              `json:"importedAt"`
		RequirementCount int                 `json:"requirementCount"`
		MemberCount      int                 `json:"memberCount"`
		Changes          []types.ChangeEntry `json:"changes"`
	}
	metas := []versionMeta{}
	for _, v := range st.Versions {
		metas = append(metas, versionMeta{
			Version: v.Version, Source: v.Source, ImportedAt: v.ImportedAt,
			RequirementCount: v.RequirementCount, MemberCount: v.MemberCount,
			Changes: v.Changes,
		})
	}
	type reportMeta struct {
		ID        string              `json:"id"`
		Title     string              `json:"title"`
		CreatedAt string              `json:"createdAt"`
		Version   int                 `json:"version"`
		Scope     types.AnalysisScope `json:"scope"`
		Summary   map[string]int      `json:"summary"`
	}
	reports := []reportMeta{}
	for _, rp := range st.Reports {
		reports = append(reports, reportMeta{
			ID: rp.ID, Title: rp.Title, CreatedAt: rp.CreatedAt,
			Version: rp.Version, Scope: rp.Scope, Summary: rp.Analysis.Summary,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currentVersion": st.CurrentVersion,
		"versions":       metas,
		"reports":        reports,
		"modelId":        mockmodel.ModelID,
	})
}

func (h *Handler) getCurrent(w http.ResponseWriter, r *http.Request) {
	rec, err := h.store.CurrentData()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (h *Handler) getVersion(w http.ResponseWriter, r *http.Request) {
	var v int
	if _, err := fmt.Sscanf(r.PathValue("v"), "%d", &v); err != nil {
		writeError(w, http.StatusBadRequest, "版本号格式错误")
		return
	}
	rec, err := h.store.Version(v)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (h *Handler) importData(w http.ResponseWriter, r *http.Request) {
	var payload types.ImportPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if err := validate(payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(payload.Source) == "" {
		payload.Source = "手动导入"
	}
	rec, err := h.store.SaveVersion(payload, nowText())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 成员技能和岗位要求同时变化（或任一变化）后立即基于新版本重算缺口。
	analysisResult := analysis.Run(rec, types.AnalysisScope{})
	writeJSON(w, http.StatusCreated, map[string]any{
		"version":  rec,
		"analysis": analysisResult,
	})
}

func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version int                 `json:"version"`
		Scope   types.AnalysisScope `json:"scope"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	var rec types.VersionRecord
	var err error
	if req.Version > 0 {
		rec, err = h.store.Version(req.Version)
	} else {
		rec, err = h.store.CurrentData()
	}
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, analysis.Run(rec, req.Scope))
}

func (h *Handler) saveReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string              `json:"title"`
		Scope types.AnalysisScope `json:"scope"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	rec, err := h.store.CurrentData()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	result := analysis.Run(rec, req.Scope)
	report := types.Report{
		ID:        newID(),
		Title:     strings.TrimSpace(req.Title),
		CreatedAt: nowText(),
		Version:   rec.Version,
		Scope:     req.Scope,
		Analysis:  result,
		Snapshot: types.ImportPayload{
			Source:       rec.Source,
			Requirements: rec.Requirements,
			Members:      rec.Members,
		},
		Changes: rec.Changes,
	}
	if report.Title == "" {
		report.Title = "团队技能差距分析报告 v" + fmt.Sprint(rec.Version)
	}
	if err := h.store.SaveReport(report); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

func (h *Handler) listReports(w http.ResponseWriter, r *http.Request) {
	st := h.store.Snapshot()
	writeJSON(w, http.StatusOK, st.Reports)
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	rp, err := h.store.Report(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (h *Handler) sample(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, SamplePayload())
}

func validate(p types.ImportPayload) error {
	if len(p.Requirements) == 0 {
		return fmt.Errorf("岗位要求不能为空")
	}
	if len(p.Members) == 0 {
		return fmt.Errorf("成员技能不能为空")
	}
	ids := map[string]bool{}
	for i, job := range p.Requirements {
		if strings.TrimSpace(job.Role) == "" {
			return fmt.Errorf("第 %d 条岗位要求缺少角色名称", i+1)
		}
		if len(job.Requirements) == 0 {
			return fmt.Errorf("岗位 %s 没有任何技能要求", job.Role)
		}
		for _, sk := range job.Requirements {
			if sk.Skill == "" {
				return fmt.Errorf("岗位 %s 存在空技能名", job.Role)
			}
			if sk.MinLevel < 1 || sk.MinLevel > 5 {
				return fmt.Errorf("岗位 %s 的技能 %s 等级需在 1-5 之间", job.Role, sk.Skill)
			}
			if sk.Headcount < 1 {
				return fmt.Errorf("岗位 %s 的技能 %s 需求人数至少为 1", job.Role, sk.Skill)
			}
		}
	}
	for i, m := range p.Members {
		if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("第 %d 位成员缺少 ID 或姓名", i+1)
		}
		if ids[m.ID] {
			return fmt.Errorf("成员 ID 重复: %s", m.ID)
		}
		ids[m.ID] = true
		for _, sk := range m.Skills {
			if sk.Level < 1 || sk.Level > 5 {
				return fmt.Errorf("成员 %s 的技能 %s 等级需在 1-5 之间", m.Name, sk.Skill)
			}
		}
	}
	return nil
}

func nowText() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "RPT-" + hex.EncodeToString(b)
}

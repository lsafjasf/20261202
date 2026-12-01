// Package api 用 Go 标准库 net/http 暴露迭代规划接口与静态页面。
package api

import (
	"encoding/json"
	"log"
	"net/http"

	"iterationplanner/internal/model"
	"iterationplanner/internal/planner"
	"iterationplanner/internal/store"
)

type Handler struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(s *store.Store, webDir string) *Handler {
	h := &Handler{store: s, mux: http.NewServeMux()}

	h.mux.HandleFunc("GET /api/state", h.handleState)
	h.mux.HandleFunc("POST /api/tasks/select", h.handleSelect)
	h.mux.HandleFunc("POST /api/capacity", h.handleCapacity)
	h.mux.HandleFunc("POST /api/dependencies", h.handleDependencies)
	h.mux.HandleFunc("POST /api/plan/save", h.handleSave)
	h.mux.HandleFunc("POST /api/recompute", h.handleState)
	// 不指定方法的兜底模式，避免 "GET /" 在所有路径上拦截 POST 请求（返回 405）。
	h.mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) currentView() model.PlanView {
	tasks, members, plan := h.store.Snapshot()
	return planner.Build(tasks, members, plan)
}

func (h *Handler) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.currentView())
}

type selectRequest struct {
	TaskID   string `json:"task_id"`
	Selected bool   `json:"selected"`
}

// handleSelect 移入/移出人工确认任务；重算时人工项会被保留。
func (h *Handler) handleSelect(w http.ResponseWriter, r *http.Request) {
	var req selectRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.TaskID == "" {
		writeError(w, http.StatusBadRequest, errMissing("task_id"))
		return
	}

	_, _, plan := h.store.Snapshot()
	manual := map[string]bool{}
	for _, id := range plan.ManualTaskIDs {
		manual[id] = true
	}
	if req.Selected {
		manual[req.TaskID] = true
	} else {
		delete(manual, req.TaskID)
	}

	ids := make([]string, 0, len(manual))
	for id := range manual {
		ids = append(ids, id)
	}
	if err := h.store.SetManualTasks(ids); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, h.currentView())
}

type capacityRequest struct {
	MemberID string `json:"member_id"`
	Capacity int    `json:"capacity"`
}

// handleCapacity 修改成员容量后立即重算建议，人工范围保持不变。
func (h *Handler) handleCapacity(w http.ResponseWriter, r *http.Request) {
	var req capacityRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.MemberID == "" {
		writeError(w, http.StatusBadRequest, errMissing("member_id"))
		return
	}
	if err := h.store.UpdateMemberCapacity(req.MemberID, req.Capacity); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	log.Printf("容量变更: %s -> %d 人天，触发重算", req.MemberID, req.Capacity)
	writeJSON(w, http.StatusOK, h.currentView())
}

type dependenciesRequest struct {
	TaskID    string   `json:"task_id"`
	DependsOn []string `json:"depends_on"`
}

// handleDependencies 修改任务依赖后立即重算建议，人工范围保持不变。
func (h *Handler) handleDependencies(w http.ResponseWriter, r *http.Request) {
	var req dependenciesRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.TaskID == "" {
		writeError(w, http.StatusBadRequest, errMissing("task_id"))
		return
	}
	if req.DependsOn == nil {
		req.DependsOn = []string{}
	}
	if err := h.store.UpdateTaskDependencies(req.TaskID, req.DependsOn); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	log.Printf("依赖变更: %s -> %v，触发重算", req.TaskID, req.DependsOn)
	writeJSON(w, http.StatusOK, h.currentView())
}

// handleSave 保存当前完整范围（人工 + 建议）。
func (h *Handler) handleSave(w http.ResponseWriter, r *http.Request) {
	view := h.currentView()
	if _, err := h.store.SavePlan(view.ScopeIDs); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, h.currentView())
}

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("写响应失败: %v", err)
	}
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, errorBody{Error: err.Error()})
}

func errMissing(field string) error {
	return &badRequest{msg: "缺少必填字段: " + field}
}

type badRequest struct{ msg string }

func (e *badRequest) Error() string { return e.msg }

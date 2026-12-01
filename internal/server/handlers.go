package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"reqbreak/internal/alignment"
	"reqbreak/internal/model"
)

var errNoRequirement = errors.New("no requirement submitted")

func (s *Server) patchTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Title  *string `json:"title"`
		Owner  *string `json:"owner"`
		Status *string `json:"status"`
	}
	if !decode(w, r, &req) {
		return
	}
	err := s.store.Update(func(ws *model.Workspace) error {
		task := findTask(ws, id)
		if task == nil || task.Deleted {
			return storeErrNotFound
		}
		if req.Title != nil && *req.Title != "" {
			task.Title = *req.Title
			task.TitleEdited = true
		}
		if req.Owner != nil {
			task.Owner = *req.Owner
		}
		if req.Status != nil {
			if !validStatus(*req.Status) {
				return errors.New("非法状态，可选 todo/in_progress/done")
			}
			task.Status = *req.Status
		}
		task.UpdatedAt = nowText()
		return nil
	})
	if err == storeErrNotFound {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Update(func(ws *model.Workspace) error {
		task := findTask(ws, id)
		if task == nil || task.Deleted {
			return storeErrNotFound
		}
		task.Deleted = true
		task.UpdatedAt = nowText()
		return nil
	})
	if err == storeErrNotFound {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) mergeTasks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs   []string `json:"ids"`
		Title string   `json:"title"`
	}
	if !decode(w, r, &req) {
		return
	}
	err := s.store.Update(func(ws *model.Workspace) error {
		_, err := alignment.MergeTasks(ws, req.IDs, req.Title)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) patchCriterion(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	criterionID := r.PathValue("cid")
	var req struct {
		Text      *string `json:"text"`
		Confirmed *bool   `json:"confirmed"`
	}
	if !decode(w, r, &req) {
		return
	}
	err := s.store.Update(func(ws *model.Workspace) error {
		task := findTask(ws, taskID)
		if task == nil || task.Deleted {
			return storeErrNotFound
		}
		for i := range task.Criteria {
			if task.Criteria[i].ID != criterionID {
				continue
			}
			if req.Text != nil {
				task.Criteria[i].Text = *req.Text
			}
			if req.Confirmed != nil {
				task.Criteria[i].Confirmed = *req.Confirmed
			}
			task.UpdatedAt = nowText()
			return nil
		}
		return storeErrNotFound
	})
	if err == storeErrNotFound {
		writeError(w, http.StatusNotFound, "验收条件不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) listConflicts(w http.ResponseWriter, r *http.Request) {
	ws := s.store.Snapshot()
	writeJSON(w, http.StatusOK, ws.Conflicts)
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Resolution string `json:"resolution"`
	}
	if !decode(w, r, &req) || (req.Resolution != "keep" && req.Resolution != "accept") {
		writeError(w, http.StatusBadRequest, "resolution 必须是 keep 或 accept")
		return
	}
	err := s.store.Update(func(ws *model.Workspace) error {
		return alignment.ResolveConflict(ws, id, req.Resolution)
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": s.store.Snapshot()})
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Reports)
}

func findTask(ws *model.Workspace, id string) *model.Task {
	for i := range ws.Tasks {
		if ws.Tasks[i].ID == id {
			return &ws.Tasks[i]
		}
	}
	return nil
}

var storeErrNotFound = errors.New("not found")

func validStatus(s string) bool {
	return s == model.StatusTodo || s == model.StatusInProgress || s == model.StatusDone
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339)
}

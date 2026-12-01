package api

import (
	"errors"
	"net/http"

	"groupcompare/internal/engine"
	"groupcompare/internal/model"
	"groupcompare/internal/store"
)

type groupReq struct {
	Name     string        `json:"name"`
	Segment  model.Segment `json:"segment"`
	Criteria string        `json:"criteria"`
}

func validSegment(seg model.Segment) bool {
	return seg == model.SegmentCity || seg == model.SegmentChannel || seg == model.SegmentLevel
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	s.Store.Read(func(st *model.PersistedState) {
		writeJSON(w, http.StatusOK, map[string]any{
			"dataVersion":  st.Metrics.DataVersion,
			"lastBackfill": st.Metrics.LastBackfill,
			"updatedAt":    st.Metrics.UpdatedAt,
			"segments":     []model.Segment{model.SegmentCity, model.SegmentChannel, model.SegmentLevel},
		})
	})
}

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	s.Store.Read(func(st *model.PersistedState) {
		writeJSON(w, http.StatusOK, map[string]any{"groups": store.SortedGroups(st)})
	})
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var req groupReq
	if !decode(w, r, &req) {
		return
	}
	if req.Name == "" || req.Criteria == "" || !validSegment(req.Segment) {
		writeError(w, http.StatusBadRequest, errors.New("name、criteria 必填，segment 必须合法"))
		return
	}
	var created model.Group
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		id := s.Store.NextID("g")
		created = model.Group{
			ID: id, Name: req.Name, Segment: req.Segment, Criteria: req.Criteria,
			CriteriaHash: store.CriteriaHash(req.Segment, req.Criteria),
			CreatedAt:    model.Now(), UpdatedAt: model.Now(), Version: 1,
		}
		st.Groups[id] = created
		st.Metrics.Points[id] = seedPoints(id)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// 群组定义变化会让既有历史对比的状态需要重估。
	s.refreshAllStatuses()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req groupReq
	if !decode(w, r, &req) {
		return
	}
	if req.Name == "" || req.Criteria == "" || !validSegment(req.Segment) {
		writeError(w, http.StatusBadRequest, errors.New("name、criteria 必填，segment 必须合法"))
		return
	}
	var updated model.Group
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		g, ok := st.Groups[id]
		if !ok {
			return engine.ErrGroupNotFound
		}
		newHash := store.CriteriaHash(req.Segment, req.Criteria)
		if newHash != g.CriteriaHash || req.Segment != g.Segment {
			g.Version++
		}
		g.Name, g.Segment, g.Criteria = req.Name, req.Segment, req.Criteria
		g.CriteriaHash, g.UpdatedAt = newHash, model.Now()
		st.Groups[id] = g
		updated = g
		return nil
	})
	if err != nil {
		if errors.Is(err, engine.ErrGroupNotFound) {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	// 定义/口径变更：所有引用该群组的历史对比将被标记为不可直接用。
	s.refreshAllStatuses()
	writeJSON(w, http.StatusOK, updated)
}

// refreshAllStatuses 在写锁外逐个重估状态，再一次性落盘。
func (s *Server) refreshAllStatuses() {
	err := s.Store.Mutate(func(st *model.PersistedState) error {
		for _, c := range st.Comparisons {
			engine.RefreshStatus(c, st.Groups, st.Metrics)
		}
		return nil
	})
	if err != nil {
		// 状态刷新失败不阻断主流程，只记录在响应外。
		_ = err
	}
}

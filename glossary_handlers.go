package main

import (
	"net/http"
	"strconv"
	"time"
)

// ---- 术语表 ----

func (s *server) handleGlossaries(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.store.mu.RLock()
		defer s.store.mu.RUnlock()
		list := make([]*Glossary, 0, len(s.store.Glossaries))
		for _, g := range s.store.Glossaries {
			list = append(list, g)
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			Name  string `json:"name"`
			Terms []Term `json:"terms"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Name == "" {
			writeErr(w, http.StatusBadRequest, "术语表名称不能为空")
			return
		}
		for i := range req.Terms {
			if req.Terms[i].ID == "" {
				req.Terms[i].ID = newID()
			}
		}
		g := &Glossary{ID: newID(), Name: req.Name, Versions: []GlossaryVersion{
			{Version: 1, CreatedAt: time.Now(), Terms: req.Terms},
		}}
		s.store.mu.Lock()
		defer s.store.mu.Unlock()
		s.store.Glossaries[g.ID] = g
		if err := s.store.save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, g)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleGlossary 路由 /api/glossaries/{id}/versions[/{v}/terms]。
func (s *server) handleGlossary(w http.ResponseWriter, r *http.Request) {
	id := pathPart(r, 2)
	action := pathPart(r, 3)

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	g, ok := s.store.Glossaries[id]
	if !ok {
		writeErr(w, http.StatusNotFound, "术语表不存在")
		return
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		writeJSON(w, http.StatusOK, g)
	case r.Method == http.MethodPost && action == "versions":
		// 基于提交内容另存为新版本。
		var req struct {
			Terms []Term `json:"terms"`
		}
		if !decode(w, r, &req) {
			return
		}
		for i := range req.Terms {
			if req.Terms[i].ID == "" {
				req.Terms[i].ID = newID()
			}
		}
		v := GlossaryVersion{Version: g.latestVersion() + 1, CreatedAt: time.Now(), Terms: req.Terms}
		g.Versions = append(g.Versions, v)
		s.recordGlossaryUpdate(g, v.Version)
		if err := s.store.save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, g)
	case r.Method == http.MethodPut && action == "versions" && pathPart(r, 5) == "terms":
		// 更新指定版本的术语内容。
		v, err := strconv.Atoi(pathPart(r, 4))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "版本号无效")
			return
		}
		gv := g.version(v)
		if gv == nil {
			writeErr(w, http.StatusNotFound, "术语表版本不存在")
			return
		}
		var req struct {
			Terms []Term `json:"terms"`
		}
		if !decode(w, r, &req) {
			return
		}
		for i := range req.Terms {
			if req.Terms[i].ID == "" {
				req.Terms[i].ID = newID()
			}
		}
		gv.Terms = req.Terms
		s.recordGlossaryUpdate(g, v)
		if err := s.store.save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, g)
	default:
		writeErr(w, http.StatusNotFound, "未知接口")
	}
}

// recordGlossaryUpdate 为绑定该术语表的项目记录术语表更新历史。
func (s *server) recordGlossaryUpdate(g *Glossary, version int) {
	for _, p := range s.store.Projects {
		if p.GlossaryID == g.ID {
			s.store.addHistory(HistoryEntry{
				ProjectID: p.ID, Timestamp: time.Now(), Action: "glossary_update",
				Detail: "术语表「" + g.Name + "」更新至 v" + itoa(version) + "，请重新分析或切换版本",
			})
		}
	}
}

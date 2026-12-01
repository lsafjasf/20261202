package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type server struct {
	store *Store
	model mockModel
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 JSON 请求体: "+err.Error())
		return false
	}
	return true
}

// pathPart 返回 /api/<res>/<id>/... 中第 n 段（0 起，"api" 为 0）。
func pathPart(r *http.Request, n int) string {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if n < len(parts) {
		return parts[n]
	}
	return ""
}

// ---- 项目 ----

type createProjectReq struct {
	Name            string `json:"name"`
	Source          string `json:"source"`
	Translation     string `json:"translation"`
	GlossaryID      string `json:"glossaryId"`
	GlossaryVersion int    `json:"glossaryVersion"`
}

func (s *server) handleProjects(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.store.mu.RLock()
		defer s.store.mu.RUnlock()
		list := make([]*Project, 0, len(s.store.Projects))
		for _, p := range s.store.Projects {
			list = append(list, p)
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req createProjectReq
		if !decode(w, r, &req) {
			return
		}
		s.store.mu.Lock()
		defer s.store.mu.Unlock()
		g, ok := s.store.Glossaries[req.GlossaryID]
		if !ok {
			writeErr(w, http.StatusBadRequest, "术语表不存在")
			return
		}
		gv := g.version(req.GlossaryVersion)
		if gv == nil {
			writeErr(w, http.StatusBadRequest, "术语表版本不存在")
			return
		}
		srcLines := splitSegments(req.Source)
		tgtLines := splitSegments(req.Translation)
		n := len(srcLines)
		if len(tgtLines) > n {
			n = len(tgtLines)
		}
		p := &Project{
			ID:              newID(),
			Name:            req.Name,
			GlossaryID:      req.GlossaryID,
			GlossaryVersion: req.GlossaryVersion,
			CreatedAt:       time.Now(),
		}
		for i := 0; i < n; i++ {
			seg := Segment{ID: newID(), Index: i + 1}
			if i < len(srcLines) {
				seg.Source = srcLines[i]
			}
			if i < len(tgtLines) {
				seg.Translation = tgtLines[i]
			}
			p.Segments = append(p.Segments, seg)
		}
		analyze(p, gv, nil, s.model)
		s.store.Projects[p.ID] = p
		if err := s.store.save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, p)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *server) getProject(w http.ResponseWriter, id string) *Project {
	p, ok := s.store.Projects[id]
	if !ok {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return nil
	}
	return p
}

// handleProject 路由 /api/projects/{id}[/<action>[/<sub>]]。
func (s *server) handleProject(w http.ResponseWriter, r *http.Request) {
	id := pathPart(r, 2)
	action := pathPart(r, 3)
	sub := pathPart(r, 4)

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	p := s.getProject(w, id)
	if p == nil {
		return
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		writeJSON(w, http.StatusOK, p)
	case r.Method == http.MethodGet && action == "history":
		writeJSON(w, http.StatusOK, s.store.History[p.ID])
	case r.Method == http.MethodPost && action == "apply":
		s.applyIssue(w, p, sub)
	case r.Method == http.MethodPut && action == "segments":
		s.editSegment(w, r, p, sub)
	case r.Method == http.MethodPost && action == "version":
		s.switchVersion(w, r, p)
	case r.Method == http.MethodPost && action == "reanalyze":
		s.reanalyze(w, p)
	default:
		writeErr(w, http.StatusNotFound, "未知接口")
	}
}

func (s *server) applyIssue(w http.ResponseWriter, p *Project, issueID string) {
	before, after, ok := applyIssue(p, issueID)
	if !ok {
		writeErr(w, http.StatusNotFound, "建议不存在或已处理")
		return
	}
	s.store.addHistory(HistoryEntry{
		ProjectID: p.ID, SegmentID: segmentOfIssue(p, issueID),
		Timestamp: time.Now(), Action: "replace",
		Before: before, After: after, Detail: "应用术语建议",
	})
	if err := s.store.save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func segmentOfIssue(p *Project, issueID string) string {
	for _, is := range p.Issues {
		if is.ID == issueID {
			return is.SegmentID
		}
	}
	return ""
}

func (s *server) editSegment(w http.ResponseWriter, r *http.Request, p *Project, segID string) {
	var req struct {
		Translation string `json:"translation"`
	}
	if !decode(w, r, &req) {
		return
	}
	for i := range p.Segments {
		seg := &p.Segments[i]
		if seg.ID != segID {
			continue
		}
		before := seg.Translation
		seg.Translation = req.Translation
		s.store.addHistory(HistoryEntry{
			ProjectID: p.ID, SegmentID: seg.ID,
			Timestamp: time.Now(), Action: "edit",
			Before: before, After: req.Translation, Detail: "手动编辑译文",
		})
		g := s.store.Glossaries[p.GlossaryID]
		if g != nil {
			analyze(p, g.version(p.GlossaryVersion), nil, s.model)
		}
		if err := s.store.save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, p)
		return
	}
	writeErr(w, http.StatusNotFound, "段落不存在")
}

func (s *server) switchVersion(w http.ResponseWriter, r *http.Request, p *Project) {
	var req struct {
		Version int `json:"version"`
	}
	if !decode(w, r, &req) {
		return
	}
	g := s.store.Glossaries[p.GlossaryID]
	if g == nil {
		writeErr(w, http.StatusBadRequest, "术语表不存在")
		return
	}
	gv := g.version(req.Version)
	if gv == nil {
		writeErr(w, http.StatusBadRequest, "术语表版本不存在")
		return
	}
	old := p.GlossaryVersion
	p.GlossaryVersion = req.Version
	analyze(p, gv, g.version(old), s.model) // 对比旧版本，标记受影响段落
	affected := 0
	for _, seg := range p.Segments {
		if seg.Affected {
			affected++
		}
	}
	s.store.addHistory(HistoryEntry{
		ProjectID: p.ID, Timestamp: time.Now(), Action: "version_switch",
		Detail: "术语表版本 v" + itoa(old) + " → v" + itoa(req.Version) +
			"，受影响段落 " + itoa(affected) + " 个",
	})
	if err := s.store.save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) reanalyze(w http.ResponseWriter, p *Project) {
	g := s.store.Glossaries[p.GlossaryID]
	if g == nil {
		writeErr(w, http.StatusBadRequest, "术语表不存在")
		return
	}
	analyze(p, g.version(p.GlossaryVersion), nil, s.model)
	if err := s.store.save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

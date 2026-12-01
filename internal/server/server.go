package server

import (
	"embed"
	"io/fs"
	"net/http"

	"reqbreak/internal/alignment"
	"reqbreak/internal/mockmodel"
	"reqbreak/internal/model"
	"reqbreak/internal/store"
)

//go:embed all:webassets
var assets embed.FS

// Server 持有存储并注册全部 HTTP 路由。
type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

// New 构造路由。staticRoot 为 embed 内静态目录。
func New(st *store.Store) (*Server, error) {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/workspace", s.getWorkspace)
	s.mux.HandleFunc("POST /api/requirements", s.submitRequirement)
	s.mux.HandleFunc("POST /api/revisions", s.reviseRequirement)
	s.mux.HandleFunc("PATCH /api/tasks/{id}", s.patchTask)
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.deleteTask)
	s.mux.HandleFunc("POST /api/tasks/merge", s.mergeTasks)
	s.mux.HandleFunc("PATCH /api/tasks/{id}/criteria/{cid}", s.patchCriterion)
	s.mux.HandleFunc("GET /api/conflicts", s.listConflicts)
	s.mux.HandleFunc("POST /api/conflicts/{id}/resolve", s.resolveConflict)
	s.mux.HandleFunc("GET /api/reports", s.listReports)

	static, err := fs.Sub(assets, "webassets")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(static))
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) submitRequirement(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RawText string `json:"rawText"`
	}
	if !decode(w, r, &req) || req.RawText == "" {
		writeError(w, http.StatusBadRequest, "rawText 不能为空")
		return
	}
	var report *model.RevisionReport
	err := s.store.Update(func(ws *model.Workspace) error {
		if ws.Requirement.Version > 0 {
			// 已有需求时走修订流程而不是覆盖。
			rep := alignment.Revise(ws, req.RawText)
			report = &rep
			return nil
		}
		items := mockmodel.Parse(req.RawText)
		tasks := mockmodel.GenerateTasks(items, req.RawText, &ws.Seq)
		ws.Requirement = model.Requirement{
			Version: 1, RawText: req.RawText, Items: items,
			UpdatedAt: nowText(),
		}
		ws.Tasks = tasks
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace": s.store.Snapshot(), "report": report,
	})
}

func (s *Server) reviseRequirement(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RawText string `json:"rawText"`
	}
	if !decode(w, r, &req) || req.RawText == "" {
		writeError(w, http.StatusBadRequest, "rawText 不能为空")
		return
	}
	var rep model.RevisionReport
	err := s.store.Update(func(ws *model.Workspace) error {
		if ws.Requirement.Version == 0 {
			return errNoRequirement
		}
		rep = alignment.Revise(ws, req.RawText)
		return nil
	})
	if err == errNoRequirement {
		writeError(w, http.StatusConflict, "请先提交初始需求")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace": s.store.Snapshot(), "report": rep,
	})
}

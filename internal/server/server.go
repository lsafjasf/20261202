// Package server wires HTTP routes to the report service.
package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"weeklyreport/internal/service"
	"weeklyreport/internal/store"
)

//go:embed static
var staticFS embed.FS

type Server struct {
	store   *store.Store
	service *service.Service
	mux     *http.ServeMux
}

func New(dataDir string) (*Server, error) {
	st, err := store.New(dataDir)
	if err != nil {
		return nil, err
	}
	server := &Server{
		store:   st,
		service: service.New(st),
		mux:     http.NewServeMux(),
	}
	server.routes()
	return server, nil
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/tasks", s.listTasks)
	s.mux.HandleFunc("POST /api/tasks", s.createTask)
	s.mux.HandleFunc("PUT /api/tasks/{id}/status", s.updateTaskStatus)
	s.mux.HandleFunc("GET /api/meetings", s.listMeetings)
	s.mux.HandleFunc("GET /api/risks", s.listRisks)

	s.mux.HandleFunc("GET /api/reports", s.listReports)
	s.mux.HandleFunc("POST /api/reports", s.createReport)
	s.mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	s.mux.HandleFunc("POST /api/reports/{id}/recalculate", s.recalculate)
	s.mux.HandleFunc("PUT /api/reports/{id}/sections/{section}/items/{item}", s.updateItem)
	s.mux.HandleFunc("PUT /api/reports/{id}/sections/{section}/lock", s.setLock)
	s.mux.HandleFunc("POST /api/reports/{id}/send", s.sendReport)
	s.mux.HandleFunc("GET /api/reports/{id}/export", s.exportReport)

	staticRoot, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(staticRoot))
}

func (s *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mux.ServeHTTP(writer, request)
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func decode(request *http.Request, target any) error {
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

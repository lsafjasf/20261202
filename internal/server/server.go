package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"scheduler/internal/mockmodel"
	"scheduler/internal/scheduler"
	"scheduler/internal/store"
)

type Server struct {
	store  *store.Store
	engine *scheduler.Engine
	model  *mockmodel.Model
	mux    *http.ServeMux
}

type APIResponse struct {
	Version  int                 `json:"version"`
	Tasks    []*scheduler.Task   `json:"tasks"`
	Settings scheduler.Settings  `json:"settings"`
	Schedule *scheduler.Schedule `json:"schedule"`
}

func New(st *store.Store, engine *scheduler.Engine, model *mockmodel.Model) *Server {
	s := &Server{store: st, engine: engine, model: model, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/import", s.handleImport)
	s.mux.HandleFunc("PATCH /api/tasks/{id}", s.handlePatchTask)
	s.mux.HandleFunc("POST /api/replan", s.handleReplan)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("POST /api/reset", s.handleReset)
	s.mux.Handle("GET /", http.FileServer(http.Dir("web")))
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.respondState(w, r)
}

type importRequest struct {
	Text string `json:"text"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lines := strings.Split(req.Text, "\n")
	parsed := s.model.Parse(lines)
	if len(parsed) == 0 {
		writeError(w, http.StatusBadRequest, "未解析到任何行动项")
		return
	}

	_, err := s.store.Mutate(func(state *store.State) error {
		base := len(state.Tasks)
		ids := make([]string, len(parsed))
		for i := range parsed {
			ids[i] = taskID(base + i + 1)
		}
		defaultDue, err := scheduler.AddDays(state.Settings.StartDay, 13)
		if err != nil {
			return err
		}
		for i, item := range parsed {
			id := ids[i]
			due := item.Due
			if due == "" {
				due = defaultDue
			}
			duration := item.DurationMin
			if duration < 15 {
				duration = 15
			}
			dependsOn := make([]string, 0, len(item.DependsOn))
			for _, seq := range item.DependsOn {
				if seq >= 1 && seq <= len(ids) {
					dependsOn = append(dependsOn, ids[seq-1])
				}
			}
			state.Tasks = append(state.Tasks, &scheduler.Task{
				ID: id, Title: item.Title, Raw: linesOf(req.Text)[i],
				DurationMin: duration, Due: due, DependsOn: dependsOn,
				Blocked: item.Blocked, ImportedAt: time.Now(),
			})
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.respondState(w, r)
}

type patchTaskRequest struct {
	Day         *string `json:"day"`
	Locked      *bool   `json:"locked"`
	Blocked     *bool   `json:"blocked"`
	DurationMin *int    `json:"durationMin"`
	Title       *string `json:"title"`
	Due         *string `json:"due"`
}

func (s *Server) handlePatchTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req patchTaskRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	_, err := s.store.Mutate(func(state *store.State) error {
		var target *scheduler.Task
		for _, task := range state.Tasks {
			if task.ID == id {
				target = task
				break
			}
		}
		if target == nil {
			return errors.New("任务不存在: " + id)
		}
		if req.Day != nil {
			if target.Locked && *req.Day != target.Day {
				return errors.New("任务已人工锁定，不能移动: " + id)
			}
			target.Day = *req.Day
		}
		if req.Locked != nil {
			if *req.Locked && !target.Locked {
				target.Day = currentScheduledDay(target.ID, state.Tasks, state.Settings)
			}
			target.Locked = *req.Locked
		}
		if req.Blocked != nil {
			target.Blocked = *req.Blocked
		}
		if req.DurationMin != nil {
			if *req.DurationMin < 15 {
				return errors.New("预计时长不能小于 15 分钟")
			}
			target.DurationMin = *req.DurationMin
		}
		if req.Title != nil {
			target.Title = *req.Title
		}
		if req.Due != nil {
			if _, err := scheduler.ParseDay(*req.Due); err != nil {
				return errors.New("截止时间格式应为 YYYY-MM-DD")
			}
			target.Due = *req.Due
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.respondState(w, r)
}

// currentScheduledDay 用引擎现场计算锁定时刻的排期日，保证锁定项日后重排不丢失位置。
func currentScheduledDay(id string, tasks []*scheduler.Task, settings scheduler.Settings) string {
	copies := make([]*scheduler.Task, len(tasks))
	for i, task := range tasks {
		copyTask := *task
		copies[i] = &copyTask
	}
	for _, task := range scheduler.New().Run(copies, settings).Tasks {
		if task.ID == id {
			return task.Day
		}
	}
	return ""
}

func (s *Server) handleReplan(w http.ResponseWriter, r *http.Request) {
	s.respondState(w, r)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var settings scheduler.Settings
	if err := decode(r, &settings); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := scheduler.ParseDay(settings.StartDay); err != nil {
		writeError(w, http.StatusBadRequest, "startDay 格式应为 YYYY-MM-DD")
		return
	}
	if settings.DailyMin <= 0 {
		writeError(w, http.StatusBadRequest, "dailyMin 必须为正数")
		return
	}
	_, err := s.store.Mutate(func(state *store.State) error {
		if settings.MaxHorizonDays <= 0 {
			settings.MaxHorizonDays = state.Settings.MaxHorizonDays
		}
		state.Settings = settings
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.respondState(w, r)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	_, err := s.store.Mutate(func(state *store.State) error {
		state.Tasks = []*scheduler.Task{}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.respondState(w, r)
}

func (s *Server) respondState(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.Snapshot()
	tasks := make([]*scheduler.Task, len(snapshot.Tasks))
	for i, task := range snapshot.Tasks {
		copyTask := *task
		tasks[i] = &copyTask
	}
	schedule := s.engine.Run(tasks, snapshot.Settings)
	writeJSON(w, http.StatusOK, APIResponse{
		Version: snapshot.Version, Tasks: schedule.Tasks,
		Settings: snapshot.Settings, Schedule: schedule,
	})
}

func taskID(seq int) string {
	return "t" + time.Now().Format("20060102") + "-" + strconv.Itoa(seq)
}

func linesOf(text string) []string {
	raw := strings.Split(text, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) != "" {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

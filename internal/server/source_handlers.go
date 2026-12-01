package server

import (
	"errors"
	"net/http"
	"time"

	"weeklyreport/internal/model"
	"weeklyreport/internal/store"
)

func (s *Server) listTasks(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.store.ListTasks())
}

type createTaskRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	DueDate     string `json:"dueDate"`
}

func (s *Server) createTask(writer http.ResponseWriter, request *http.Request) {
	var body createTaskRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	if body.Title == "" {
		writeError(writer, http.StatusBadRequest, "任务标题不能为空")
		return
	}
	task, err := s.store.CreateTask(model.Task{
		Title:       body.Title,
		Description: body.Description,
		Owner:       body.Owner,
		DueDate:     body.DueDate,
	}, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(writer, http.StatusCreated, task)
}

type statusRequest struct {
	Status string `json:"status"`
}

func (s *Server) updateTaskStatus(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	var body statusRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	if !model.ValidTaskStatus(body.Status) {
		writeError(writer, http.StatusBadRequest, "未知任务状态: "+body.Status)
		return
	}
	task, regressed, err := s.store.UpdateTaskStatus(
		id, body.Status, time.Now().UTC().Format(time.RFC3339))
	if errors.Is(err, store.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"task": task, "regressed": regressed})
}

func (s *Server) listMeetings(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.store.ListMeetings())
}

func (s *Server) listRisks(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.store.ListRisks())
}

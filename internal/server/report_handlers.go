package server

import (
	"errors"
	"net/http"
	"strconv"

	"weeklyreport/internal/model"
	"weeklyreport/internal/service"
)

func (s *Server) listReports(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.store.ListReports())
}

type createReportRequest struct {
	Title      string   `json:"title"`
	WeekStart  string   `json:"weekStart"`
	WeekEnd    string   `json:"weekEnd"`
	TaskIDs    []string `json:"taskIds"`
	MeetingIDs []string `json:"meetingIds"`
	RiskIDs    []string `json:"riskIds"`
}

func (s *Server) createReport(writer http.ResponseWriter, request *http.Request) {
	var body createReportRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	if body.WeekStart == "" || body.WeekEnd == "" {
		writeError(writer, http.StatusBadRequest, "周报周期不能为空")
		return
	}
	report, err := s.service.CreateReport(service.CreateReportInput{
		Title:      body.Title,
		WeekStart:  body.WeekStart,
		WeekEnd:    body.WeekEnd,
		TaskIDs:    body.TaskIDs,
		MeetingIDs: body.MeetingIDs,
		RiskIDs:    body.RiskIDs,
	})
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, http.StatusCreated, report)
}

// reportDetail bundles a report with its pending recalculation triggers.
type reportDetail struct {
	model.Report
	Triggers []service.Trigger `json:"triggers"`
}

func (s *Server) getReport(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	report, ok := s.store.GetReport(id)
	if !ok {
		writeError(writer, http.StatusNotFound, "报告不存在")
		return
	}
	triggers, err := s.service.Triggers(id)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, reportDetail{Report: report, Triggers: triggers})
}

type recalcRequest struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

func (s *Server) recalculate(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	var body recalcRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	if body.Reason == "" {
		body.Reason = model.ReasonManual
	}
	report, changed, err := s.service.Recalculate(id, body.Reason, body.Detail)
	if errors.Is(err, service.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "报告不存在")
		return
	}
	if errors.Is(err, service.ErrReportLocked) {
		writeError(writer, http.StatusConflict, "报告已发送，内容保持不变")
		return
	}
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"report": report, "recalculatedSections": changed})
}

type updateItemRequest struct {
	Text string `json:"text"`
}

func (s *Server) updateItem(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	sectionKey := request.PathValue("section")
	itemID := request.PathValue("item")

	var body updateItemRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	report, err := s.service.UpdateItemText(id, sectionKey, itemID, body.Text)
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(writer, http.StatusNotFound, "报告不存在")
	case errors.Is(err, service.ErrReportLocked):
		writeError(writer, http.StatusConflict, "报告已发送，不可编辑")
	case errors.Is(err, service.ErrSectionLocked):
		writeError(writer, http.StatusConflict, "该段落已锁定，不可编辑")
	case errors.Is(err, service.ErrBadSection):
		writeError(writer, http.StatusBadRequest, "未知段落")
	case err != nil:
		writeError(writer, http.StatusBadRequest, err.Error())
	default:
		writeJSON(writer, http.StatusOK, report)
	}
}

type lockRequest struct {
	Locked bool `json:"locked"`
}

func (s *Server) setLock(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	sectionKey := request.PathValue("section")
	var body lockRequest
	if err := decode(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	report, err := s.service.SetSectionLocked(id, sectionKey, body.Locked)
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(writer, http.StatusNotFound, "报告不存在")
	case errors.Is(err, service.ErrReportLocked):
		writeError(writer, http.StatusConflict, "报告已发送，锁定状态不可变更")
	case errors.Is(err, service.ErrSectionLocked):
		writeError(writer, http.StatusConflict, "该段落已锁定")
	case errors.Is(err, service.ErrBadSection):
		writeError(writer, http.StatusBadRequest, "未知段落")
	case err != nil:
		writeError(writer, http.StatusBadRequest, err.Error())
	default:
		writeJSON(writer, http.StatusOK, report)
	}
}

func (s *Server) sendReport(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	report, err := s.service.Send(id)
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(writer, http.StatusNotFound, "报告不存在")
	case errors.Is(err, service.ErrReportLocked):
		writeError(writer, http.StatusConflict, "报告已发送，请勿重复操作")
	case err != nil:
		writeError(writer, http.StatusBadRequest, err.Error())
	default:
		writeJSON(writer, http.StatusOK, report)
	}
}

func (s *Server) exportReport(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	version := 0
	if raw := request.URL.Query().Get("version"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeError(writer, http.StatusBadRequest, "version 参数无效")
			return
		}
		version = parsed
	}
	markdown, err := s.service.ExportMarkdown(id, version)
	if errors.Is(err, service.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "报告或版本不存在")
		return
	}
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=\"weekly-report.md\"")
	_, _ = writer.Write([]byte(markdown))
}

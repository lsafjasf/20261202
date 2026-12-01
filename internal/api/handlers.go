package api

import (
	"errors"
	"net/http"
	"time"

	"meeting-agenda/internal/agenda"
	"meeting-agenda/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "meeting-agenda",
		"model":   agenda.MockModelName,
		"time":    time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"goals":         agenda.Goals(),
		"materialKinds": agenda.MaterialKinds(),
		"model":         agenda.MockModelName,
	})
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var req agenda.GenerateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	a, err := s.model.Generate(r.Context(), req)
	if err != nil {
		var ve *agenda.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "VALIDATION", ve.Msg)
			return
		}
		writeError(w, http.StatusInternalServerError, "MODEL_FAILED", "本地 mock 模型生成失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleRecalculate(w http.ResponseWriter, r *http.Request) {
	var req agenda.RecalcRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	a, err := s.model.Recalculate(r.Context(), req)
	if err != nil {
		var ve *agenda.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "VALIDATION", ve.Msg)
			return
		}
		writeError(w, http.StatusInternalServerError, "MODEL_FAILED", "重算失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	var a agenda.Agenda
	if err := decodeJSON(w, r, &a); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	if err := agenda.ValidateForSave(&a); err != nil {
		var ve *agenda.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "VALIDATION", ve.Msg)
			return
		}
		writeError(w, http.StatusBadRequest, "VALIDATION", err.Error())
		return
	}

	// Fault injection: simulate a JSON state-file write failure. The client
	// keeps its full arrangement and may resubmit the same payload.
	if s.faultEnabled(r) {
		s.log.Warn("save fault injected", "agendaId", a.ID)
		writeError(w, http.StatusInternalServerError, "SAVE_FAILED",
			"保存议程失败：JSON 状态文件写入失败（故障注入）。当前编排已保留，请重试保存。")
		return
	}

	saved, err := s.store.Save(&a)
	if err != nil {
		s.log.Error("save agenda failed", "err", err)
		writeError(w, http.StatusInternalServerError, "SAVE_FAILED",
			"保存议程失败："+err.Error()+"。当前编排已保留，请重试保存。")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agenda": saved})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE_FAILED", "读取已保存议程列表失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agendas": list})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, err := s.store.Get(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "议程不存在："+id)
			return
		}
		writeError(w, http.StatusBadRequest, "BAD_ID", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agenda": a})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.Delete(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "议程不存在："+id)
			return
		}
		writeError(w, http.StatusInternalServerError, "STORE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

type faultsRequest struct {
	SaveFault *bool `json:"saveFault"`
}

func (s *Server) handleGetFaults(w http.ResponseWriter, r *http.Request) {
	s.faultMu.RLock()
	defer s.faultMu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"saveFault": s.saveFault})
}

func (s *Server) handleSetFaults(w http.ResponseWriter, r *http.Request) {
	var req faultsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	s.faultMu.Lock()
	if req.SaveFault != nil {
		s.saveFault = *req.SaveFault
	}
	fault := s.saveFault
	s.faultMu.Unlock()
	s.log.Info("save fault switch", "saveFault", fault)
	writeJSON(w, http.StatusOK, map[string]any{"saveFault": fault})
}

func (s *Server) handleModelCalls(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"calls": s.model.Calls()})
}

package api

import (
	"errors"
	"net/http"
	"os"

	"hypocheck/internal/model"
)

type statePayload struct {
	Hypotheses []model.Hypothesis `json:"hypotheses"`
	Note       string             `json:"note"`
}

func (s *Server) getState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.State())
}

func (s *Server) replaceState(w http.ResponseWriter, r *http.Request) {
	var payload statePayload
	if err := decode(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	if payload.Hypotheses == nil {
		payload.Hypotheses = []model.Hypothesis{}
	}
	if err := validate(payload.Hypotheses); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	state, err := s.store.SaveState(payload.Hypotheses, payload.Note)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) runCheck(w http.ResponseWriter, r *http.Request) {
	var payload statePayload
	if r.ContentLength != 0 {
		if err := decode(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
			return
		}
		if err := validate(payload.Hypotheses); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if payload.Hypotheses != nil {
		if _, err := s.store.SaveState(payload.Hypotheses, payload.Note); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	state := s.store.State()
	report := s.engine.Run(&state)
	if _, err := s.store.SaveState(state.Hypotheses, state.CurrentNote); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.SaveReport(report); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.State().Reports)
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	report, err := s.store.Report(r.PathValue("id"))
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "报告不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) patchHypothesis(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var h model.Hypothesis
	if err := decode(r, &h); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	h.Key = key
	state, err := s.store.UpdateHypothesis(h)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "假设不存在: "+key)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) addHypothesis(w http.ResponseWriter, r *http.Request) {
	var h model.Hypothesis
	if err := decode(r, &h); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	if h.Key == "" {
		writeError(w, http.StatusBadRequest, "key 不能为空")
		return
	}
	state, err := s.store.AddHypothesis(h)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, state)
}

func (s *Server) setLock(locked bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		state := s.store.State()
		for i := range state.Hypotheses {
			if state.Hypotheses[i].Key != key {
				continue
			}
			state.Hypotheses[i].Locked = locked
			saved, err := s.store.UpdateHypothesis(state.Hypotheses[i])
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, saved)
			return
		}
		writeError(w, http.StatusNotFound, "假设不存在: "+key)
	}
}

func validate(hyps []model.Hypothesis) error {
	seen := map[string]bool{}
	for _, h := range hyps {
		if h.Key == "" {
			return errors.New("每条假设都必须包含 key")
		}
		if seen[h.Key] {
			return errors.New("假设 key 重复: " + h.Key)
		}
		seen[h.Key] = true
	}
	for _, h := range hyps {
		for _, up := range h.Upstream {
			if !seen[up] {
				return errors.New("假设 " + h.Key + " 的上游 " + up + " 不存在于预测表中")
			}
		}
	}
	return nil
}

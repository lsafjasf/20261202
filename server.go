package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type API struct {
	store *Store
}

func NewAPI(store *Store) *API {
	return &API{store: store}
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		a.handleAPI(w, r)
		return
	}
	http.NotFound(w, r)
}

func (a *API) handleAPI(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/api/healthz" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now()})
	case path == "/api/state" && r.Method == http.MethodGet:
		a.respondState(w)
	case path == "/api/decisions" && r.Method == http.MethodPost:
		var input struct {
			NewDecisionInput
			Actor string `json:"actor"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		a.mutate(w, Mutation{Trigger: "decision_created", Reason: "创建决定并同步依赖关系", Actor: input.Actor},
			func(st *State, now time.Time) ([]string, error) {
				return CreateDecision(st, now, input.NewDecisionInput, input.Actor)
			})
	case path == "/api/mock/extract" && r.Method == http.MethodPost:
		var input struct {
			Transcript string `json:"transcript"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		if strings.TrimSpace(input.Transcript) == "" {
			writeError(w, http.StatusBadRequest, "请输入会议纪要内容")
			return
		}
		writeJSON(w, http.StatusOK, MockExtract(input.Transcript, time.Now()))
	case path == "/api/import" && r.Method == http.MethodPost:
		var input struct {
			Extraction
			Actor string `json:"actor"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		a.mutate(w, Mutation{Trigger: "mock_import", Reason: "导入 Mock 解析出的决定与行动项", Actor: input.Actor},
			func(st *State, now time.Time) ([]string, error) {
				return ImportExtraction(st, now, input.Extraction, input.Actor)
			})
	case path == "/api/recalculate" && r.Method == http.MethodPost:
		state, err := a.store.Snapshot()
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state)
	case strings.HasPrefix(path, "/api/actions/"):
		a.handleAction(w, r, strings.TrimPrefix(path, "/api/actions/"))
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (a *API) handleAction(w http.ResponseWriter, r *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	actionID, operation := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}

	switch operation {
	case "evidence":
		var input struct {
			Summary  string `json:"summary"`
			Link     string `json:"link"`
			Actor    string `json:"actor"`
			Complete bool   `json:"complete"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		a.mutate(w, Mutation{Trigger: "evidence_added", Reason: "补充完成证据", Actor: input.Actor},
			func(st *State, now time.Time) ([]string, error) {
				return AddEvidence(st, now, actionID, input.Summary, input.Link, input.Actor, input.Complete)
			})
	case "owner":
		var input struct {
			Owner string `json:"owner"`
			Note  string `json:"note"`
			Actor string `json:"actor"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		a.mutate(w, Mutation{Trigger: "owner_change", Reason: "变更行动项负责人", Actor: input.Actor},
			func(st *State, now time.Time) ([]string, error) {
				return ChangeOwner(st, now, actionID, input.Owner, input.Actor, input.Note)
			})
	case "reopen":
		var input struct {
			Reason  string `json:"reason"`
			Owner   string `json:"owner"`
			DueDate string `json:"dueDate"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		a.mutate(w, Mutation{Trigger: "rediscuss", Reason: "发起重新讨论", Actor: input.Owner},
			func(st *State, now time.Time) ([]string, error) {
				return ReopenDiscussion(st, now, actionID, input.Reason, input.Owner, input.DueDate)
			})
	default:
		writeError(w, http.StatusNotFound, "操作不存在")
	}
}

func (a *API) mutate(w http.ResponseWriter, mutation Mutation, fn func(*State, time.Time) ([]string, error)) {
	state, err := a.store.Mutate(mutation, fn)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (a *API) respondState(w http.ResponseWriter) {
	state, err := a.store.Snapshot()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if !strings.HasPrefix(contentType, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "请求需使用 application/json")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "请求体不能为空")
		} else {
			writeError(w, http.StatusBadRequest, "请求 JSON 格式不正确")
		}
		return false
	}
	return true
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("request failed: %v", err)
		writeError(w, http.StatusInternalServerError, "服务暂时不可用")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

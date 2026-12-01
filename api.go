package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"
)

type App struct {
	library       *Library
	store         *Store
	summaryConfig SummaryConfig
	web           fs.FS
}

func NewApp(library *Library, store *Store, summaryConfig SummaryConfig, web fs.FS) *App {
	return &App{
		library:       library,
		store:         store,
		summaryConfig: summaryConfig,
		web:           web,
	}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/tasks/next", a.handleNextTask)
	mux.HandleFunc("POST /api/evaluations", a.handleSubmit)
	mux.HandleFunc("GET /api/summary", a.handleSummary)
	if a.web != nil {
		mux.Handle("GET /", http.FileServer(http.FS(a.web)))
	}
	return a.withHeaders(mux)
}

func (a *App) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"dataset_version": a.library.DatasetVersion(),
	})
}

func (a *App) handleNextTask(w http.ResponseWriter, r *http.Request) {
	evaluatorID := strings.TrimSpace(r.URL.Query().Get("evaluator_id"))
	if !validClientID(evaluatorID, 80) {
		writeError(w, http.StatusBadRequest, "评测者标识无效")
		return
	}
	task, err := a.nextTask(evaluatorID, r.URL.Query().Get("exclude"))
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (a *App) handleSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var request SubmitRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效："+err.Error())
		return
	}
	request.EvaluatorID = strings.TrimSpace(request.EvaluatorID)
	request.Reason = strings.TrimSpace(request.Reason)
	if !validClientID(request.EvaluatorID, 80) {
		writeError(w, http.StatusBadRequest, "评测者标识无效")
		return
	}
	if request.RequestID == "" {
		request.RequestID = newID("req")
	}
	if !validClientID(request.RequestID, 120) {
		writeError(w, http.StatusBadRequest, "请求标识无效")
		return
	}
	if !validPreference(request.Preference) {
		writeError(w, http.StatusBadRequest, "总体偏好必须为 A、B 或平局")
		return
	}
	for _, key := range dimensionOrder {
		if !validDimensionChoice(request.Dimensions[key]) {
			writeError(w, http.StatusBadRequest, "四项分项判断必须全部完成")
			return
		}
	}
	if utf8.RuneCountInString(request.Reason) > 2000 {
		writeError(w, http.StatusBadRequest, "理由不能超过 2000 字")
		return
	}
	request.ReasonTags = normalizeTags(request.ReasonTags)

	ref, err := decodeTaskRef(strings.TrimSpace(request.TaskID))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pair, ok := a.library.Pair(ref)
	if !ok {
		writeError(w, http.StatusBadRequest, "评测任务不存在或已被替换")
		return
	}
	seriesKey := request.EvaluatorID + "::" + TaskRef{
		InputID:         pair.InputID,
		LeftResponseID:  pair.LeftResponseID,
		RightResponseID: pair.RightResponseID,
	}.SeriesPart()

	dimensions := make(map[string]string, len(dimensionOrder))
	for _, key := range dimensionOrder {
		dimensions[key] = request.Dimensions[key]
	}
	consistency := EvaluateConsistency(request.Preference, dimensions, request.Reason, request.ReasonTags)
	evaluation := Evaluation{
		RequestID:       request.RequestID,
		SeriesKey:       seriesKey,
		EvaluatorID:     request.EvaluatorID,
		InputID:         pair.InputID,
		LeftResponseID:  pair.LeftResponseID,
		RightResponseID: pair.RightResponseID,
		Preference:      request.Preference,
		Dimensions:      dimensions,
		Reason:          request.Reason,
		ReasonTags:      request.ReasonTags,
		Consistency:     consistency,
		DatasetVersion:  a.library.DatasetVersion(),
	}
	saved, created, err := a.store.Submit(evaluation)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存评测失败")
		return
	}
	canonical := a.store.IsCanonical(saved)
	message := "判断已记录并计入最新汇总"
	if !created {
		message = "重复请求已去重，本次未新增版本"
	} else if saved.Version > 1 {
		message = fmt.Sprintf("第 %d 版已保存；同一组合仅最新版计入汇总，历史版本保留", saved.Version)
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, SubmitResult{
		Evaluation:    saved,
		Created:       created,
		Version:       saved.Version,
		Canonical:     canonical,
		RetainedTotal: a.store.RetainedCount(),
		Message:       message,
	})
}

func (a *App) handleSummary(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, BuildSummary(a.library, a.store, a.summaryConfig))
}

func (a *App) nextTask(evaluatorID, excludeTaskID string) (Task, error) {
	counts := a.store.SeriesCounts(evaluatorID)
	excludeSeries := ""
	if excludeTaskID != "" {
		if ref, err := decodeTaskRef(excludeTaskID); err == nil {
			excludeSeries = evaluatorID + "::" + ref.SeriesPart()
		}
	}

	type candidate struct {
		pair  Pair
		key   string
		count int
		order int
	}
	candidates := make([]candidate, 0, len(a.library.AllPairs()))
	for index, pair := range a.library.AllPairs() {
		ref := TaskRef{
			InputID:         pair.InputID,
			LeftResponseID:  pair.LeftResponseID,
			RightResponseID: pair.RightResponseID,
		}
		key := evaluatorID + "::" + ref.SeriesPart()
		candidates = append(candidates, candidate{
			pair:  pair,
			key:   key,
			count: counts[key],
			order: index,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].count != candidates[j].count {
			return candidates[i].count < candidates[j].count
		}
		return candidates[i].order < candidates[j].order
	})

	chosen := candidates[0]
	for _, item := range candidates {
		if item.key == excludeSeries {
			continue
		}
		if item.count == 0 || item.key != excludeSeries {
			chosen = item
			break
		}
	}
	if excludeSeries != "" && chosen.key == excludeSeries && len(candidates) > 1 {
		return Task{}, errors.New("没有其他可评测组合")
	}

	leftID, rightID := chosen.pair.LeftResponseID, chosen.pair.RightResponseID
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(chosen.key))
	if int(hash.Sum32()+uint32(chosen.count))%2 == 1 {
		leftID, rightID = rightID, leftID
	}
	ref := TaskRef{
		InputID:         chosen.pair.InputID,
		LeftResponseID:  leftID,
		RightResponseID: rightID,
	}
	task := a.library.Task(ref)
	task.Attempt = chosen.count + 1
	task.PriorReviews = chosen.count
	return task, nil
}

func (a *App) withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("请求只能包含一个 JSON 对象")
	}
	return nil
}

func validClientID(value string, maxLength int) bool {
	if value == "" || len(value) > maxLength {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' {
			continue
		}
		return false
	}
	return true
}

func normalizeTags(tags []string) []string {
	if len(tags) > 8 {
		tags = tags[:8]
	}
	seen := make(map[string]struct{}, len(tags))
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || utf8.RuneCountInString(tag) > 24 {
			continue
		}
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	return result
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

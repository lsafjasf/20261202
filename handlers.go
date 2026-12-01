package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

//go:embed web/index.html web/app.js web/styles.css
var webAssets embed.FS

type App struct {
	store *Store
}

type saveVersionRequest struct {
	Name             string     `json:"name"`
	ExpectedRevision int        `json:"expectedRevision"`
	Sections         []*Section `json:"sections"`
}

type createVersionRequest struct {
	SourceVersionID string     `json:"sourceVersionId"`
	Name            string     `json:"name"`
	Sections        []*Section `json:"sections"`
}

type generateRequest struct {
	JobInput
	Name string `json:"name"`
}

type mergeRequest struct {
	BaseVersionID     string            `json:"baseVersionId"`
	IncomingVersionID string            `json:"incomingVersionId"`
	Name              string            `json:"name"`
	Choices           map[string]string `json:"choices"`
}

func NewApp(store *Store) *App {
	return &App{store: store}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/jobs", a.handleListJobs)
	mux.HandleFunc("POST /api/jobs", a.handleCreateJob)
	mux.HandleFunc("GET /api/jobs/{jobID}", a.handleGetJob)
	mux.HandleFunc("PUT /api/jobs/{jobID}/requirements", a.handleUpdateRequirements)
	mux.HandleFunc("POST /api/jobs/{jobID}/generate", a.handleGenerate)
	mux.HandleFunc("POST /api/jobs/{jobID}/versions", a.handleCreateVersion)
	mux.HandleFunc("PUT /api/jobs/{jobID}/versions/{versionID}", a.handleSaveVersion)
	mux.HandleFunc("POST /api/jobs/{jobID}/versions/{versionID}/align", a.handleAlign)
	mux.HandleFunc("POST /api/jobs/{jobID}/versions/{versionID}/localize", a.handleLocalize)
	mux.HandleFunc("GET /api/jobs/{jobID}/compare", a.handleCompare)
	mux.HandleFunc("POST /api/jobs/{jobID}/merge", a.handleMerge)
	mux.HandleFunc("GET /", a.handleStatic)
	return requestLogger(mux)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": "local-mock"})
}

func (a *App) handleListJobs(w http.ResponseWriter, r *http.Request) {
	jobs := a.store.ListJobs()
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (a *App) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	var input JobInput
	if !decodeJSON(w, r, &input) {
		return
	}
	job, err := a.store.CreateJob(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"job": job})
}

func (a *App) handleGetJob(w http.ResponseWriter, r *http.Request) {
	job, err := a.store.Job(r.PathValue("jobID"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": job})
}

func (a *App) handleUpdateRequirements(w http.ResponseWriter, r *http.Request) {
	var input JobInput
	if !decodeJSON(w, r, &input) {
		return
	}
	job, err := a.store.UpdateInput(r.PathValue("jobID"), input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": job})
}

func (a *App) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var request generateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	input := normalizeInput(request.JobInput)
	if err := validateInput(input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	version := newGeneratedVersion(input, request.Name, input.Locale, "")
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		job.Title = input.Title
		job.Responsibilities = input.Responsibilities
		job.Skills = input.Skills
		job.TeamBackground = input.TeamBackground
		job.Versions = append([]*Version{version}, job.Versions...)
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	version = findVersion(job, version.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"job": job, "version": version})
}

func (a *App) handleCreateVersion(w http.ResponseWriter, r *http.Request) {
	var request createVersionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	var created *Version
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		var base *Version
		if request.SourceVersionID != "" {
			base = findVersion(job, request.SourceVersionID)
			if base == nil {
				return errNotFound
			}
		}
		timestamp := now()
		created = &Version{
			ID:        newID("ver"),
			Name:      defaultString(trimSpace(request.Name), "手动保存 · "+job.Title),
			Locale:    "zh-CN",
			Origin:    "manual",
			Revision:  1,
			CreatedAt: timestamp,
			Sections:  []*Section{},
			Quality:   []QualityFlag{},
			Conflicts: []ConflictRecord{},
		}
		if base != nil {
			created = cloneVersion(base)
			created.ID = newID("ver")
			created.Name = defaultString(trimSpace(request.Name), base.Name+" · 副本")
			created.Origin = "manual"
			created.Revision = 1
			created.BasedOn = base.ID
			created.CreatedAt = timestamp
			created.Conflicts = []ConflictRecord{}
		}
		if len(request.Sections) > 0 {
			created = applySubmitted(created, request.Sections, created.Name)
			created.ID = defaultString(created.ID, newID("ver"))
			created.Revision = 1
			created.Origin = "manual"
		}
		prepareVersion(created)
		created.Quality = analyzeQuality(created.Sections)
		job.Versions = append([]*Version{created}, job.Versions...)
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	created = findVersion(job, created.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"job": job, "version": created})
}

func (a *App) handleSaveVersion(w http.ResponseWriter, r *http.Request) {
	var request saveVersionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	var updated *Version
	var conflict *ConflictRecord
	var comparison *Comparison
	var draftVersion *Version
	var job *Job
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		current := findVersion(job, r.PathValue("versionID"))
		if current == nil {
			return errNotFound
		}
		if request.ExpectedRevision > 0 && request.ExpectedRevision != current.Revision {
			draft := createConflictDraft(current, request.Sections, request.Name)
			draftVersion = draft
			record := ConflictRecord{
				ID:             newID("conf"),
				Kind:           conflictStale,
				Message:        fmt.Sprintf("保存时版本已从修订 %d 变为 %d。两份草稿均已保留，请比较差异后决定。", request.ExpectedRevision, current.Revision),
				ResolutionHint: "保留“冲突草稿”和“当前版本”，比较差异后再手动合并。",
				Left: ConflictSide{
					VersionID:   current.ID,
					VersionName: current.Name,
					Text:        versionPlainText(current),
					SourceKind:  current.Origin,
				},
				Right: ConflictSide{
					VersionID:   draft.ID,
					VersionName: draft.Name,
					Text:        versionPlainText(draft),
					SourceKind:  kindConflict,
				},
			}
			current.Conflicts = append(current.Conflicts, record)
			draft.Conflicts = append(draft.Conflicts, record)
			job.Versions = append([]*Version{draft}, job.Versions...)
			conflict = &record
			value := buildComparison(job, current, draft)
			comparison = &value
			return nil
		}
		updated = applySubmitted(current, request.Sections, request.Name)
		for index, version := range job.Versions {
			if version.ID == current.ID {
				job.Versions[index] = updated
				break
			}
		}
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if conflict != nil {
		draftVersion = findVersion(job, draftVersion.ID)
		for _, version := range job.Versions {
			for index := range version.Conflicts {
				if version.Conflicts[index].ID == conflict.ID {
					conflict = &version.Conflicts[index]
				}
			}
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":        "版本冲突，已保留两份草稿",
			"job":          job,
			"conflict":     conflict,
			"draftVersion": draftVersion,
			"comparison":   comparison,
		})
		return
	}
	updated = findVersion(job, updated.ID)
	writeJSON(w, http.StatusOK, map[string]any{"job": job, "version": updated})
}

func (a *App) handleAlign(w http.ResponseWriter, r *http.Request) {
	var input JobInput
	if hasJSONBody(r) && !decodeJSON(w, r, &input) {
		return
	}
	var aligned *Version
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		current := findVersion(job, r.PathValue("versionID"))
		if current == nil {
			return errNotFound
		}
		useInput := input
		if trimSpace(useInput.Title) == "" {
			useInput = JobInput{
				Title:            job.Title,
				Responsibilities: job.Responsibilities,
				Skills:           job.Skills,
				TeamBackground:   job.TeamBackground,
			}
		}
		useInput.Locale = current.Locale
		useInput = normalizeInput(useInput)
		if err := validateInput(useInput); err != nil {
			return err
		}
		job.Title = useInput.Title
		job.Responsibilities = useInput.Responsibilities
		job.Skills = useInput.Skills
		job.TeamBackground = useInput.TeamBackground
		aligned = alignVersion(current, useInput, "")
		job.Versions = append([]*Version{aligned}, job.Versions...)
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	aligned = findVersion(job, aligned.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"job": job, "version": aligned})
}

func (a *App) handleLocalize(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Locale string `json:"locale"`
		Name   string `json:"name"`
	}
	if hasJSONBody(r) && !decodeJSON(w, r, &request) {
		return
	}
	var localized *Version
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		current := findVersion(job, r.PathValue("versionID"))
		if current == nil {
			return errNotFound
		}
		localized = localizeVersion(current, defaultString(request.Locale, "en-US"), request.Name)
		job.Versions = append([]*Version{localized}, job.Versions...)
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	localized = findVersion(job, localized.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"job": job, "version": localized})
}

func (a *App) handleCompare(w http.ResponseWriter, r *http.Request) {
	job, err := a.store.Job(r.PathValue("jobID"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	left := findVersion(job, r.URL.Query().Get("left"))
	right := findVersion(job, r.URL.Query().Get("right"))
	if left == nil || right == nil {
		writeError(w, http.StatusBadRequest, "请选择两个有效版本进行比较")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comparison": buildComparison(job, left, right)})
}

func (a *App) handleMerge(w http.ResponseWriter, r *http.Request) {
	var request mergeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	var merged *Version
	job, err := a.store.Mutate(r.PathValue("jobID"), func(job *Job) error {
		base := findVersion(job, request.BaseVersionID)
		incoming := findVersion(job, request.IncomingVersionID)
		if base == nil || incoming == nil || base.ID == incoming.ID {
			return errors.New("请选择两个不同的有效版本")
		}
		merged = mergeVersions(base, incoming, request.Choices, request.Name)
		job.Versions = append([]*Version{merged}, job.Versions...)
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	merged = findVersion(job, merged.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"job": job, "version": merged})
}

func (a *App) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if name != "index.html" && name != "app.js" && name != "styles.css" {
		http.NotFound(w, r)
		return
	}
	data, err := webAssets.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(name, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求 JSON 无效："+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func hasJSONBody(r *http.Request) bool {
	return r.ContentLength != 0
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "未找到该岗位或版本")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func versionPlainText(version *Version) string {
	parts := make([]string, 0, len(version.Sections))
	for _, section := range version.Sections {
		parts = append(parts, section.Heading+"："+section.Text)
	}
	return strings.Join(parts, "\n")
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

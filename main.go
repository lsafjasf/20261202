package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type server struct {
	store *Store
	model MockModel
}

func main() {
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	if err := store.Seed(seedGoals(), seedAchievements(), seedFeedbacks()); err != nil {
		log.Fatal(err)
	}
	s := &server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("POST /api/drafts/generate", s.handleGenerate)
	mux.HandleFunc("GET /api/drafts/{id}", s.handleGetDraft)
	mux.HandleFunc("POST /api/drafts/{id}/versions", s.handleSaveVersion)
	mux.HandleFunc("POST /api/drafts/{id}/merge-evidence", s.handleMergeEvidence)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	log.Printf("绩效评价草稿生成器已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func (s *server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	drafts := s.store.Drafts()
	type summary struct {
		ID           string `json:"id"`
		EmployeeName string `json:"employeeName"`
		Period       string `json:"period"`
		Versions     int    `json:"versions"`
	}
	sums := make([]summary, 0, len(drafts))
	for _, d := range drafts {
		sums = append(sums, summary{d.ID, d.EmployeeName, d.Period, len(d.Versions)})
	}
	writeJSON(w, 200, map[string]any{
		"goals":        s.store.Goals(),
		"achievements": s.store.Achievements(),
		"feedbacks":    s.store.Feedbacks(),
		"drafts":       sums,
	})
}

type generateReq struct {
	EmployeeName   string   `json:"employeeName"`
	Period         string   `json:"period"`
	GoalIDs        []string `json:"goalIds"`
	AchievementIDs []string `json:"achievementIds"`
	FeedbackIDs    []string `json:"feedbackIds"`
}

func (s *server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求体不是合法 JSON")
		return
	}
	if len(req.GoalIDs) == 0 {
		writeErr(w, 400, "请至少选择一个目标")
		return
	}
	goalSet := map[string]bool{}
	for _, id := range req.GoalIDs {
		goalSet[id] = true
	}
	achSet := map[string]bool{}
	for _, id := range req.AchievementIDs {
		achSet[id] = true
	}
	fbSet := map[string]bool{}
	for _, id := range req.FeedbackIDs {
		fbSet[id] = true
	}
	in := GenerateInput{EmployeeName: req.EmployeeName, Period: req.Period}
	for _, g := range s.store.Goals() {
		if goalSet[g.ID] {
			in.Goals = append(in.Goals, g)
		}
	}
	for _, a := range s.store.Achievements() {
		if achSet[a.ID] && goalSet[a.GoalID] {
			in.Achievements = append(in.Achievements, a)
		}
	}
	for _, f := range s.store.Feedbacks() {
		if fbSet[f.ID] && goalSet[f.GoalID] {
			in.Feedbacks = append(in.Feedbacks, f)
		}
	}
	stmts := s.model.Generate(in)
	d := Draft{
		ID:           newID("draft"),
		EmployeeName: req.EmployeeName,
		Period:       req.Period,
		GoalIDs:      req.GoalIDs,
		CreatedAt:    time.Now(),
		Versions: []DraftVersion{{
			Version:    1,
			Statements: stmts,
			Examples:   nil,
			Note:       "模型生成初稿",
			SavedAt:    time.Now(),
		}},
	}
	if err := s.store.AddDraft(d); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, d)
}

func (s *server) handleGetDraft(w http.ResponseWriter, r *http.Request) {
	d, ok := s.store.GetDraft(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "草稿不存在")
		return
	}
	writeJSON(w, 200, d)
}

type saveVersionReq struct {
	Statements []Statement `json:"statements"`
	Examples   []Example   `json:"examples"`
	Note       string      `json:"note"`
}

// handleSaveVersion 保存新版本。规则：
//   - 旧版本全部保留（仅追加，不覆盖）；
//   - 管理者修改过文字的语句标记 EditedBy=manager；
//   - 被修改语句在历史版本中的引用证据强制保留（并集去重），
//     确保修改评语不丢失证据链。
func (s *server) handleSaveVersion(w http.ResponseWriter, r *http.Request) {
	d, ok := s.store.GetDraft(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "草稿不存在")
		return
	}
	var req saveVersionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求体不是合法 JSON")
		return
	}
	prev := d.Latest()
	prevByID := map[string]Statement{}
	if prev != nil {
		for _, st := range prev.Statements {
			prevByID[st.ID] = st
		}
	}
	for i := range req.Statements {
		st := &req.Statements[i]
		if st.ID == "" {
			st.ID = newID("st")
		}
		old, existed := prevByID[st.ID]
		switch {
		case !existed:
			if st.EditedBy == "" {
				st.EditedBy = "manager"
			}
		case old.Text != st.Text:
			st.EditedBy = "manager"
			st.Evidence = unionEvidence(old.Evidence, st.Evidence)
		default:
			st.Evidence = unionEvidence(old.Evidence, st.Evidence)
		}
		if len(st.Evidence) == 0 {
			st.Unsupported = true
		} else {
			st.Unsupported = false
		}
	}
	for i := range req.Examples {
		if req.Examples[i].ID == "" {
			req.Examples[i].ID = newID("ex")
			req.Examples[i].AddedAt = time.Now().Format(time.RFC3339)
		}
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "管理者保存"
	}
	d.Versions = append(d.Versions, DraftVersion{
		Version:    len(d.Versions) + 1,
		Statements: req.Statements,
		Examples:   req.Examples,
		Note:       note,
		SavedAt:    time.Now(),
	})
	if err := s.store.UpdateDraft(d); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, d)
}

// unionEvidence 合并两组证据并按 kind+id 去重（a 优先，保留旧引用）。
func unionEvidence(a, b []EvidenceRef) []EvidenceRef {
	seen := map[string]bool{}
	out := make([]EvidenceRef, 0, len(a)+len(b))
	for _, ev := range append(append([]EvidenceRef{}, a...), b...) {
		key := ev.Kind + ":" + ev.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ev)
	}
	return out
}

// handleMergeEvidence 跨版本合并证据：把历史版本中同一语句引用过的证据
// 合并进最新版本（去重、标记过期成果），并另存为新版本。
func (s *server) handleMergeEvidence(w http.ResponseWriter, r *http.Request) {
	d, ok := s.store.GetDraft(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "草稿不存在")
		return
	}
	latest := d.Latest()
	if latest == nil {
		writeErr(w, 400, "草稿没有任何版本")
		return
	}
	// 汇总每个语句在全部历史版本中的证据
	hist := map[string][]EvidenceRef{}
	for _, v := range d.Versions {
		for _, st := range v.Statements {
			hist[st.ID] = unionEvidence(hist[st.ID], st.Evidence)
		}
	}
	achievements := s.store.Achievements()
	achByID := map[string]Achievement{}
	for _, a := range achievements {
		achByID[a.ID] = a
	}
	goalByID := map[string]Goal{}
	for _, g := range s.store.Goals() {
		goalByID[g.ID] = g
	}
	newStmts := make([]Statement, len(latest.Statements))
	copy(newStmts, latest.Statements)
	for i := range newStmts {
		st := &newStmts[i]
		merged := unionEvidence(hist[st.ID], st.Evidence)
		for j := range merged {
			if merged[j].Kind == "achievement" {
				merged[j].Stale = isStaleAchievement(achByID[merged[j].ID], goalByID[st.GoalID])
			}
		}
		st.Evidence = merged
		st.Unsupported = len(merged) == 0
	}
	d.Versions = append(d.Versions, DraftVersion{
		Version:    len(d.Versions) + 1,
		Statements: newStmts,
		Examples:   latest.Examples,
		Note:       "跨版本证据合并（去重并标记过期成果）",
		SavedAt:    time.Now(),
	})
	if err := s.store.UpdateDraft(d); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"draft":          d,
		"mergedEvidence": MergeEvidenceAcrossVersions(&d, s.store.Goals(), achievements),
	})
}

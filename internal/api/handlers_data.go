package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gapanalysis/internal/analyze"
	"gapanalysis/internal/model"
	"gapanalysis/internal/store"
)

type articleImportRequest struct {
	Source string   `json:"source"`
	Text   string   `json:"text"`
	Titles []string `json:"titles"`
}

type duplicateInfo struct {
	Title      string `json:"title"`
	ExistingID string `json:"existingId"`
}

type articleImportResponse struct {
	Added      []model.Article `json:"added"`
	Duplicates []duplicateInfo `json:"duplicates"`
	Report     *model.Report   `json:"report"`
}

func (s *Server) handleArticleImport(w http.ResponseWriter, r *http.Request) {
	var req articleImportRequest
	if !decodeBody(w, r, &req) {
		return
	}
	titles := req.Titles
	if len(titles) == 0 {
		titles = parseTitleLines(req.Text)
	}
	if len(titles) == 0 {
		writeError(w, http.StatusBadRequest, "没有可导入的文章标题：请每行一个标题")
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "手动导入"
	}
	batchID := fmt.Sprintf("batch-%d", time.Now().UnixNano()%1_000_000_000)

	added := []model.Article{}
	dups := []duplicateInfo{}
	err := s.store.Mutate(func(st *model.State) error {
		existing := map[string]string{}
		for _, a := range st.Articles {
			existing[analyze.NormalizeTitle(a.Title)] = a.ID
		}
		now := time.Now()
		for _, title := range titles {
			title = strings.TrimSpace(title)
			key := analyze.NormalizeTitle(title)
			if id, ok := existing[key]; ok {
				dups = append(dups, duplicateInfo{Title: title, ExistingID: id})
				continue
			}
			a := model.Article{
				ID:        nextID(st, "art"),
				Title:     title,
				Source:    source,
				BatchID:   batchID,
				CreatedAt: now,
			}
			st.Articles = append(st.Articles, a)
			existing[key] = a.ID
			added = append(added, a)
		}
		s.store.AddAudit("article.import", "article", batchID,
			fmt.Sprintf("导入文章标题 %d 篇（来源：%s），重复跳过 %d 篇", len(added), source, len(dups)),
			fmt.Sprintf("导入批次 %s；标题精确归一化去重；新增文章进入匹配范围", batchID),
			map[string]any{"batchId": batchID, "source": source, "added": len(added), "duplicates": len(dups)})
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := fmt.Sprintf("新增资料 %d 篇（来源：%s）", len(added), source)
	if len(dups) > 0 {
		detail += fmt.Sprintf("，去重跳过 %d 篇", len(dups))
	}
	rep, err := s.recompute(analyze.TriggerArticleImport, detail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, articleImportResponse{Added: added, Duplicates: dups, Report: rep})
}

type articleDecisionRequest struct {
	Excluded bool   `json:"excluded"`
	Reason   string `json:"reason"`
}

func (s *Server) handleArticleDecision(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var req articleDecisionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if req.Excluded && reason == "" {
		writeError(w, http.StatusBadRequest, "排除文章必须填写排除依据（原因）")
		return
	}
	var updated *model.Article
	err := s.store.Mutate(func(st *model.State) error {
		a := store.FindArticle(st, id)
		if a == nil {
			return store.ErrNotFound
		}
		now := time.Now()
		if req.Excluded {
			a.Excluded = true
			a.ExcludeReason = reason
			a.ExcludedAt = &now
			s.store.AddAudit("article.exclude", "article", id,
				fmt.Sprintf("排除文章《%s》", a.Title), reason,
				map[string]any{"articleId": id, "title": a.Title, "reason": reason})
		} else {
			a.Excluded = false
			a.ExcludeReason = ""
			a.ExcludedAt = nil
			s.store.AddAudit("article.include", "article", id,
				fmt.Sprintf("恢复纳入文章《%s》", a.Title), "运营撤销排除，重新纳入分析范围",
				map[string]any{"articleId": id, "title": a.Title})
		}
		updated = a
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "文章不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	action := "恢复纳入"
	detail := fmt.Sprintf("调整资料范围：%s《%s》", action, updated.Title)
	if req.Excluded {
		action = "排除"
		detail = fmt.Sprintf("排除资料《%s》：%s", updated.Title, reason)
	}
	rep, err := s.recompute(analyze.TriggerArticleScope, detail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": updated, "report": rep})
}

type topicInput struct {
	Name       string   `json:"name"`
	Department string   `json:"department"`
	Keywords   []string `json:"keywords"`
}

type topicImportRequest struct {
	Text   string       `json:"text"`
	Topics []topicInput `json:"topics"`
}

type topicImportResponse struct {
	Added      []model.Topic   `json:"added"`
	Duplicates []duplicateInfo `json:"duplicates"`
	Report     *model.Report   `json:"report"`
}

func (s *Server) handleTopicImport(w http.ResponseWriter, r *http.Request) {
	var req topicImportRequest
	if !decodeBody(w, r, &req) {
		return
	}
	lines := parseTopicLines(req.Text)
	for _, t := range req.Topics {
		name := strings.TrimSpace(t.Name)
		if name == "" {
			continue
		}
		dept := strings.TrimSpace(t.Department)
		if dept == "" {
			dept = "未分配部门"
		}
		lines = append(lines, topicLine{Name: name, Department: dept, Keywords: t.Keywords})
	}
	if len(lines) == 0 {
		writeError(w, http.StatusBadRequest, "没有可导入的主题：请按“部门 | 主题 | 关键词”每行一个填写")
		return
	}

	added := []model.Topic{}
	dups := []duplicateInfo{}
	err := s.store.Mutate(func(st *model.State) error {
		existing := map[string]string{}
		for _, t := range st.Topics {
			existing[analyze.NormalizeName(t.Name)] = t.ID
		}
		now := time.Now()
		for _, ln := range lines {
			key := analyze.NormalizeName(ln.Name)
			if id, ok := existing[key]; ok {
				dups = append(dups, duplicateInfo{Title: ln.Name, ExistingID: id})
				continue
			}
			t := model.Topic{
				ID:         nextID(st, "t"),
				Name:       ln.Name,
				Department: ln.Department,
				Keywords:   ln.Keywords,
				Kind:       "planned",
				Status:     model.StatusActive,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			st.Topics = append(st.Topics, t)
			existing[key] = t.ID
			added = append(added, t)
		}
		s.store.AddAudit("topic.import", "topic", "import",
			fmt.Sprintf("导入计划主题 %d 个，重复跳过 %d 个", len(added), len(dups)),
			"主题按名称归一化去重；关键词缺省时以主题名作为匹配词",
			map[string]any{"added": len(added), "duplicates": len(dups), "names": topicNames(added)})
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := fmt.Sprintf("新增计划主题 %d 个", len(added))
	if len(dups) > 0 {
		detail += fmt.Sprintf("，重复跳过 %d 个", len(dups))
	}
	rep, err := s.recompute(analyze.TriggerTopicImport, detail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, topicImportResponse{Added: added, Duplicates: dups, Report: rep})
}

type settingsRequest struct {
	SufficientThreshold *int `json:"sufficientThreshold"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.SufficientThreshold == nil {
		writeError(w, http.StatusBadRequest, "缺少 sufficientThreshold")
		return
	}
	th := *req.SufficientThreshold
	if th < 1 || th > 20 {
		writeError(w, http.StatusBadRequest, "充分覆盖阈值需在 1-20 之间")
		return
	}
	var old int
	err := s.store.Mutate(func(st *model.State) error {
		old = st.Settings.SufficientThreshold
		st.Settings.SufficientThreshold = th
		s.store.AddAudit("settings.update", "settings", "global",
			fmt.Sprintf("调整覆盖充分阈值：%d → %d 篇", old, th),
			"运营调整范围判定标准：纳入文章数 ≥ 阈值判为覆盖充分",
			map[string]any{"old": old, "new": th})
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rep, err := s.recompute(analyze.TriggerSettings, fmt.Sprintf("充分覆盖阈值调整为 %d 篇", th))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": model.Settings{SufficientThreshold: th}, "report": rep})
}

type naRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handleTopicNA(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var req naRequest
	if !decodeBody(w, r, &req) {
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeError(w, http.StatusBadRequest, "标记不适用必须填写原因")
		return
	}
	var t *model.Topic
	err := s.store.Mutate(func(st *model.State) error {
		t = store.FindTopic(st, id)
		if t == nil {
			return store.ErrNotFound
		}
		if t.Status != model.StatusActive {
			return fmt.Errorf("仅生效中的主题可标记不适用，当前状态为 %s", t.Status)
		}
		t.Status = model.StatusNA
		t.NAReason = reason
		t.UpdatedAt = time.Now()
		s.store.AddAudit("topic.na", "topic", id,
			fmt.Sprintf("将主题「%s」标记为不适用", t.Name), reason,
			map[string]any{"topicId": id, "name": t.Name, "department": t.Department, "reason": reason})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "主题不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := s.recompute(analyze.TriggerTopicNA, fmt.Sprintf("主题「%s」标记不适用：%s", t.Name, reason))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": t, "report": rep})
}

func (s *Server) handleTopicActivate(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var t *model.Topic
	err := s.store.Mutate(func(st *model.State) error {
		t = store.FindTopic(st, id)
		if t == nil {
			return store.ErrNotFound
		}
		if t.Status != model.StatusNA {
			return fmt.Errorf("仅不适用的主题可恢复，当前状态为 %s", t.Status)
		}
		t.Status = model.StatusActive
		t.NAReason = ""
		t.UpdatedAt = time.Now()
		s.store.AddAudit("topic.activate", "topic", id,
			fmt.Sprintf("恢复主题「%s」为生效状态", t.Name), "运营撤销不适用标记，重新纳入缺口计算",
			map[string]any{"topicId": id, "name": t.Name})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "主题不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := s.recompute(analyze.TriggerTopicActivate, fmt.Sprintf("恢复主题「%s」参与分析", t.Name))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": t, "report": rep})
}

func topicNames(topics []model.Topic) []string {
	out := make([]string, 0, len(topics))
	for _, t := range topics {
		out = append(out, t.Name)
	}
	return out
}

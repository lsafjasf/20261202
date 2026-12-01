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

type mergeRequest struct {
	SourceIDs  []string `json:"sourceIds"`
	Name       string   `json:"name"`
	Department string   `json:"department"`
	Keywords   []string `json:"keywords"`
	Reason     string   `json:"reason"`
}

type mergeResponse struct {
	Op     model.MergeOp `json:"op"`
	Topic  model.Topic   `json:"topic"`
	Report *model.Report `json:"report"`
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	var req mergeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	ids := dedupeStrings(req.SourceIDs)
	if len(ids) < 2 {
		writeError(w, http.StatusBadRequest, "合并至少需要选择 2 个生效中的主题")
		return
	}
	reason := strings.TrimSpace(req.Reason)

	var op model.MergeOp
	var merged model.Topic
	err := s.store.Mutate(func(st *model.State) error {
		sources := make([]*model.Topic, 0, len(ids))
		refs := make([]model.TopicSourceRef, 0, len(ids))
		for _, id := range ids {
			t := store.FindTopic(st, id)
			if t == nil {
				return fmt.Errorf("源主题不存在: %s", id)
			}
			if t.Status != model.StatusActive {
				return fmt.Errorf("主题「%s」当前状态为 %s，不能参与合并（仅生效中主题可合并）", t.Name, t.Status)
			}
			sources = append(sources, t)
			refs = append(refs, model.TopicSourceRef{TopicID: t.ID, Name: t.Name, Department: t.Department})
		}

		name := strings.TrimSpace(req.Name)
		if name == "" {
			names := make([]string, 0, len(sources))
			for _, t := range sources {
				names = append(names, t.Name)
			}
			name = strings.Join(names, " × ")
		}
		department := strings.TrimSpace(req.Department)
		if department == "" {
			depts := map[string]bool{}
			for _, t := range sources {
				depts[t.Department] = true
			}
			if len(depts) == 1 {
				for _, t := range sources {
					department = t.Department
					break
				}
			} else {
				department = "跨部门合并"
			}
		}
		keywords := cleanKeywords(req.Keywords)
		if len(keywords) == 0 {
			kwSeen := map[string]bool{}
			for _, t := range sources {
				for _, kw := range analyze.EffectiveKeywords(*t) {
					key := strings.ToLower(kw)
					if !kwSeen[key] {
						kwSeen[key] = true
						keywords = append(keywords, kw)
					}
				}
			}
			if len(keywords) > 16 {
				keywords = keywords[:16]
			}
		}

		now := time.Now()
		merged = model.Topic{
			ID:         nextID(st, "t"),
			Name:       name,
			Department: department,
			Keywords:   keywords,
			Kind:       "merged",
			Status:     model.StatusActive,
			Sources:    refs,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		st.Topics = append(st.Topics, merged)

		opID := nextID(st, "mrg")
		op = model.MergeOp{
			ID:             opID,
			Seq:            len(st.MergeOps) + 1,
			CreatedAt:      now,
			Operator:       "运营",
			Reason:         reason,
			SourceTopicIDs: ids,
			Sources:        refs,
			MergedTopicID:  merged.ID,
			MergedName:     name,
			Department:     department,
			Keywords:       keywords,
		}
		merged.MergeOpID = opID
		for i := range st.Topics {
			if st.Topics[i].ID == merged.ID {
				st.Topics[i] = merged
			}
		}
		for _, t := range sources {
			t.Status = model.StatusMerged
			t.MergedInto = merged.ID
			t.UpdatedAt = now
		}
		st.MergeOps = append(st.MergeOps, op)

		basis := reason
		if basis == "" {
			basis = "跨部门主题语义重叠，合并后统一匹配口径；来源主题与部门完整保留"
		}
		s.store.AddAudit("topic.merge", "mergeOp", opID,
			fmt.Sprintf("合并 %d 个主题为「%s」（%s）", len(refs), name, department),
			basis,
			map[string]any{"mergeOpId": opID, "sources": refs, "mergedTopicId": merged.ID})
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail := fmt.Sprintf("合并 %d 个来源主题为「%s」（%s）", len(op.Sources), op.MergedName, op.Department)
	if reason != "" {
		detail += "；依据：" + reason
	}
	rep, err := s.recompute(analyze.TriggerMerge, detail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	s.linkMergeReport(op.ID, rep.ID, false)
	op.ReportID = rep.ID
	writeJSON(w, http.StatusOK, mergeResponse{Op: op, Topic: merged, Report: rep})
}

type undoRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handleMergeUndo(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var req undoRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	var op model.MergeOp
	err := s.store.Mutate(func(st *model.State) error {
		opPtr := store.FindMergeOp(st, id)
		if opPtr == nil {
			return store.ErrNotFound
		}
		if opPtr.Undone {
			return fmt.Errorf("合并记录 %s 已撤销，不能重复撤销", id)
		}
		now := time.Now()
		if mt := store.FindTopic(st, opPtr.MergedTopicID); mt != nil {
			mt.Status = model.StatusReverted
			mt.UpdatedAt = now
		}
		for _, sid := range opPtr.SourceTopicIDs {
			if t := store.FindTopic(st, sid); t != nil {
				t.Status = model.StatusActive
				t.MergedInto = ""
				t.UpdatedAt = now
			}
		}
		opPtr.Undone = true
		opPtr.UndoneAt = &now
		opPtr.UndoReason = strings.TrimSpace(req.Reason)
		op = *opPtr
		basis := opPtr.UndoReason
		if basis == "" {
			basis = "运营撤销合并：来源主题恢复生效，合并主题标记为已撤销并保留追溯记录"
		}
		s.store.AddAudit("topic.merge.undo", "mergeOp", id,
			fmt.Sprintf("撤销合并「%s」，恢复 %d 个来源主题", opPtr.MergedName, len(opPtr.SourceTopicIDs)),
			basis, map[string]any{"mergeOpId": id, "restored": opPtr.SourceTopicIDs})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "合并记录不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := s.recompute(analyze.TriggerMergeUndo,
		fmt.Sprintf("撤销合并「%s」，来源主题恢复并重新计算", op.MergedName))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	s.linkMergeReport(op.ID, rep.ID, true)
	op.UndoReportID = rep.ID
	writeJSON(w, http.StatusOK, map[string]any{"op": op, "report": rep})
}

type splitChildInput struct {
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
}

type splitRequest struct {
	Children []splitChildInput `json:"children"`
	Reason   string            `json:"reason"`
}

type splitResponse struct {
	Op     model.SplitOp `json:"op"`
	Parent model.Topic   `json:"parent"`
	Report *model.Report `json:"report"`
}

func (s *Server) handleSplit(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var req splitRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.Children) < 2 {
		writeError(w, http.StatusBadRequest, "拆分至少需要定义 2 个子主题")
		return
	}
	childrenInput := []splitChildInput{}
	names := map[string]bool{}
	for _, c := range req.Children {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, "子主题名称不能为空")
			return
		}
		key := analyze.NormalizeName(name)
		if names[key] {
			writeError(w, http.StatusBadRequest, "子主题名称重复: "+name)
			return
		}
		names[key] = true
		childrenInput = append(childrenInput, splitChildInput{Name: name, Keywords: cleanKeywords(c.Keywords)})
	}
	reason := strings.TrimSpace(req.Reason)

	var op model.SplitOp
	var parent model.Topic
	err := s.store.Mutate(func(st *model.State) error {
		p := store.FindTopic(st, id)
		if p == nil {
			return store.ErrNotFound
		}
		if p.Status != model.StatusActive {
			return fmt.Errorf("主题「%s」当前状态为 %s，不能拆分", p.Name, p.Status)
		}
		now := time.Now()
		opID := nextID(st, "spl")
		childTopics := make([]model.Topic, 0, len(childrenInput))
		childRefs := make([]model.TopicSourceRef, 0, len(childrenInput))
		childIDs := make([]string, 0, len(childrenInput))
		for _, ci := range childrenInput {
			ct := model.Topic{
				ID:         nextID(st, "t"),
				Name:       ci.Name,
				Department: p.Department,
				Keywords:   ci.Keywords,
				Kind:       "split-child",
				Status:     model.StatusActive,
				ParentID:   p.ID,
				SplitOpID:  opID,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			st.Topics = append(st.Topics, ct)
			childTopics = append(childTopics, ct)
			childIDs = append(childIDs, ct.ID)
			childRefs = append(childRefs, model.TopicSourceRef{TopicID: ct.ID, Name: ct.Name, Department: ct.Department})
		}

		assignments := analyze.AssignArticlesToChildren(st.Articles, childTopics)
		assigned, ambiguous, unassigned := 0, 0, 0
		for _, a := range assignments {
			switch a.Decision {
			case "assigned":
				assigned++
			case "ambiguous":
				ambiguous++
			case "unassigned":
				unassigned++
			}
		}

		p.Status = model.StatusSplit
		p.SplitInto = childIDs
		p.UpdatedAt = now
		parent = *p

		op = model.SplitOp{
			ID:               opID,
			Seq:              len(st.SplitOps) + 1,
			CreatedAt:        now,
			Operator:         "运营",
			Reason:           reason,
			ParentTopicID:    p.ID,
			ParentName:       p.Name,
			ParentDepartment: p.Department,
			ChildIDs:         childIDs,
			Children:         childRefs,
			Assignments:      assignments,
		}
		st.SplitOps = append(st.SplitOps, op)

		basis := reason
		if basis == "" {
			basis = fmt.Sprintf("按子主题关键词自动归属文章：已归属 %d 篇、歧义 %d 篇、待分配 %d 篇；全部归属依据见拆分记录", assigned, ambiguous, unassigned)
		}
		s.store.AddAudit("topic.split", "splitOp", opID,
			fmt.Sprintf("将主题「%s」拆分为 %d 个子主题（自动归属 %d 篇，歧义 %d，待分配 %d）",
				p.Name, len(childIDs), assigned, ambiguous, unassigned),
			basis,
			map[string]any{"splitOpId": opID, "parentTopicId": p.ID, "childIds": childIDs,
				"assigned": assigned, "ambiguous": ambiguous, "unassigned": unassigned})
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
	rep, err := s.recompute(analyze.TriggerSplit,
		fmt.Sprintf("拆分主题「%s」为 %d 个子主题", op.ParentName, len(op.ChildIDs)))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	s.linkSplitReport(op.ID, rep.ID, false)
	op.ReportID = rep.ID
	writeJSON(w, http.StatusOK, splitResponse{Op: op, Parent: parent, Report: rep})
}

func (s *Server) handleSplitUndo(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	var req undoRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	var op model.SplitOp
	err := s.store.Mutate(func(st *model.State) error {
		opPtr := store.FindSplitOp(st, id)
		if opPtr == nil {
			return store.ErrNotFound
		}
		if opPtr.Undone {
			return fmt.Errorf("拆分记录 %s 已撤销，不能重复撤销", id)
		}
		now := time.Now()
		for _, cid := range opPtr.ChildIDs {
			if c := store.FindTopic(st, cid); c != nil {
				c.Status = model.StatusReverted
				c.UpdatedAt = now
			}
		}
		if p := store.FindTopic(st, opPtr.ParentTopicID); p != nil {
			p.Status = model.StatusActive
			p.UpdatedAt = now
		}
		opPtr.Undone = true
		opPtr.UndoneAt = &now
		opPtr.UndoReason = strings.TrimSpace(req.Reason)
		op = *opPtr
		basis := opPtr.UndoReason
		if basis == "" {
			basis = "运营撤销拆分：父主题恢复生效，子主题标记为已撤销，拆分归属记录保留可查"
		}
		s.store.AddAudit("topic.split.undo", "splitOp", id,
			fmt.Sprintf("撤销拆分「%s」，恢复父主题", opPtr.ParentName),
			basis, map[string]any{"splitOpId": id, "parentTopicId": opPtr.ParentTopicID})
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "拆分记录不存在: "+id)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := s.recompute(analyze.TriggerSplitUndo,
		fmt.Sprintf("撤销拆分「%s」，父主题恢复并重新计算", op.ParentName))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "重算失败: "+err.Error())
		return
	}
	s.linkSplitReport(op.ID, rep.ID, true)
	op.UndoReportID = rep.ID
	writeJSON(w, http.StatusOK, map[string]any{"op": op, "report": rep})
}

func (s *Server) linkMergeReport(opID, reportID string, undo bool) {
	_ = s.store.Mutate(func(st *model.State) error {
		if op := store.FindMergeOp(st, opID); op != nil {
			if undo {
				op.UndoReportID = reportID
			} else {
				op.ReportID = reportID
			}
		}
		return nil
	})
}

func (s *Server) linkSplitReport(opID, reportID string, undo bool) {
	_ = s.store.Mutate(func(st *model.State) error {
		if op := store.FindSplitOp(st, opID); op != nil {
			if undo {
				op.UndoReportID = reportID
			} else {
				op.ReportID = reportID
			}
		}
		return nil
	})
}

func cleanKeywords(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		key := strings.ToLower(k)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, k)
	}
	return out
}

func dedupeStrings(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

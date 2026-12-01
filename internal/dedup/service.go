// Package dedup 实现重复待办的扫描、分组与合并操作。
package dedup

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"duplicate-todos/internal/model"
	"duplicate-todos/internal/store"
)

const contextCompatThreshold = 0.35

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

type edge struct {
	a, b       string
	titleSim   float64
	contextSim float64
	score      float64
}

// Scan 重新扫描全部任务并生成重复组；已处理组（保留/忽略）按指纹沿用决定。
func (s *Service) Scan() ([]store.DuplicateGroup, error) {
	db := s.store.Snapshot()
	active := filterActive(db.Tasks)

	edges, pairReasons := buildEdges(active)
	groups := cluster(active, edges, pairReasons)

	prior := map[string]store.DuplicateGroup{}
	for _, g := range db.Groups {
		prior[fingerprint(g.TaskIDs)] = g
	}

	result := make([]store.DuplicateGroup, 0, len(groups))
	for i := range groups {
		g := groups[i]
		g.Suggestion = buildSuggestion(active, g.TaskIDs)
		if old, ok := prior[fingerprint(g.TaskIDs)]; ok &&
			(old.Status == store.StatusKept || old.Status == store.StatusIgnored) {
			g.Status = old.Status
		}
		g.ID = fmt.Sprintf("group-%d-%s", i+1, shortID())
		g.UpdatedAt = currentTime()
		result = append(result, g)
	}

	err := s.store.Mutate(func(d *store.Database) error {
		mergedGroups := keepMergedGroups(d.Groups)
		d.Groups = append(mergedGroups, result...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.store.Snapshot().Groups, nil
}

func filterActive(tasks []store.Task) []store.Task {
	out := make([]store.Task, 0, len(tasks))
	for _, t := range tasks {
		if t.Status != "merged" {
			out = append(out, t)
		}
	}
	return out
}

func buildEdges(tasks []store.Task) ([]edge, map[string]edge) {
	var edges []edge
	pair := map[string]edge{}
	for i := 0; i < len(tasks); i++ {
		for j := i + 1; j < len(tasks); j++ {
			ta, tb := tasks[i], tasks[j]
			titleSim, contextSim, total := model.Score(ta.Title, ta.Context, tb.Title, tb.Context)
			if !model.IsDuplicate(total) {
				continue
			}
			e := edge{a: ta.ID, b: tb.ID, titleSim: titleSim, contextSim: contextSim, score: total}
			edges = append(edges, e)
			pair[pairKey(ta.ID, tb.ID)] = e
		}
	}
	return edges, pair
}

func cluster(tasks []store.Task, edges []edge, pairReasons map[string]edge) []store.DuplicateGroup {
	parent := map[string]string{}
	find := func(x string) string {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, t := range tasks {
		parent[t.ID] = t.ID
	}
	for _, e := range edges {
		ra, rb := find(e.a), find(e.b)
		if ra != rb {
			parent[rb] = ra
		}
	}

	members := map[string][]string{}
	for _, t := range tasks {
		root := find(t.ID)
		members[root] = append(members[root], t.ID)
	}

	byID := map[string]store.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}

	var groups []store.DuplicateGroup
	for _, ids := range members {
		if len(ids) < 2 {
			continue
		}
		sort.Strings(ids)
		g := store.DuplicateGroup{TaskIDs: ids, Status: store.StatusPending}
		best := 0.0
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				e := pairReasons[pairKey(ids[i], ids[j])]
				ta, tb := byID[ids[i]], byID[ids[j]]
				keys := model.SharedKeywords(ta.Title+" "+ta.Context, tb.Title+" "+tb.Context, 6)
				g.Reasons = append(g.Reasons, store.Reason{
					TaskID:     ta.ID,
					OtherID:    tb.ID,
					TitleSim:   round2(e.titleSim),
					ContextSim: round2(e.contextSim),
					Score:      round2(e.score),
					SharedKeys: keys,
					Detail:     buildReasonDetail(ta, tb, e, keys),
				})
				if e.score > best {
					best = e.score
				}
			}
		}
		g.Score = round2(best)
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Score > groups[j].Score })
	return groups
}

func buildReasonDetail(ta, tb store.Task, e edge, keys []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "标题相似度 %.0f%%、上下文相似度 %.0f%%", e.titleSim*100, e.contextSim*100)
	if len(keys) > 0 {
		fmt.Fprintf(&b, "，共同关键词：%s", strings.Join(keys, "、"))
	}
	if ta.Project != tb.Project {
		b.WriteString("；任务分属不同项目")
	}
	return b.String()
}

func buildSuggestion(tasks []store.Task, ids []string) store.MergeSuggestion {
	byID := map[string]store.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	members := make([]store.Task, 0, len(ids))
	for _, id := range ids {
		members = append(members, byID[id])
	}

	projects := uniqueProjects(members)
	cross := len(projects) > 1
	sug := store.MergeSuggestion{
		CanMerge:        true,
		CrossProject:    cross,
		AssigneeMatch:   true,
		DueDateMatch:    true,
		ContextCompat:   true,
		SuggestedTitle:  longestTitle(members),
		SuggestedAction: "建议合并为一条任务，保留信息最完整的标题与上下文，避免重复跟进。",
	}
	if !cross {
		return sug
	}

	sug.AssigneeMatch = sameAssignees(members)
	sug.DueDateMatch = sameDueDates(members)
	sug.ContextCompat = contextCompatible(members)
	if !sug.AssigneeMatch {
		sug.BlockReasons = append(sug.BlockReasons, "负责人不一致，跨项目合并可能导致责任归属混乱")
	}
	if !sug.DueDateMatch {
		sug.BlockReasons = append(sug.BlockReasons, "截止时间不一致，合并后无法保留各自的时间约束")
	}
	if !sug.ContextCompat {
		sug.BlockReasons = append(sug.BlockReasons, "上下文差异较大，描述的目标或范围不兼容")
	}
	if len(sug.BlockReasons) > 0 {
		sug.CanMerge = false
		sug.SuggestedAction = "不建议直接合并：" + strings.Join(sug.BlockReasons, "；") + "。建议保留为独立任务。"
	}
	return sug
}

func sameAssignees(members []store.Task) bool {
	first := normalizeSet(members[0].Assignees)
	for _, m := range members[1:] {
		if !setEqual(first, normalizeSet(m.Assignees)) {
			return false
		}
	}
	return true
}

func sameDueDates(members []store.Task) bool {
	first := members[0].DueDate
	for _, m := range members[1:] {
		if m.DueDate != first {
			return false
		}
	}
	return true
}

func contextCompatible(members []store.Task) bool {
	for i := 0; i < len(members); i++ {
		for j := i + 1; j < len(members); j++ {
			_, ctx, _ := model.Score(members[i].Title, members[i].Context,
				members[j].Title, members[j].Context)
			if ctx < contextCompatThreshold {
				return false
			}
		}
	}
	return true
}

func longestTitle(members []store.Task) string {
	best := members[0].Title
	for _, m := range members[1:] {
		if len([]rune(m.Title)) > len([]rune(best)) {
			best = m.Title
		}
	}
	return best
}

func uniqueProjects(members []store.Task) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range members {
		if !seen[m.Project] {
			seen[m.Project] = true
			out = append(out, m.Project)
		}
	}
	return out
}

func normalizeSet(in []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" {
			out[v] = true
		}
	}
	return out
}

func setEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func keepMergedGroups(groups []store.DuplicateGroup) []store.DuplicateGroup {
	var out []store.DuplicateGroup
	for _, g := range groups {
		if g.Status == store.StatusMerged {
			out = append(out, g)
		}
	}
	return out
}

func pairKey(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}

func fingerprint(ids []string) string {
	cp := append([]string{}, ids...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func shortID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func currentTime() string {
	return timeNow().Format("2006-01-02T15:04:05Z07:00")
}

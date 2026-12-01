// Package engine 实现依赖图、影响链传播、批量重算与冲突检测。
package engine

import (
	"fmt"
	"sort"
	"strings"

	"formhelp/internal/model"
)

// Graph 是字段依赖图：Out[from] 列出“from 规则变化会影响到”的边。
type Graph struct {
	Out    map[string][]model.GraphEdge
	Fields map[string]*model.Field
}

// BuildGraph 从字段规则中提取条件显示、跨字段校验与显式依赖边。
func BuildGraph(fields []*model.Field) *Graph {
	g := &Graph{Out: map[string][]model.GraphEdge{}, Fields: map[string]*model.Field{}}
	for _, f := range fields {
		g.Fields[f.ID] = f
	}
	add := func(from, to, via, reason string) {
		if from == "" || to == "" || from == to {
			return
		}
		if _, ok := g.Fields[from]; !ok {
			return
		}
		for _, e := range g.Out[from] {
			if e.To == to {
				if !strings.Contains(e.Reason, reason) {
					e.Reason = e.Reason + "；" + reason
				}
				return
			}
		}
		g.Out[from] = append(g.Out[from], model.GraphEdge{
			From: from, To: to, Via: via, Reason: reason,
		})
	}
	for _, f := range fields {
		label := f.Label
		if v := f.Rules.VisibleWhen; v != nil {
			for _, c := range v.Conditions {
				ref := g.Fields[c.Field]
				refLabel := c.Field
				if ref != nil {
					refLabel = ref.Label
				}
				add(c.Field, f.ID, "visibility",
					fmt.Sprintf("「%s」的条件显示规则引用了「%s」", label, refLabel))
			}
		}
		if c := f.Rules.Cross; c != nil && c.Field != "" {
			ref := g.Fields[c.Field]
			refLabel := c.Field
			if ref != nil {
				refLabel = ref.Label
			}
			add(c.Field, f.ID, "cross",
				fmt.Sprintf("「%s」与「%s」存在跨字段%s校验", label, refLabel, crossWord(c.Type)))
		}
		for _, dep := range f.Rules.DependsOn {
			add(dep, f.ID, "explicit", fmt.Sprintf("「%s」显式依赖「%s」", label, fieldLabelOf(g.Fields, dep)))
		}
	}
	return g
}

func crossWord(t string) string {
	switch t {
	case "gte":
		return "不早于"
	case "lte":
		return "不晚于"
	case "eq":
		return "一致"
	case "neq":
		return "不一致"
	default:
		return t
	}
}

func fieldLabelOf(fields map[string]*model.Field, id string) string {
	if f, ok := fields[id]; ok && f != nil {
		return f.Label
	}
	return id
}

// Edges 返回去重后的全部边（按 From/To 排序）。
func (g *Graph) Edges() []model.GraphEdge {
	var edges []model.GraphEdge
	for _, list := range g.Out {
		edges = append(edges, list...)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	return edges
}

// Analyze 计算 changedID 规则变更沿依赖链传播的完整影响报告。
func Analyze(st *model.State, changedID string) (model.ImpactReport, error) {
	g := BuildGraph(st.Fields)
	changed, ok := g.Fields[changedID]
	if !ok {
		return model.ImpactReport{}, fmt.Errorf("字段不存在: %s", changedID)
	}
	depth := map[string]int{changedID: 0}
	paths := map[string][]string{changedID: {changedID}}
	vias := map[string][]string{}
	queue := []string{changedID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range g.Out[cur] {
			if _, seen := depth[e.To]; seen {
				continue
			}
			depth[e.To] = depth[cur] + 1
			paths[e.To] = append(append([]string{}, paths[cur]...), e.To)
			vias[e.To] = append(vias[e.To], e.Reason)
			queue = append(queue, e.To)
		}
	}
	nodes := make([]model.AffectedNode, 0, len(depth))
	for id, d := range depth {
		f := g.Fields[id]
		label := id
		if f != nil {
			label = f.Label
		}
		nodes = append(nodes, model.AffectedNode{
			FieldID: id, Label: label, Depth: d,
			Path: paths[id], Via: vias[id],
		})
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Depth != nodes[j].Depth {
			return nodes[i].Depth < nodes[j].Depth
		}
		oi, oj := 0, 0
		if fi := g.Fields[nodes[i].FieldID]; fi != nil {
			oi = fi.Order
		}
		if fj := g.Fields[nodes[j].FieldID]; fj != nil {
			oj = fj.Order
		}
		if oi != oj {
			return oi < oj
		}
		return nodes[i].FieldID < nodes[j].FieldID
	})
	edges := g.Edges()
	if edges == nil {
		edges = []model.GraphEdge{}
	}
	return model.ImpactReport{
		ChangedFieldID: changedID,
		ChangedLabel:   changed.Label,
		Affected:       nodes,
		Edges:          edges,
	}, nil
}

// ChainLabels 把 ID 路径转成标签路径。
func ChainLabels(st *model.State, path []string) []string {
	g := BuildGraph(st.Fields)
	out := make([]string, 0, len(path))
	for _, id := range path {
		if f, ok := g.Fields[id]; ok {
			out = append(out, f.Label)
		} else {
			out = append(out, id)
		}
	}
	return out
}

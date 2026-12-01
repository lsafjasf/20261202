package alignment

import "reqbreak/internal/model"

func toSet(sig []string) map[string]bool {
	m := make(map[string]bool, len(sig))
	for _, w := range sig {
		m[w] = true
	}
	return m
}

// overlapRatio 返回 a 的签名中有多少比例出现在 b 中。
func overlapRatio(a, b model.RequirementItem) float64 {
	if len(a.Signature) == 0 {
		return 0
	}
	bset := toSet(b.Signature)
	hit := 0
	for _, w := range a.Signature {
		if bset[w] {
			hit++
		}
	}
	return float64(hit) / float64(len(a.Signature))
}

// related 表示两个条目有足够的签名重叠，可视为同一需求的演化。
const relatedThreshold = 0.45

func related(a, b model.RequirementItem) bool {
	return overlapRatio(a, b) >= relatedThreshold || overlapRatio(b, a) >= relatedThreshold
}

type component struct {
	oldKeys map[string]bool
	newKeys map[string]bool
}

// buildComponents 把未直接命中的新旧条目按签名包含关系聚成连通分量，
// 分量内 1:N 即拆分、N:1 即合并、N:M 即重构。
func buildComponents(olds, news []model.RequirementItem) []component {
	parent := map[string]string{}
	find := func(k string) string {
		for parent[k] != "" && parent[k] != k {
			k = parent[k]
		}
		if parent[k] == "" {
			parent[k] = k
		}
		return k
	}
	union := func(a, b string) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}

	for _, o := range olds {
		find("o:" + o.Key)
	}
	for _, n := range news {
		find("n:" + n.Key)
	}
	for _, o := range olds {
		for _, n := range news {
			if related(o, n) {
				union("o:"+o.Key, "n:"+n.Key)
			}
		}
	}

	groups := map[string]*component{}
	for _, o := range olds {
		root := find("o:" + o.Key)
		c := groups[root]
		if c == nil {
			c = &component{oldKeys: map[string]bool{}, newKeys: map[string]bool{}}
			groups[root] = c
		}
		c.oldKeys[o.Key] = true
	}
	for _, n := range news {
		root := find("n:" + n.Key)
		c := groups[root]
		if c == nil {
			c = &component{oldKeys: map[string]bool{}, newKeys: map[string]bool{}}
			groups[root] = c
		}
		c.newKeys[n.Key] = true
	}

	var out []component
	for _, c := range groups {
		if len(c.oldKeys) == 0 || len(c.newKeys) == 0 {
			continue // 孤立的新增/删除在外部单独处理
		}
		out = append(out, *c)
	}
	return out
}

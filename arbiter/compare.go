package main

import "strings"

// claimKey 以“主体 + 谓词”作为跨模型对齐的稳定键。
func claimKey(c FactClaim) string {
	return normalize(c.Subject) + "|" + normalize(c.Predicate)
}

// normalize 统一大小写、空白与常见标点，降低表面差异对一致性判断的干扰。
func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"　", "",
		" ", "",
		"（", "(",
		"）", ")",
		"：", ":",
		"，", ",",
	)
	return replacer.Replace(s)
}

// compareResponses 对双方最新一轮响应做统一 Schema 下的主张对齐与状态标记。
// 已有的采纳决定在键未变化时保留，避免重答后仲裁员需要重新逐条选择。
func compareResponses(primary, backup *ModelResponse, previous []ComparisonEntry) []ComparisonEntry {
	primaryByKey := map[string]FactClaim{}
	backupByKey := map[string]FactClaim{}
	keyOrder := make([]string, 0)
	seen := map[string]bool{}

	addKey := func(k string) {
		if !seen[k] {
			seen[k] = true
			keyOrder = append(keyOrder, k)
		}
	}

	if primary != nil {
		for _, cl := range primary.Claims {
			k := claimKey(cl)
			primaryByKey[k] = cl
			addKey(k)
		}
	}
	if backup != nil {
		for _, cl := range backup.Claims {
			k := claimKey(cl)
			backupByKey[k] = cl
			addKey(k)
		}
	}

	priorAdopt := map[string]Role{}
	priorNote := map[string]string{}
	for _, e := range previous {
		priorAdopt[e.Key] = e.Adopted
		priorNote[e.Key] = e.Note
	}

	entries := make([]ComparisonEntry, 0, len(keyOrder))
	for _, k := range keyOrder {
		p, pOK := primaryByKey[k]
		b, bOK := backupByKey[k]

		entry := ComparisonEntry{
			Key:     k,
			Adopted: priorAdopt[k],
			Note:    priorNote[k],
			Primary: claimPtr(p, pOK),
			Backup:  claimPtr(b, bOK),
		}
		if pOK {
			entry.Subject = p.Subject
			entry.Predicate = p.Predicate
		} else {
			entry.Subject = b.Subject
			entry.Predicate = b.Predicate
		}

		switch {
		case pOK && bOK:
			if normalize(p.Object) == normalize(b.Object) {
				entry.Status = ClaimAgree
			} else {
				entry.Status = ClaimConflict
			}
		default:
			entry.Status = ClaimMissing
			if pOK {
				entry.Note = mergeNote(entry.Note, "备用模型缺失该主张")
			} else {
				entry.Note = mergeNote(entry.Note, "主模型缺失该主张")
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

func claimPtr(c FactClaim, ok bool) *FactClaim {
	if !ok {
		return nil
	}
	cp := c
	return &cp
}

func mergeNote(existing, added string) string {
	if existing == "" {
		return added
	}
	if strings.Contains(existing, added) {
		return existing
	}
	return existing + "；" + added
}

// summarizeCounts 统计三类主张的数量，供前端摘要展示。
func summarizeCounts(entries []ComparisonEntry) (agree, conflict, missing int) {
	for _, e := range entries {
		switch e.Status {
		case ClaimAgree:
			agree++
		case ClaimConflict:
			conflict++
		default:
			missing++
		}
	}
	return
}

package main

import (
	"strings"
)

// splitSegments 按行切分文本为段落，忽略空行。
func splitSegments(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// expectedKey 用于在版本切换前后对比同一位置的预期译法。
func expectedKey(segmentID, termID string) string { return segmentID + "|" + termID }

// expectation 是一个 (段落, 术语) 位置经消歧后的预期译法。
type expectation struct {
	term   Term
	chosen Target
	reason string
}

// computeExpectations 对项目全部段落计算每个术语位置的预期译法。
func computeExpectations(p *Project, gv *GlossaryVersion, model mockModel) map[string]expectation {
	m := map[string]expectation{}
	if gv == nil {
		return m
	}
	for i := range p.Segments {
		seg := &p.Segments[i]
		srcLower := strings.ToLower(seg.Source)
		for _, term := range gv.Terms {
			if term.Source == "" || !strings.Contains(srcLower, strings.ToLower(term.Source)) {
				continue
			}
			chosen, reason := model.Disambiguate(seg.Source, term)
			if chosen.Text == "" {
				continue
			}
			m[expectedKey(seg.ID, term.ID)] = expectation{term, chosen, reason}
		}
	}
	return m
}

// analyze 重新扫描项目全部段落，重建 Issue 列表。
// oldGV 非 nil 时（术语表版本切换），对比新旧预期译法并标记受影响段落。
func analyze(p *Project, gv, oldGV *GlossaryVersion, model mockModel) {
	prev := computeExpectations(p, oldGV, model)
	next := computeExpectations(p, gv, model)
	prevResolved := map[string]bool{}
	for _, is := range p.Issues {
		if is.Resolved {
			prevResolved[expectedKey(is.SegmentID, is.TermID)] = true
		}
	}

	p.Issues = nil
	for i := range p.Segments {
		seg := &p.Segments[i]
		seg.Affected = false
		tgtLower := strings.ToLower(seg.Translation)
		if oldGV != nil {
			// 该段任一术语的预期译法因版本切换而变化（含新增/移除）即受影响。
			seg.Affected = segmentAffected(seg.ID, prev, next)
		}
		if gv == nil {
			continue
		}
		for _, exp := range expectationsOf(seg.ID, next) {
			if strings.Contains(tgtLower, strings.ToLower(exp.chosen.Text)) {
				continue // 已采用指定译法
			}
			found := ""
			for _, t := range exp.term.Targets {
				if t.Text != exp.chosen.Text && t.Text != "" &&
					strings.Contains(tgtLower, strings.ToLower(t.Text)) {
					found = t.Text
					break
				}
			}
			p.Issues = append(p.Issues, Issue{
				ID:        newID(),
				SegmentID: seg.ID,
				TermID:    exp.term.ID,
				Source:    exp.term.Source,
				Expected:  exp.chosen.Text,
				Found:     found,
				Reason:    exp.reason,
				Resolved:  prevResolved[expectedKey(seg.ID, exp.term.ID)],
			})
		}
	}
}

// expectationsOf 返回某段落的全部预期译法。
func expectationsOf(segmentID string, m map[string]expectation) []expectation {
	var out []expectation
	for key, exp := range m {
		if strings.HasPrefix(key, segmentID+"|") {
			out = append(out, exp)
		}
	}
	return out
}

// segmentAffected 判断某段落在新旧版本间的预期译法是否发生变化。
func segmentAffected(segmentID string, prev, next map[string]expectation) bool {
	prefix := segmentID + "|"
	for key, old := range prev {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		exp, ok := next[key]
		if !ok || exp.chosen.Text != old.chosen.Text {
			return true
		}
	}
	for key := range next {
		if strings.HasPrefix(key, prefix) {
			if _, ok := prev[key]; !ok {
				return true
			}
		}
	}
	return false
}

// applyIssue 将 Issue 的建议译法应用到对应段落，返回修改前后文本。
func applyIssue(p *Project, issueID string) (before, after string, ok bool) {
	var target *Issue
	for i := range p.Issues {
		if p.Issues[i].ID == issueID {
			target = &p.Issues[i]
			break
		}
	}
	if target == nil || target.Resolved {
		return "", "", false
	}
	for i := range p.Segments {
		seg := &p.Segments[i]
		if seg.ID != target.SegmentID {
			continue
		}
		before = seg.Translation
		if target.Found != "" {
			seg.Translation = strings.Replace(seg.Translation, target.Found, target.Expected, 1)
		} else {
			// 译稿缺失该术语译法：追加到段末。
			seg.Translation = strings.TrimRight(seg.Translation, " ") + " " + target.Expected
		}
		after = seg.Translation
		target.Resolved = true
		target.Found = ""
		return before, after, true
	}
	return "", "", false
}

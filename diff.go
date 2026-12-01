package main

import "fmt"

func buildComparison(job *Job, left, right *Version) Comparison {
	result := Comparison{
		JobID:   job.ID,
		Left:    summarizeVersion(left),
		Right:   summarizeVersion(right),
		Clauses: []ClauseDiff{},
	}
	seen := map[string]bool{}
	for _, section := range left.Sections {
		seen[section.ID] = true
		other := findSection(right, section.ID)
		result.Clauses = append(result.Clauses, compareSection(section, other))
	}
	for _, section := range right.Sections {
		if seen[section.ID] {
			continue
		}
		result.Clauses = append(result.Clauses, compareSection(nil, section))
	}
	for _, clause := range result.Clauses {
		if !clause.Conflict || clause.Left == nil || clause.Right == nil {
			continue
		}
		kind := conflictMerge
		if clause.Left.Locked || clause.Right.Locked {
			kind = conflictLocked
		}
		result.Conflicts = append(result.Conflicts, ConflictRecord{
			ID:             newID("cmp"),
			Kind:           kind,
			SectionID:      clause.SectionID,
			Message:        fmt.Sprintf("“%s”在两个版本中内容不同，需要决定保留哪一份。", clause.Heading),
			ResolutionHint: "锁定或人工撰写的条款不会被自动覆盖；请选择保留的那一份。",
			Left:           sideFromSection(left, clause.Left),
			Right:          sideFromSection(right, clause.Right),
		})
	}
	return result
}

func compareSection(left, right *Section) ClauseDiff {
	clause := ClauseDiff{Conflict: false}
	switch {
	case left == nil && right != nil:
		clause.SectionID = right.ID
		clause.Heading = right.Heading
		clause.Status = "added"
		clause.Right = right
		clause.RightDiff = []DiffSpan{{Type: "add", Text: right.Text}}
		clause.Resolution = "incoming"
	case right == nil && left != nil:
		clause.SectionID = left.ID
		clause.Heading = left.Heading
		clause.Status = "removed"
		clause.Left = left
		clause.LeftDiff = []DiffSpan{{Type: "del", Text: left.Text}}
		clause.Resolution = "base"
	case left != nil && right != nil:
		clause.SectionID = left.ID
		clause.Heading = left.Heading
		clause.Left = left
		clause.Right = right
		clause.LeftDiff, clause.RightDiff = diffText(left.Text, right.Text)
		if left.Text == right.Text {
			clause.Status = "same"
			clause.Resolution = "same"
			return clause
		}
		clause.Status = "changed"
		clause.Conflict = left.Locked || right.Locked ||
			(left.Source.Kind == kindManual && right.Source.Kind == kindManual)
		switch {
		case left.Locked || right.Locked:
			clause.Resolution = "locked"
		case right.Source.Kind == kindManual:
			clause.Resolution = "incoming"
		case left.Source.Kind == kindManual:
			clause.Resolution = "base"
		default:
			clause.Resolution = "choice"
		}
	}
	return clause
}

func summarizeVersion(version *Version) VersionSummary {
	if version == nil {
		return VersionSummary{}
	}
	return VersionSummary{
		ID:        version.ID,
		Name:      version.Name,
		Locale:    version.Locale,
		Origin:    version.Origin,
		Revision:  version.Revision,
		CreatedAt: version.CreatedAt,
	}
}

func sideFromSection(version *Version, section *Section) ConflictSide {
	if section == nil {
		return ConflictSide{}
	}
	return ConflictSide{
		VersionID:   version.ID,
		VersionName: version.Name,
		SectionID:   section.ID,
		Heading:     section.Heading,
		Text:        section.Text,
		SourceKind:  section.Source.Kind,
		Locked:      section.Locked,
	}
}

func diffText(left, right string) ([]DiffSpan, []DiffSpan) {
	a, b := []rune(left), []rune(right)
	rows, cols := len(a)+1, len(b)+1
	lcs := make([][]int, rows)
	for i := range lcs {
		lcs[i] = make([]int, cols)
	}
	for i := 1; i < rows; i++ {
		for j := 1; j < cols; j++ {
			if a[i-1] == b[j-1] {
				lcs[i][j] = lcs[i-1][j-1] + 1
			} else if lcs[i-1][j] >= lcs[i][j-1] {
				lcs[i][j] = lcs[i-1][j]
			} else {
				lcs[i][j] = lcs[i][j-1]
			}
		}
	}
	type operation struct {
		leftType  string
		rightType string
		text      string
	}
	ops := make([]operation, 0, len(a)+len(b))
	for i, j := len(a), len(b); i > 0 || j > 0; {
		switch {
		case i > 0 && j > 0 && a[i-1] == b[j-1]:
			ops = append(ops, operation{"same", "same", string(a[i-1])})
			i--
			j--
		case j > 0 && (i == 0 || lcs[i][j-1] >= lcs[i-1][j]):
			ops = append(ops, operation{"", "add", string(b[j-1])})
			j--
		default:
			ops = append(ops, operation{"del", "", string(a[i-1])})
			i--
		}
	}
	leftSpans, rightSpans := []DiffSpan{}, []DiffSpan{}
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op.leftType != "" {
			leftSpans = appendSpan(leftSpans, op.leftType, op.text)
		}
		if op.rightType != "" {
			rightSpans = appendSpan(rightSpans, op.rightType, op.text)
		}
	}
	return leftSpans, rightSpans
}

func appendSpan(spans []DiffSpan, spanType, text string) []DiffSpan {
	if len(spans) > 0 && spans[len(spans)-1].Type == spanType {
		spans[len(spans)-1].Text += text
		return spans
	}
	return append(spans, DiffSpan{Type: spanType, Text: text})
}

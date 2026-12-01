package rewrite

import "feedbackrewrite/internal/domain"

const matchSimilarityThreshold = 0.42

// AlignSentences 用“事实链接优先 + 文本相似度”的 LCS 对齐两侧句子，
// 按阅读顺序输出并列比较行：equal / modified / only_left / only_right。
func AlignSentences(left, right []domain.Sentence) []domain.SentencePair {
	n, m := len(left), len(right)

	match := make([][]bool, n)
	sim := make([][]float64, n)
	for i := range left {
		match[i] = make([]bool, m)
		sim[i] = make([]float64, m)
		for j := range right {
			score := similarity(left[i].Text, right[j].Text)
			if left[i].Section == right[j].Section && shareFact(left[i], right[j]) {
				if score < 0.55 {
					score = 0.55
				}
				match[i][j] = true
			} else {
				match[i][j] = score >= matchSimilarityThreshold
			}
			sim[i][j] = score
		}
	}

	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			best := dp[i-1][j]
			if dp[i][j-1] > best {
				best = dp[i][j-1]
			}
			if match[i-1][j-1] && dp[i-1][j-1]+1 > best {
				best = dp[i-1][j-1] + 1
			}
			dp[i][j] = best
		}
	}

	// 回溯得到有序对齐步骤。
	type step struct {
		kind string
		li   int
		rj   int
	}
	var steps []step
	i, j := n, m
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && match[i-1][j-1] && dp[i][j] == dp[i-1][j-1]+1:
			steps = append(steps, step{kind: domain.PairModified, li: i - 1, rj: j - 1})
			i--
			j--
		case i > 0 && dp[i][j] == dp[i-1][j]:
			steps = append(steps, step{kind: domain.PairOnlyLeft, li: i - 1})
			i--
		default:
			steps = append(steps, step{kind: domain.PairOnlyRight, rj: j - 1})
			j--
		}
	}

	pairs := make([]domain.SentencePair, 0, len(steps))
	for k := len(steps) - 1; k >= 0; k-- {
		st := steps[k]
		switch st.kind {
		case domain.PairOnlyLeft:
			leftSentence := left[st.li]
			pairs = append(pairs, domain.SentencePair{Kind: domain.PairOnlyLeft, Left: &leftSentence})
		case domain.PairOnlyRight:
			rightSentence := right[st.rj]
			pairs = append(pairs, domain.SentencePair{Kind: domain.PairOnlyRight, Right: &rightSentence})
		default:
			leftSentence := left[st.li]
			rightSentence := right[st.rj]
			score := sim[st.li][st.rj]
			kind := domain.PairModified
			if normalize(leftSentence.Text) == normalize(rightSentence.Text) {
				kind = domain.PairEqual
			}
			pairs = append(pairs, domain.SentencePair{
				Kind:       kind,
				Similarity: roundScore(score),
				Left:       &leftSentence,
				Right:      &rightSentence,
			})
		}
	}
	return pairs
}

func shareFact(a, b domain.Sentence) bool {
	seen := make(map[string]bool, len(a.FactIDs))
	for _, id := range a.FactIDs {
		if id != "" {
			seen[id] = true
		}
	}
	for _, id := range b.FactIDs {
		if seen[id] {
			return true
		}
	}
	return false
}

func roundScore(s float64) float64 {
	return float64(int(s*100+0.5)) / 100
}

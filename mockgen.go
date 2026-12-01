package main

import (
	"fmt"
	"sort"
	"strings"
)

// BuildCandidates 为一个章节产出候选题目，数量尽量接近 want，结果可复现。
func (g *Generator) BuildCandidates(ch *Chapter, types []QuestionType, want int) []genCandidate {
	sentences := splitSentences(ch.Content)
	if len(sentences) == 0 || len(types) == 0 {
		return nil
	}
	var out []genCandidate
	seenStem := map[string]bool{}
	for si, sentence := range sentences {
		if len(out) >= want {
			break
		}
		keywords := extractKeywords(sentence)
		if len(keywords) < 2 {
			continue
		}
		t := types[si%len(types)]
		seed := hashSeed(ch.ID, fmt.Sprint(ch.Version), sentence, string(t))
		var cand genCandidate
		var ok bool
		switch t {
		case QTypeSingle:
			cand, ok = g.buildSingle(sentence, keywords, seed)
		case QTypeMultiple:
			cand, ok = g.buildMultiple(sentence, keywords, seed)
		case QTypeJudge:
			cand, ok = g.buildJudge(sentence, keywords, seed)
		}
		if ok && !seenStem[cand.Stem] {
			cand.Evidence = sentence
			seenStem[cand.Stem] = true
			out = append(out, cand)
		}
	}
	return out
}

func stableShuffle(n int, seed uint64) []int {
	idx := make([]int, n)
	keys := make([]uint64, n)
	for i := range idx {
		idx[i] = i
		keys[i] = hashSeed(fmt.Sprintf("shuffle-%d-%d", seed, i))
	}
	sort.Slice(idx, func(a, b int) bool { return keys[idx[a]] < keys[idx[b]] })
	return idx
}

func (g *Generator) buildSingle(sentence string, keywords []string, seed uint64) (genCandidate, bool) {
	answer := keywords[0]
	distractors := pickDistractors(keywords[1:], answer, seed, 3)
	if len(distractors) < 3 {
		return genCandidate{}, false
	}
	options := append([]string{answer}, distractors...)
	order := stableShuffle(len(options), seed)
	shuffled := make([]string, len(options))
	answerIdx := -1
	for pos, from := range order {
		shuffled[pos] = options[from]
		if options[from] == answer {
			answerIdx = pos
		}
	}
	stem := "原文空缺处应填入哪一项：「" + strings.Replace(sentence, answer, "____", 1) + "」"
	return genCandidate{
		Type:        QTypeSingle,
		Stem:        stem,
		Options:     shuffled,
		Answer:      []int{answerIdx},
		Explanation: fmt.Sprintf("原文依据为「%s」，空缺对应概念是“%s”。", sentence, answer),
	}, true
}

func (g *Generator) buildMultiple(sentence string, keywords []string, seed uint64) (genCandidate, bool) {
	if len(keywords) < 4 {
		return genCandidate{}, false
	}
	correct := []string{keywords[0], keywords[1]}
	distractors := pickDistractors(keywords[2:], strings.Join(correct, ""), seed, 2)
	if len(distractors) < 2 {
		return genCandidate{}, false
	}
	options := append(append([]string{}, correct...), distractors...)
	order := stableShuffle(len(options), seed)
	shuffled := make([]string, len(options))
	var answer []int
	for pos, from := range order {
		shuffled[pos] = options[from]
		if from < len(correct) {
			answer = append(answer, pos)
		}
	}
	sort.Ints(answer)
	stem := "根据原文表述，下列哪些概念在句中出现过？"
	return genCandidate{
		Type:        QTypeMultiple,
		Stem:        stem,
		Options:     shuffled,
		Answer:      answer,
		Explanation: fmt.Sprintf("原文「%s」中出现的概念为“%s”和“%s”。", sentence, correct[0], correct[1]),
	}, true
}

func (g *Generator) buildJudge(sentence string, keywords []string, seed uint64) (genCandidate, bool) {
	statement := sentence
	correctIdx := 0
	explanation := fmt.Sprintf("该表述与原文一致，原文为「%s」。", sentence)
	if seed%2 == 1 && len(keywords) >= 2 {
		statement = strings.Replace(sentence, keywords[0], keywords[1], 1)
		correctIdx = 1
		explanation = fmt.Sprintf("原文为「%s」，题面将“%s”替换成了“%s”，因此表述错误。", sentence, keywords[0], keywords[1])
	}
	return genCandidate{
		Type:        QTypeJudge,
		Stem:        "判断以下表述是否符合原文：「" + statement + "」",
		Options:     []string{"正确", "错误"},
		Answer:      []int{correctIdx},
		Explanation: explanation,
	}, true
}

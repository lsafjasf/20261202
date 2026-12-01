// Package model 是本地 mock 的相似度模型，纯标准库实现，不访问外部服务。
package model

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	TitleWeight   = 0.6
	ContextWeight = 0.4
	// MatchThreshold 是判定为高度相似的总分阈值。
	MatchThreshold = 0.38
)

var stopwords = map[string]bool{
	"的": true, "了": true, "和": true, "与": true, "在": true, "把": true,
	"对": true, "进行": true, "一个": true, "任务": true, "需要": true,
	"the": true, "a": true, "an": true, "and": true, "or": true,
	"to": true, "of": true, "for": true, "in": true, "on": true,
}

// tokens 对文本做混合分词：
// 连续拉丁字母/数字构成单词（单词 + 相邻词 bigram），CJK 文本生成单字 unigram + bigram。
func tokens(text string) []string {
	text = strings.ToLower(strings.TrimSpace(text))
	var latin strings.Builder
	var cjk []rune
	var words []string
	var out []string

	flushLatin := func() {
		if latin.Len() == 0 {
			return
		}
		word := latin.String()
		latin.Reset()
		if !stopwords[word] {
			words = append(words, word)
			out = append(out, word)
		}
	}
	flushWordBigram := func() {
		if len(words) >= 2 {
			a, b := words[len(words)-2], words[len(words)-1]
			out = append(out, "b:"+a+"_"+b)
		}
	}
	flushCJK := func() {
		if len(cjk) == 0 {
			return
		}
		for i, r := range cjk {
			word := string(r)
			if !stopwords[word] {
				out = append(out, "u:"+word)
			}
			if i+1 < len(cjk) {
				bigram := string(cjk[i]) + string(cjk[i+1])
				if !stopwords[bigram] {
					out = append(out, "b:"+bigram)
				}
			}
		}
		cjk = nil
	}

	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			flushLatin()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if r < 128 {
				flushCJK()
				latin.WriteRune(r)
			} else {
				flushLatin()
				cjk = append(cjk, r)
			}
		default:
			flushLatin()
			flushWordBigram()
			flushCJK()
		}
	}
	flushLatin()
	flushWordBigram()
	flushCJK()
	return out
}

func tokenSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, t := range tokens(text) {
		set[t] = true
	}
	return set
}

// Jaccard 返回两个集合的交并比，空集对返回 0。
func Jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// blendedJaccard 混合 unigram 与 bigram 的 Jaccard，
// unigram 对改写/换序更鲁棒，bigram 保留局部词序信息。
func blendedJaccard(a, b map[string]bool) float64 {
	uniA, biA := ngramSetsFromMixed(a)
	uniB, biB := ngramSetsFromMixed(b)
	return 0.65*Jaccard(uniA, uniB) + 0.35*Jaccard(biA, biB)
}

func ngramSetsFromMixed(mixed map[string]bool) (uni, bi map[string]bool) {
	uni, bi = map[string]bool{}, map[string]bool{}
	for t := range mixed {
		if len(t) >= 2 && t[:2] == "b:" {
			bi[t] = true
		} else {
			uni[t] = true
		}
	}
	return
}

// Score 计算标题/上下文相似度与加权总分。
func Score(titleA, contextA, titleB, contextB string) (titleSim, contextSim, total float64) {
	titleSim = blendedJaccard(tokenSet(titleA), tokenSet(titleB))
	contextSim = blendedJaccard(tokenSet(contextA), tokenSet(contextB))
	total = TitleWeight*titleSim + ContextWeight*contextSim
	return
}

// SharedKeywords 返回两边共同出现的可读关键词（去掉内部分词前缀）。
func SharedKeywords(textA, textB string, limit int) []string {
	a, b := tokenSet(textA), tokenSet(textB)
	var words []string
	seen := map[string]bool{}
	for k := range a {
		if !b[k] {
			continue
		}
		word := strings.TrimPrefix(strings.TrimPrefix(k, "b:"), "u:")
		if stopwords[word] || seen[word] {
			continue
		}
		seen[word] = true
		words = append(words, word)
	}
	sort.Slice(words, func(i, j int) bool {
		ri, rj := utf8.RuneCountInString(words[i]), utf8.RuneCountInString(words[j])
		if ri != rj {
			return ri > rj
		}
		return words[i] < words[j]
	})
	if len(words) > limit {
		words = words[:limit]
	}
	return words
}

// IsDuplicate 判断总分是否达到高度相似阈值。
func IsDuplicate(total float64) bool {
	return total >= MatchThreshold
}

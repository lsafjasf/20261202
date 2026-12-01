package semantic

import (
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

const vectorDim = 128

// mock 语义规范化用的停用词与同义词表，让释义不同的问题收敛到相近特征。
var stopwords = []string{"请问", "一下", "呢", "吗", "的", "是", "什么"}

var synonyms = map[string]string{
	"如何": "怎么",
	"怎样": "怎么",
	"咋样": "怎么",
	"申报": "申请",
	"流程": "步骤",
}

// Normalize 规范化问题：小写、去首尾标点、压缩空白、统一中英文标点与全角字符。
func Normalize(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	var b strings.Builder
	b.Grow(len(q))
	prevSpace := false
	for _, r := range q {
		switch r {
		case '？', '?', '！', '!', '。', '，', ',', '；', ';', '：', ':', '、', '“', '”', '"', '\'', '（', '）', '(', ')', '\n', '\t':
			r = ' '
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteRune(' ')
			}
			prevSpace = true
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	out := strings.TrimSpace(b.String())
	for from, to := range synonyms {
		out = strings.ReplaceAll(out, from, to)
	}
	for _, word := range stopwords {
		out = strings.ReplaceAll(out, " "+word+" ", " ")
		out = strings.TrimPrefix(out, word+" ")
		out = strings.TrimSuffix(out, " "+word)
	}
	return strings.TrimSpace(out)
}

// Similarity 综合向量余弦与 token 重叠系数：max 方式让短文本释义也能稳定命中，
// 完全无关问题的重叠与余弦都接近 0，不会误命中。
func Similarity(a, b []float64, normA, normB string) float64 {
	cos := Cosine(a, b)
	tokensA := map[string]bool{}
	tokensB := map[string]bool{}
	for _, t := range tokenize(normA) {
		tokensA[t] = true
	}
	for _, t := range tokenize(normB) {
		tokensB[t] = true
	}
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return cos
	}
	common := 0
	for t := range tokensA {
		if tokensB[t] {
			common++
		}
	}
	overlap := float64(common) / float64(min(len(tokensA), len(tokensB)))
	return max(cos, overlap)
}

// tokenize 对拉丁/数字按词切分；对连续汉字取 bigram，单字退化为 unigram。
func tokenize(norm string) []string {
	tokens := []string{}
	runes := []rune(norm)
	var latin strings.Builder
	flushLatin := func() {
		if latin.Len() > 0 {
			tokens = append(tokens, latin.String())
			latin.Reset()
		}
	}
	han := []rune{}
	flushHan := func() {
		if len(han) == 0 {
			return
		}
		if len(han) == 1 {
			tokens = append(tokens, string(han))
		} else {
			for i := 0; i+1 < len(han); i++ {
				tokens = append(tokens, string(han[i:i+2]))
			}
		}
		han = han[:0]
	}
	for _, r := range runes {
		switch {
		case unicode.Is(unicode.Han, r):
			flushLatin()
			han = append(han, r)
		case isLatinOrDigit(r):
			flushHan()
			latin.WriteRune(r)
		default:
			flushLatin()
			flushHan()
		}
	}
	flushLatin()
	flushHan()
	return tokens
}

func isLatinOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

// Embed 生成确定性的 mock 语义向量：特征哈希到固定维度后做 L2 归一化。
// 共享 token 的问题向量方向接近，余弦相似度可反映语义近似程度。
func Embed(norm string) []float64 {
	tokens := tokenize(norm)
	vec := make([]float64, vectorDim)
	for _, tok := range tokens {
		h := fnv.New64a()
		_, _ = h.Write([]byte(tok))
		sum := h.Sum64()
		idx := int(sum % vectorDim)
		sign := 1.0
		if (sum>>32)&1 == 1 {
			sign = -1.0
		}
		vec[idx] += sign
	}
	normLen := 0.0
	for _, v := range vec {
		normLen += v * v
	}
	if normLen == 0 {
		return vec
	}
	normLen = math.Sqrt(normLen)
	for i := range vec {
		vec[i] /= normLen
	}
	return vec
}

// Cosine 计算两个向量的余弦相似度。
func Cosine(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	dot, na, nb := 0.0, 0.0, 0.0
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

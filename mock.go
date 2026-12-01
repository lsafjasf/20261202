package main

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Generator 本地 mock 模型：不调用任何外部服务，
// 仅依据章节文本和稳定哈希产出可复现的选择题、答案与解析。
type Generator struct{}

func NewGenerator() *Generator { return &Generator{} }

type genCandidate struct {
	Type        QuestionType
	Stem        string
	Options     []string
	Answer      []int
	Explanation string
	Evidence    string
}

// splitSentences 按中英文句末标点切分句子，过滤过短片段。
func splitSentences(text string) []string {
	repl := strings.NewReplacer("\n", "。", "\r", "", "！", "。", "？", "。", "!", "。", "?", "。", ";", "。", "；", "。")
	text = repl.Replace(text)
	raw := strings.Split(text, "。")
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) >= 8 {
			out = append(out, s)
		}
	}
	return out
}

var stopRunes = map[rune]bool{
	'的': true, '了': true, '是': true, '在': true, '和': true, '与': true, '或': true,
	'为': true, '对': true, '中': true, '上': true, '下': true, '及': true, '并': true,
	'以': true, '将': true, '被': true, '把': true, '这': true, '那': true, '其': true,
}

// extractKeywords 用轻量 n-gram 规则抽取关键词，按出现频次与长度打分。
func extractKeywords(sentence string) []string {
	runes := []rune(sentence)
	scores := map[string]int{}
	for n := 4; n >= 2; n-- {
		for i := 0; i+n <= len(runes); i++ {
			gram := runes[i : i+n]
			ok := true
			for _, r := range gram {
				if stopRunes[r] || unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsDigit(r) {
					ok = false
					break
				}
			}
			if ok {
				scores[string(gram)] += n
			}
		}
	}
	type kw struct {
		word  string
		score int
	}
	var list []kw
	for w, sc := range scores {
		list = append(list, kw{w, sc})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].word < list[j].word
	})
	out := make([]string, 0, 6)
	for _, item := range list {
		covered := false
		for _, picked := range out {
			if strings.Contains(picked, item.word) || strings.Contains(item.word, picked) {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, item.word)
		}
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// hashSeed 让同一章节版本生成结果稳定、不同章节/轮次互不相同。
func hashSeed(parts ...string) uint64 {
	h := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return binary.BigEndian.Uint64(h[:8])
}

func pickDistractors(keywords []string, answer string, seed uint64, need int) []string {
	pool := make([]string, 0, len(keywords))
	for _, k := range keywords {
		if k != answer && !strings.Contains(k, answer) && !strings.Contains(answer, k) {
			pool = append(pool, k)
		}
	}
	templates := []string{"相关背景知识", "教材补充案例", "课堂讨论结论", "课后练习要点"}
	for _, t := range templates {
		if len(pool) >= need {
			break
		}
		pool = append(pool, t)
	}
	if len(pool) < need {
		return nil
	}
	// 用稳定哈希打乱候选顺序。
	idx := make([]int, len(pool))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool {
		ha := hashSeed("distractor", answer, pool[idx[a]], string(rune(seed)))
		hb := hashSeed("distractor", answer, pool[idx[b]], string(rune(seed)))
		return ha < hb
	})
	out := make([]string, 0, need)
	for _, i := range idx[:need] {
		out = append(out, pool[i])
	}
	return out
}

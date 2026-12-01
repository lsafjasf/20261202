package proofread

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var chineseTypos = map[string]string{
	"更块":   "更快",
	"登陆":   "登录",
	"帐号":   "账号",
	"按耐":   "按捺",
	"既使":   "即使",
	"做为":   "作为",
	"其它":   "其他",
	"因该":   "应该",
	"以经":   "已经",
	"部份":   "部分",
	"兴高彩烈": "兴高采烈",
	"迫不急待": "迫不及待",
	"一如继往": "一如既往",
	"截止目前": "截至目前",
}

var englishTypos = map[string]string{
	"teh":        "the",
	"recieve":    "receive",
	"seperate":   "separate",
	"occured":    "occurred",
	"adress":     "address",
	"definately": "definitely",
	"accomodate": "accommodate",
	"wich":       "which",
	"thier":      "their",
	"untill":     "until",
}

var englishTypoPattern = regexp.MustCompile(`(?i)\b(teh|recieve|seperate|occured|adress|definately|accomodate|wich|thier|untill)\b`)

var madePattern = regexp.MustCompile(`做(的)(好|很好|不错|不好|更好)`)

func (a *analysis) checkSpelling() {
	keys := make([]string, 0, len(chineseTypos))
	for key := range chineseTypos {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return len([]rune(keys[i])) > len([]rune(keys[j]))
	})
	for _, key := range keys {
		keyRunes := []rune(key)
		for pos := 0; pos+len(keyRunes) <= len(a.rs); pos++ {
			if !runesEqual(a.rs[pos:pos+len(keyRunes)], keyRunes) {
				continue
			}
			replacement := chineseTypos[key]
			a.add(
				"spell.common_typo",
				pos, pos+len(keyRunes),
				fmt.Sprintf("「%s」是常见错别字，建议改为「%s」。", key, replacement),
				replacement,
				0.97,
			)
			pos += len(keyRunes) - 1
		}
	}

	for _, match := range englishTypoPattern.FindAllStringIndex(a.text, -1) {
		word := a.text[match[0]:match[1]]
		replacement, ok := englishTypos[strings.ToLower(word)]
		if !ok {
			continue
		}
		start := runeLen(a.text[:match[0]])
		end := start + runeLen(word)
		a.add(
			"spell.common_typo",
			start, end,
			fmt.Sprintf("英文拼写「%s」建议改为「%s」。", word, replacement),
			replacement,
			0.96,
		)
	}

	for _, match := range madePattern.FindAllStringSubmatchIndex(a.text, -1) {
		start := runeLen(a.text[:match[0]])
		phrase := a.text[match[0]:match[1]]
		fixed := strings.Replace(phrase, "做的", "做得", 1)
		a.add(
			"spell.common_typo",
			start, start+runeLen(phrase),
			"「做的」在动词后应写作「做得」。",
			fixed,
			0.93,
		)
	}
}

func runesEqual(left, right []rune) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

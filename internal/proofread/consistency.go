package proofread

import (
	"fmt"
	"regexp"
	"strconv"
)

type termPair struct {
	Preferred string
	Alternate string
	Reason    string
}

var termPairs = []termPair{
	{Preferred: "用户", Alternate: "使用者", Reason: "产品文档中的目标角色称谓"},
	{Preferred: "账号", Alternate: "帐号", Reason: "登录凭据的标准写法"},
	{Preferred: "登录", Alternate: "登陆", Reason: "进入系统的标准动词"},
	{Preferred: "反馈", Alternate: "回馈", Reason: "意见收集的标准术语"},
}

var (
	chinesePercentPattern = regexp.MustCompile(`百分之([零〇一二两三四五六七八九十百]+)`)
	arabicPercentPattern  = regexp.MustCompile(`\d+(?:\.\d+)?\s*[%％]`)
	chineseDatePattern    = regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日`)
	isoDatePattern        = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

func (a *analysis) checkConsistency() {
	a.checkTermConsistency()
	a.checkNumberConsistency()
	a.checkDateConsistency()
}

func (a *analysis) checkTermConsistency() {
	for _, pair := range termPairs {
		preferredRunes := []rune(pair.Preferred)
		alternateRunes := []rune(pair.Alternate)
		preferredCount := countRuneSequence(a.rs, preferredRunes)
		if preferredCount == 0 {
			continue
		}
		for _, pos := range findRuneSequence(a.rs, alternateRunes) {
			a.add(
				"consistency.term",
				pos, pos+len(alternateRunes),
				fmt.Sprintf("全文混用「%s」与「%s」（%s），建议统一为「%s」。", pair.Preferred, pair.Alternate, pair.Reason, pair.Preferred),
				pair.Preferred,
				0.92,
			)
		}
	}
}

func (a *analysis) checkNumberConsistency() {
	chineseMatches := chinesePercentPattern.FindAllStringSubmatchIndex(a.text, -1)
	arabicMatches := arabicPercentPattern.FindAllStringIndex(a.text, -1)
	if len(chineseMatches) == 0 || len(arabicMatches) == 0 {
		return
	}
	for _, match := range chineseMatches {
		phrase := a.text[match[0]:match[1]]
		numberText := a.text[match[2]:match[3]]
		value, ok := chineseNumberToInt(numberText)
		suggestion := phrase
		if ok {
			suggestion = strconv.Itoa(value) + "%"
		}
		start := runeLen(a.text[:match[0]])
		a.add(
			"consistency.number_format",
			start, start+runeLen(phrase),
			fmt.Sprintf("全文同时使用中文百分比与数字百分比，建议统一为「%s」。", suggestion),
			suggestion,
			0.86,
		)
	}
}

func (a *analysis) checkDateConsistency() {
	chineseMatches := chineseDatePattern.FindAllStringSubmatchIndex(a.text, -1)
	isoMatches := isoDatePattern.FindAllStringIndex(a.text, -1)
	if len(chineseMatches) == 0 || len(isoMatches) == 0 {
		return
	}
	for _, match := range chineseMatches {
		year := a.text[match[2]:match[3]]
		month := a.text[match[4]:match[5]]
		day := a.text[match[6]:match[7]]
		monthNum, errMonth := strconv.Atoi(month)
		dayNum, errDay := strconv.Atoi(day)
		if errMonth != nil || errDay != nil {
			continue
		}
		suggestion := fmt.Sprintf("%s-%02d-%02d", year, monthNum, dayNum)
		start := runeLen(a.text[:match[0]])
		a.add(
			"consistency.date_format",
			start, start+runeLen(a.text[match[0]:match[1]]),
			fmt.Sprintf("全文混用中文日期与短横线日期，建议统一为「%s」。", suggestion),
			suggestion,
			0.84,
		)
	}
}

func countRuneSequence(text, needle []rune) int {
	return len(findRuneSequence(text, needle))
}

func findRuneSequence(text, needle []rune) []int {
	if len(needle) == 0 {
		return nil
	}
	var positions []int
	for i := 0; i+len(needle) <= len(text); i++ {
		if runesEqual(text[i:i+len(needle)], needle) {
			positions = append(positions, i)
			i += len(needle) - 1
		}
	}
	return positions
}

func chineseNumberToInt(s string) (int, bool) {
	digits := map[rune]int{
		'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
		'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	}
	total, current := 0, 0
	for _, r := range s {
		if r == '十' {
			if current == 0 {
				current = 1
			}
			total += current * 10
			current = 0
			continue
		}
		if r == '百' {
			if current == 0 {
				current = 1
			}
			total += current * 100
			current = 0
			continue
		}
		value, ok := digits[r]
		if !ok {
			return 0, false
		}
		current = value
	}
	total += current
	return total, total > 0
}

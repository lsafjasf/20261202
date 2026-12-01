package proofread

import (
	"fmt"
	"regexp"
	"strings"
)

var repeatedLatinWord = regexp.MustCompile(`[A-Za-z]{2,}`)

var legitimateReduplication = map[string]bool{
	"研究研究": true,
	"商量商量": true,
	"休息休息": true,
	"打扫打扫": true,
	"学习学习": true,
	"考虑考虑": true,
	"谢谢谢谢": true,
}

var singleRuneRepeats = map[rune]bool{
	'的': true, '了': true, '是': true, '在': true, '和': true, '与': true,
	'地': true, '得': true, '我': true, '你': true, '他': true, '她': true,
	'它': true, '就': true, '都': true, '也': true, '很': true, '并': true,
	'而': true, '又': true, '还': true, '再': true, '才': true, '把': true,
	'被': true, '给': true, '让': true, '从': true, '向': true, '对': true,
	'为': true, '以': true, '于': true, '及': true, '或': true, '但': true,
	'却': true, '则': true, '所': true,
}

func (a *analysis) checkRepeatedWords() {
	a.checkHanRepeats()
	a.checkLatinRepeats()
}

func (a *analysis) checkHanRepeats() {
	for i := 0; i < len(a.rs); {
		matched := false
		maxLen := 4
		if remaining := (len(a.rs) - i) / 2; remaining < maxLen {
			maxLen = remaining
		}
		for size := maxLen; size >= 1; size-- {
			if size < 1 || i+2*size > len(a.rs) {
				continue
			}
			left := a.rs[i : i+size]
			right := a.rs[i+size : i+2*size]
			if !runesEqual(left, right) || !allHan(left) {
				continue
			}
			word := string(left)
			if size == 1 && !singleRuneRepeats[left[0]] {
				continue
			}
			if legitimateReduplication[word+word] {
				i += 2 * size
				matched = true
				break
			}
			a.add(
				"repeat.adjacent",
				i, i+2*size,
				fmt.Sprintf("「%s」连续出现两次，疑似重复输入。", word),
				word,
				0.94,
			)
			i += 2 * size
			matched = true
			break
		}
		if !matched {
			i++
		}
	}
}

func (a *analysis) checkLatinRepeats() {
	matches := repeatedLatinWord.FindAllStringIndex(a.text, -1)
	for i := 1; i < len(matches); i++ {
		prev := a.text[matches[i-1][0]:matches[i-1][1]]
		curr := a.text[matches[i][0]:matches[i][1]]
		if !strings.EqualFold(prev, curr) {
			continue
		}
		between := a.text[matches[i-1][1]:matches[i][0]]
		if strings.TrimSpace(between) != "" {
			continue
		}
		start := runeLen(a.text[:matches[i-1][0]])
		end := runeLen(a.text[:matches[i][1]])
		a.add(
			"repeat.adjacent",
			start, end,
			fmt.Sprintf("英文单词「%s」连续出现两次。", prev),
			prev,
			0.93,
		)
	}
}

func allHan(rs []rune) bool {
	if len(rs) == 0 {
		return false
	}
	for _, r := range rs {
		if !isHan(r) {
			return false
		}
	}
	return true
}

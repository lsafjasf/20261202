package proofread

import (
	"fmt"
	"strings"
	"unicode"
)

var asciiToFullWidth = map[rune]rune{
	',': '，',
	'.': '。',
	';': '；',
	':': '：',
	'?': '？',
	'!': '！',
}

var chinesePunctuation = "。，、；：！？…（）【】《》「」『』“”‘’"
var terminalPunctuation = "。！？.!?…；;:："
var punctuationSet = "。，、；：！？,.!?;:"

func (a *analysis) checkPunctuation() {
	a.checkASCIIPunctuation()
	a.checkDuplicatePunctuation()
	a.checkSpaceBeforePunctuation()
	a.checkMissingTerminal()
}

func (a *analysis) checkASCIIPunctuation() {
	for i, r := range a.rs {
		full, ok := asciiToFullWidth[r]
		if !ok {
			continue
		}
		prev, prevOK := previousNonSpace(a.rs, i)
		next, nextOK := nextNonSpace(a.rs, i)
		if prevOK && nextOK && unicode.IsDigit(prev) && unicode.IsDigit(next) {
			continue
		}
		if prevOK && nextOK && (unicode.IsLetter(prev) && !isHan(prev)) && (unicode.IsLetter(next) && !isHan(next)) {
			continue
		}
		if !(prevOK && isHan(prev)) && !(nextOK && isHan(next)) {
			continue
		}
		a.add(
			"punct.ascii",
			i, i+1,
			fmt.Sprintf("中文语境中使用半角「%c」，建议改为全角「%c」。", r, full),
			string(full),
			0.95,
		)
	}
}

func (a *analysis) checkDuplicatePunctuation() {
	for i := 1; i < len(a.rs); i++ {
		if !strings.ContainsRune(punctuationSet, a.rs[i]) {
			continue
		}
		if a.rs[i] != a.rs[i-1] {
			continue
		}
		full := a.rs[i-1]
		if mapped, ok := asciiToFullWidth[full]; ok {
			full = mapped
		}
		start := i - 1
		for start > 0 {
			prev, ok := previousNonSpace(a.rs, start)
			if !ok || !strings.ContainsRune(punctuationSet, prev) {
				break
			}
			if prev != a.rs[start] {
				break
			}
			start--
		}
		a.add(
			"punct.duplicate",
			start, i+1,
			"检测到连续重复标点，保留一个即可。",
			string(full),
			0.98,
		)
		i++
	}
}

func (a *analysis) checkSpaceBeforePunctuation() {
	for i, r := range a.rs {
		if i == 0 || !strings.ContainsRune(chinesePunctuation, r) {
			continue
		}
		if a.rs[i-1] != ' ' && a.rs[i-1] != '\t' && a.rs[i-1] != '\u3000' {
			continue
		}
		start := i - 1
		for start > 0 && (a.rs[start-1] == ' ' || a.rs[start-1] == '\t' || a.rs[start-1] == '\u3000') {
			start--
		}
		a.add(
			"punct.space",
			start, i,
			"中文标点前不应保留空格。",
			"",
			0.91,
		)
	}
}

func (a *analysis) checkMissingTerminal() {
	for _, sentence := range a.sentences {
		if runeLen(sentence.Text) < 8 || !containsHan(sentence.Text) {
			continue
		}
		last := lastContentRune(a.rs[sentence.Start:sentence.End])
		if last < 0 {
			continue
		}
		r := a.rs[sentence.Start+last]
		if strings.ContainsRune(terminalPunctuation, r) {
			continue
		}
		pos := sentence.End
		a.add(
			"punct.missing_terminal",
			pos, pos,
			"句子结尾缺少终止标点，建议补充句号。",
			"。",
			0.88,
		)
	}
}

func previousNonSpace(rs []rune, from int) (rune, bool) {
	for i := from - 1; i >= 0; i-- {
		if !unicode.IsSpace(rs[i]) {
			return rs[i], true
		}
	}
	return 0, false
}

func nextNonSpace(rs []rune, from int) (rune, bool) {
	for i := from + 1; i < len(rs); i++ {
		if !unicode.IsSpace(rs[i]) {
			return rs[i], true
		}
	}
	return 0, false
}

func lastContentRune(rs []rune) int {
	for i := len(rs) - 1; i >= 0; i-- {
		r := rs[i]
		if unicode.IsSpace(r) {
			continue
		}
		if strings.ContainsRune("”’」』）)", r) {
			continue
		}
		return i
	}
	return -1
}

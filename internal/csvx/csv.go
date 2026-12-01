// Package csvx wraps encoding/csv with tolerant parsing, delimiter
// sniffing and lightweight field-type inference.
package csvx

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"csvquality/internal/model"
)

// Table is a parsed CSV file: Header plus raw string records.
type Table struct {
	Header    []string
	Records   [][]string
	Lines     []int
	Delimiter rune
}

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phoneRe = regexp.MustCompile(`^1[3-9]\d{9}$`)
	dateLay = []string{"2006-01-02", "2006/01/02", "2006.01.02"}
)

// Parse reads a CSV document. It strips a UTF-8 BOM, sniffs the delimiter
// from the first non-empty line and tolerates ragged rows by padding.
func Parse(r io.Reader) (*Table, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("CSV 文件为空")
	}

	delim := sniffDelimiter(raw)
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.Comma = delim
	reader.Comment = '#'
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	var records [][]string
	var lines []int
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			line := 0
			if errors.As(err, &pe) {
				line = pe.Line
			}
			return nil, fmt.Errorf("CSV 解析失败（第 %d 行附近）: %w", line, err)
		}
		if len(rec) > 0 {
			if ln, _ := reader.FieldPos(0); ln > 0 {
				lines = append(lines, ln)
			} else {
				lines = append(lines, len(lines)+2)
			}
		}
		records = append(records, rec)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("CSV 没有任何数据行")
	}

	header := normalizeHeader(records[0])
	width := len(header)
	if width == 0 {
		return nil, fmt.Errorf("CSV 表头为空")
	}

	rows := records[1:]
	out := &Table{Header: header, Delimiter: delim}
	for i, rec := range rows {
		if isBlankRecord(rec) {
			continue
		}
		cells := make([]string, width)
		copy(cells, rec)
		if len(rec) < width {
			for j := len(rec); j < width; j++ {
				cells[j] = ""
			}
		}
		out.Records = append(out.Records, cells)
		if i+1 < len(lines) {
			out.Lines = append(out.Lines, lines[i+1])
		} else {
			out.Lines = append(out.Lines, i+2)
		}
	}
	if len(out.Records) == 0 {
		return nil, fmt.Errorf("CSV 只有表头，没有数据行")
	}
	return out, nil
}

func sniffDelimiter(raw []byte) rune {
	firstLine := raw
	if idx := bytes.IndexByte(raw, '\n'); idx >= 0 {
		firstLine = raw[:idx]
	}
	candidates := []rune{',', ';', '\t', '|'}
	best := ','
	bestCount := 0
	for _, c := range candidates {
		count := bytes.Count(firstLine, []byte(string(c)))
		if count > bestCount {
			bestCount = count
			best = c
		}
	}
	return best
}

func normalizeHeader(h []string) []string {
	out := make([]string, len(h))
	seen := map[string]int{}
	for i, name := range h {
		name = strings.TrimSpace(name)
		if name == "" {
			name = fmt.Sprintf("列%d", i+1)
		}
		if n, ok := seen[name]; ok {
			seen[name] = n + 1
			name = fmt.Sprintf("%s_%d", name, n+1)
		} else {
			seen[name] = 1
		}
		out[i] = name
	}
	return out
}

func isBlankRecord(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// InferType guesses the stable field type from a column's raw values.
// Empty and missing-token cells are ignored.
func InferType(values []string, missingTokens []string) string {
	tokens := missingTokenSet(missingTokens)
	nonEmpty := 0
	email, phone, date, integer, number, boolean := 0, 0, 0, 0, 0, 0
	for _, v := range values {
		t := strings.TrimSpace(v)
		if t == "" || tokens[strings.ToLower(t)] {
			continue
		}
		nonEmpty++
		if emailRe.MatchString(t) {
			email++
		}
		if phoneRe.MatchString(t) {
			phone++
		}
		if isDate(t) {
			date++
		}
		if _, err := strconv.Atoi(t); err == nil {
			integer++
		}
		if _, err := strconv.ParseFloat(t, 64); err == nil {
			number++
		}
		if isBoolean(t) {
			boolean++
		}
	}
	if nonEmpty == 0 {
		return model.TypeString
	}
	ratio := func(n int) bool { return n*100 >= nonEmpty*80 }
	switch {
	case ratio(email):
		return model.TypeEmail
	case ratio(phone):
		return model.TypePhone
	case ratio(date):
		return model.TypeDate
	case ratio(integer):
		return model.TypeInteger
	case ratio(number):
		return model.TypeNumber
	case ratio(boolean):
		return model.TypeBoolean
	default:
		return model.TypeString
	}
}

func isDate(v string) bool {
	for _, layout := range dateLay {
		if _, err := time.Parse(layout, v); err == nil {
			return true
		}
	}
	return false
}

func isBoolean(v string) bool {
	switch strings.ToLower(v) {
	case "true", "false", "yes", "no", "y", "n", "是", "否", "真", "假", "1", "0":
		return true
	}
	return false
}

func missingTokenSet(tokens []string) map[string]bool {
	set := map[string]bool{}
	for _, t := range tokens {
		t = strings.TrimSpace(t)
		if t != "" {
			set[strings.ToLower(t)] = true
		}
	}
	return set
}

// IsMissing reports whether a raw cell counts as a missing value.
func IsMissing(value string, tokens []string) bool {
	t := strings.TrimSpace(value)
	if t == "" {
		return true
	}
	return missingTokenSet(tokens)[strings.ToLower(t)]
}

// ValidateFormat checks a cell against a format spec. Empty cells are
// considered valid here (the missing checker owns emptiness).
func ValidateFormat(value, formatType, pattern, dateLayout string) (string, bool) {
	t := strings.TrimSpace(value)
	if t == "" {
		return "", true
	}
	switch formatType {
	case model.TypeEmail:
		if emailRe.MatchString(t) {
			return "", true
		}
		return "应为合法邮箱，例如 name@example.com", false
	case model.TypePhone:
		if phoneRe.MatchString(t) {
			return "", true
		}
		return "应为 11 位中国大陆手机号，例如 13800138000", false
	case model.TypeDate:
		layout := dateLayout
		if layout == "" {
			layout = "2006-01-02"
		}
		if _, err := time.Parse(layout, t); err == nil {
			return "", true
		}
		return "日期格式应为 " + layout + "，例如 2026-01-05", false
	case model.TypeInteger:
		if _, err := strconv.Atoi(t); err == nil {
			return "", true
		}
		return "应为整数，例如 32", false
	case model.TypeNumber:
		if _, err := strconv.ParseFloat(t, 64); err == nil {
			return "", true
		}
		return "应为数值，例如 1280.50（不要包含货币符号或千分位逗号）", false
	case model.TypeBoolean:
		if isBoolean(t) {
			return "", true
		}
		return "应为布尔值（true/false、是/否、1/0）", false
	case "regex":
		if pattern == "" {
			return "未配置正则表达式", false
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "规则正则无效: " + err.Error(), false
		}
		if re.MatchString(t) {
			return "", true
		}
		return "应匹配正则 /" + pattern + "/", false
	default:
		return "未知格式类型: " + formatType, false
	}
}

// CompilePattern validates a regex pattern used by format rules.
func CompilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(pattern)
}

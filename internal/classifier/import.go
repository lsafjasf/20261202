package classifier

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// RawRecord is one parsed CSV row before classification.
type RawRecord struct {
	Merchant string
	Desc     string
	Amount   float64
	Currency string
	Date     string
	Line     int
}

// headerAliases maps accepted column headers (lower-cased) to canonical names.
var headerAliases = map[string]string{
	"merchant": "merchant", "商户": "merchant", "商户名称": "merchant", "vendor": "merchant",
	"desc": "desc", "description": "desc", "描述": "desc", "摘要": "desc", "备注": "desc",
	"amount": "amount", "金额": "amount", "费用金额": "amount",
	"currency": "currency", "币种": "currency", "货币": "currency",
	"date": "date", "日期": "date", "交易日期": "date",
}

// ParseCSV accepts a header row in Chinese or English and returns records.
func ParseCSV(r io.Reader) ([]RawRecord, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("解析 CSV 失败: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("CSV 至少需要表头和一行数据")
	}

	idx := map[string]int{}
	for i, h := range rows[0] {
		if name, ok := headerAliases[strings.ToLower(strings.TrimSpace(h))]; ok {
			if _, taken := idx[name]; !taken {
				idx[name] = i
			}
		}
	}
	if _, ok := idx["merchant"]; !ok {
		return nil, fmt.Errorf("CSV 缺少商户列（merchant/商户）")
	}
	if _, ok := idx["amount"]; !ok {
		return nil, fmt.Errorf("CSV 缺少金额列（amount/金额）")
	}

	var out []RawRecord
	for line, cols := range rows[1:] {
		if isEmpty(cols) {
			continue
		}
		amount, err := strconv.ParseFloat(strings.TrimSpace(get(cols, idx, "amount")), 64)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行金额无法解析: %w", line+2, err)
		}
		rec := RawRecord{
			Merchant: strings.TrimSpace(get(cols, idx, "merchant")),
			Desc:     strings.TrimSpace(get(cols, idx, "desc")),
			Amount:   amount,
			Currency: defaultStr(strings.TrimSpace(get(cols, idx, "currency")), "CNY"),
			Date:     strings.TrimSpace(get(cols, idx, "date")),
			Line:     line + 2,
		}
		out = append(out, rec)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("CSV 没有有效数据行")
	}
	return out, nil
}

// InputHash hashes the canonical input so confirmed evidence can detect tampering.
func InputHash(merchant, desc string, amount float64, currency, date string) string {
	canonical := strings.Join([]string{
		strings.TrimSpace(merchant),
		strings.TrimSpace(desc),
		strconv.FormatFloat(amount, 'f', 2, 64),
		strings.TrimSpace(currency),
		strings.TrimSpace(date),
	}, "|")
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func get(cols []string, idx map[string]int, key string) string {
	if i, ok := idx[key]; ok && i < len(cols) {
		return cols[i]
	}
	return ""
}

func defaultStr(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func isEmpty(cols []string) bool {
	for _, c := range cols {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

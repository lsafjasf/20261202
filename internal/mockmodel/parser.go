// Package mockmodel is a deterministic local stand-in for an invoice
// extraction model. It parses semi-structured invoice text without any
// network access, so the system stays fully local and reproducible.
package mockmodel

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type ParsedInvoice struct {
	Merchant    string
	Amount      float64
	Currency    string
	InvoiceDate string
	InvoiceNo   string
}

var (
	dateRe = regexp.MustCompile(`\d{4}[-/年]\d{1,2}[-/月]\d{1,2}日?`)
	noRe   = regexp.MustCompile(`(?i)(?:invoice\s*no|invoice\s*number|no|号码|编号|发票号)[::]?\s*([A-Za-z0-9\-]+)`)
	amtRe  = regexp.MustCompile(`-?\d{1,3}(?:,\d{3})+(?:\.\d+)?|-?\d+(?:\.\d+)?`)
)

var keyMap = map[string]string{
	"商户": "merchant", "商家": "merchant", "供应商": "merchant", "merchant": "merchant", "vendor": "merchant", "supplier": "merchant",
	"金额": "amount", "价税合计": "amount", "合计金额": "amount", "amount": "amount", "total": "amount",
	"日期": "date", "开票日期": "date", "发票日期": "date", "date": "date",
	"发票号": "invoiceNo", "发票号码": "invoiceNo", "发票编号": "invoiceNo", "invoice no": "invoiceNo", "invoice number": "invoiceNo",
	"币种": "currency", "货币": "currency", "currency": "currency",
}

// Parse extracts invoice fields from free text. A non-nil error describes the
// first missing or malformed required field; partial results are still set.
func Parse(text string) (ParsedInvoice, error) {
	var out ParsedInvoice
	var problems []string

	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		key, val, ok := splitKV(line)
		if !ok {
			continue
		}
		field := keyMap[strings.ToLower(strings.TrimSpace(key))]
		switch field {
		case "merchant":
			out.Merchant = val
		case "amount":
			if amt, cur, err := parseAmount(val); err == nil {
				out.Amount = amt
				if cur != "" {
					out.Currency = cur
				}
			}
		case "date":
			out.InvoiceDate = normalizeDate(val)
		case "invoiceNo":
			out.InvoiceNo = val
		case "currency":
			out.Currency = val
		}
	}

	if out.InvoiceDate == "" {
		if m := dateRe.FindString(text); m != "" {
			out.InvoiceDate = normalizeDate(m)
		}
	}
	if out.InvoiceNo == "" {
		if m := noRe.FindStringSubmatch(text); len(m) > 1 {
			out.InvoiceNo = m[1]
		}
	}
	if out.Currency == "" {
		out.Currency = "CNY"
	}

	if strings.TrimSpace(out.Merchant) == "" {
		problems = append(problems, "缺少商户名称")
	}
	if out.Amount == 0 && !strings.Contains(text, "金额") && !strings.Contains(strings.ToLower(text), "amount") {
		problems = append(problems, "缺少金额")
	} else if out.Amount == 0 {
		problems = append(problems, "金额无法解析")
	}
	if out.InvoiceDate == "" {
		problems = append(problems, "缺少或无法识别开票日期")
	}
	if len(problems) > 0 {
		return out, fmt.Errorf("mock 模型解析失败: %s", strings.Join(problems, "；"))
	}
	return out, nil
}

func splitKV(line string) (string, string, bool) {
	for _, sep := range []string{"：", ":", "="} {
		if i := strings.Index(line, sep); i > 0 {
			return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+len(sep):]), true
		}
	}
	return "", "", false
}

func parseAmount(s string) (float64, string, error) {
	cur := ""
	upper := strings.ToUpper(s)
	switch {
	case strings.Contains(upper, "CNY") || strings.Contains(s, "￥") || strings.Contains(s, "¥") || strings.Contains(s, "元"):
		cur = "CNY"
	case strings.Contains(upper, "USD") || strings.Contains(s, "$"):
		cur = "USD"
	case strings.Contains(upper, "EUR") || strings.Contains(s, "€"):
		cur = "EUR"
	}
	m := amtRe.FindString(s)
	if m == "" {
		return 0, cur, fmt.Errorf("no amount in %q", s)
	}
	amt, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	if err != nil {
		return 0, cur, err
	}
	return amt, cur, nil
}

func normalizeDate(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("年", "-", "月", "-", "日", "", "/", "-").Replace(s)
	parts := strings.Split(s, "-")
	if len(parts) != 3 {
		return ""
	}
	y, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	d, err3 := strconv.Atoi(strings.TrimSpace(parts[2]))
	if err1 != nil || err2 != nil || err3 != nil {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}

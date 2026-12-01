package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

var fullyMaskedFragments = []string{
	"password", "passwd", "secret", "token", "apikey", "authorization",
	"cookie", "credential", "privatekey", "sessionid",
}

var partiallyMaskedFragments = []string{"email", "mail", "phone", "mobile", "iban"}

func normalizeKey(key string) string {
	replacer := strings.NewReplacer("_", "", "-", "", ".", "", " ", "")
	return strings.ToLower(replacer.Replace(key))
}

func maskParams(params map[string]any) (map[string]any, []string) {
	masked := make(map[string]any, len(params))
	fields := make([]string, 0)
	for key, value := range params {
		maskedValue, changed := maskValue(key, key, value)
		masked[key] = maskedValue
		if changed {
			fields = append(fields, key)
		}
	}
	sort.Strings(fields)
	return masked, fields
}

func maskValue(key, path string, value any) (any, bool) {
	normalized := normalizeKey(key)
	if isFullySensitiveField(normalized) {
		return "••••••（已脱敏）", true
	}
	if containsSensitiveFragment(normalized, partiallyMaskedFragments) || isCardField(normalized) {
		if text, ok := value.(string); ok {
			return maskPartial(normalized, text), true
		}
		return "••••（已脱敏）", true
	}

	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		changed := false
		for childKey, childValue := range typed {
			maskedValue, childChanged := maskValue(childKey, path+"."+childKey, childValue)
			result[childKey] = maskedValue
			changed = changed || childChanged
		}
		return result, changed
	case []any:
		result := make([]any, len(typed))
		changed := false
		for i, item := range typed {
			maskedValue, childChanged := maskValue(key, fmt.Sprintf("%s[%d]", path, i), item)
			result[i] = maskedValue
			changed = changed || childChanged
		}
		return result, changed
	default:
		if text, ok := value.(string); ok && looksLikeEmail(text) {
			return maskPartial("email", text), true
		}
		return value, false
	}
}

func isFullySensitiveField(normalized string) bool {
	if strings.Contains(normalized, "token") {
		for _, safe := range []string{"maxtoken", "tokenlimit", "tokenbudget", "tokenusage", "tokencount", "tokens"} {
			if strings.Contains(normalized, safe) {
				return false
			}
		}
	}
	return containsSensitiveFragment(normalized, fullyMaskedFragments)
}

func containsSensitiveFragment(normalized string, fragments []string) bool {
	for _, fragment := range fragments {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}

func looksLikeEmail(value string) bool {
	if len(value) < 5 || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	at := strings.LastIndexByte(value, '@')
	if at <= 0 || at == len(value)-1 || strings.Count(value, "@") != 1 {
		return false
	}
	domain := value[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(value, "http")
}

func isCardField(normalized string) bool {
	return normalized == "card" ||
		(strings.Contains(normalized, "card") && strings.Contains(normalized, "last"))
}

func maskPartial(kind, value string) string {
	if value == "" {
		return value
	}
	if strings.Contains(kind, "email") || strings.Contains(kind, "mail") {
		parts := strings.SplitN(value, "@", 2)
		head := "•"
		if len(parts[0]) > 0 {
			head = string([]rune(parts[0])[0])
		}
		if len(parts) == 2 {
			return head + "***@" + parts[1]
		}
		return head + "***"
	}
	if strings.Contains(kind, "phone") || strings.Contains(kind, "mobile") {
		runes := []rune(value)
		if len(runes) <= 6 {
			return "••••••"
		}
		return string(runes[:3]) + "****" + string(runes[len(runes)-3:])
	}
	if isCardField(kind) || kind == "iban" {
		runes := []rune(value)
		if len(runes) <= 4 {
			return "••••"
		}
		return "•••• " + string(runes[len(runes)-4:])
	}
	return "••••"
}

func summarizeParams(params map[string]any) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, 4)
	for _, key := range keys {
		if len(parts) == 4 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, key+"="+summarizeValue(params[key]))
	}
	return strings.Join(parts, " · ")
}

func summarizeValue(value any) string {
	switch typed := value.(type) {
	case string:
		runes := []rune(typed)
		if len(runes) > 26 {
			return strconv.Quote(string(runes[:26]) + "…")
		}
		return strconv.Quote(typed)
	case []any:
		return fmt.Sprintf("%d 项", len(typed))
	case map[string]any:
		return fmt.Sprintf("{%d 字段}", len(typed))
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case nil:
		return "null"
	default:
		return fmt.Sprint(typed)
	}
}

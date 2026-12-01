package catalog

import (
	"encoding/json"
	"fmt"
	"os"

	"feedbackrewrite/internal/domain"
)

// Load 读取并校验本地目录 JSON。
func Load(path string) (domain.Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return domain.Catalog{}, fmt.Errorf("read catalog: %w", err)
	}
	var cat domain.Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return domain.Catalog{}, fmt.Errorf("decode catalog: %w", err)
	}
	if err := Validate(cat); err != nil {
		return domain.Catalog{}, err
	}
	return cat, nil
}

// Validate 保证目录中三种方式、收件人与模板齐全且标识唯一。
func Validate(cat domain.Catalog) error {
	if cat.Title == "" || cat.Version == "" {
		return fmt.Errorf("catalog 缺少 title/version")
	}
	if len(cat.Styles) != 3 {
		return fmt.Errorf("catalog 必须包含 3 种改写方式，实际 %d", len(cat.Styles))
	}
	wantStyles := map[string]bool{
		domain.StyleFactClear:   false,
		domain.StyleImprovement: false,
		domain.StyleConcise:     false,
	}
	for _, style := range cat.Styles {
		if _, ok := wantStyles[style.Value]; !ok {
			return fmt.Errorf("未知改写方式 %q", style.Value)
		}
		wantStyles[style.Value] = true
		if style.Label == "" || len(style.Rules) == 0 {
			return fmt.Errorf("改写方式 %q 缺少标签或规则", style.Value)
		}
	}
	for value, seen := range wantStyles {
		if !seen {
			return fmt.Errorf("缺少改写方式 %q", value)
		}
	}
	if len(cat.Recipients) == 0 {
		return fmt.Errorf("catalog 缺少收件人")
	}
	recipients := make(map[string]struct{}, len(cat.Recipients))
	for _, r := range cat.Recipients {
		if r.ID == "" || r.Label == "" || r.DefaultSalutation == "" {
			return fmt.Errorf("收件人配置不完整: %+v", r)
		}
		if _, dup := recipients[r.ID]; dup {
			return fmt.Errorf("收件人 id 重复 %q", r.ID)
		}
		recipients[r.ID] = struct{}{}
	}
	if len(cat.Templates) == 0 {
		return fmt.Errorf("catalog 缺少模板")
	}
	templates := make(map[string]struct{}, len(cat.Templates))
	for _, tpl := range cat.Templates {
		if tpl.ID == "" || tpl.Version == "" || tpl.Name == "" || tpl.Opening == "" || tpl.Closing == "" {
			return fmt.Errorf("模板配置不完整: %+v", tpl)
		}
		key := tpl.ID + "@" + tpl.Version
		if _, dup := templates[key]; dup {
			return fmt.Errorf("模板版本重复 %q", key)
		}
		templates[key] = struct{}{}
	}
	return nil
}

// StyleByValue 查找改写方式。
func StyleByValue(cat domain.Catalog, value string) (domain.Style, bool) {
	for _, style := range cat.Styles {
		if style.Value == value {
			return style, true
		}
	}
	return domain.Style{}, false
}

// RecipientByID 查找收件人。
func RecipientByID(cat domain.Catalog, id string) (domain.Recipient, bool) {
	for _, r := range cat.Recipients {
		if r.ID == id {
			return r, true
		}
	}
	return domain.Recipient{}, false
}

// TemplateByIDAndVersion 查找指定模板版本；version 为空时取该模板最新（目录中第一个）版本。
func TemplateByIDAndVersion(cat domain.Catalog, id, version string) (domain.Template, bool) {
	var fallback domain.Template
	var found bool
	for _, tpl := range cat.Templates {
		if tpl.ID != id {
			continue
		}
		if !found {
			fallback = tpl
			found = true
		}
		if version == "" || tpl.Version == version {
			return tpl, true
		}
	}
	return fallback, found
}

// TemplateLabel 返回 “名称 · 版本” 展示文案。
func TemplateLabel(tpl domain.Template) string {
	return tpl.Name + " · " + tpl.Version
}

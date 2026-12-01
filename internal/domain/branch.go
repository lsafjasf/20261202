package domain

import "strings"

// BranchLabel 返回分支的可读标识：收件人（姓名）/ 模板名 版本。
func (b Branch) BranchLabel() string {
	recipient := b.RecipientLabel
	if b.RecipientName != "" {
		recipient += "·" + b.RecipientName
	}
	template := b.TemplateName
	if template == "" {
		template = b.TemplateID
	}
	if b.TemplateVersion != "" {
		template += " " + b.TemplateVersion
	}
	return strings.TrimSpace(recipient + " / " + template)
}

// StyleLabel 返回改写方式的中文标签。
func StyleLabel(value string) string {
	switch value {
	case StyleFactClear:
		return "事实清晰"
	case StyleImprovement:
		return "支持改进"
	case StyleConcise:
		return "简洁直接"
	default:
		return value
	}
}

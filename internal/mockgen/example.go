package mockgen

import (
	"fmt"
	"strings"

	"formhelp/internal/model"
)

// buildExample 生成一个可直接填入控件的合规示例值。
func buildExample(f *model.Field, all []*model.Field) string {
	if len(f.Rules.Options) > 0 {
		return f.Rules.Options[0].Label
	}
	switch f.Type {
	case model.TypeEmail:
		return "zhang.san@example.com"
	case model.TypePhone:
		return "13812345678"
	case model.TypeDate:
		return "2026-03-15"
	case model.TypeNumber:
		return numberExample(f)
	case model.TypeTextarea:
		return textareaExample(f)
	default:
		return textExample(f)
	}
}

func numberExample(f *model.Field) string {
	min, max := f.Rules.Min, f.Rules.Max
	switch {
	case min != nil && max != nil:
		v := (*min + *max) / 2
		if *min >= 0 && *max <= 100000 && v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return formatNum(v)
	case min != nil:
		v := *min
		if v <= 0 {
			v = 1
		}
		return formatNum(v)
	case max != nil:
		v := *max / 2
		if v <= 0 {
			v = 1
		}
		return formatNum(v)
	default:
		return "1"
	}
}

func textExample(f *model.Field) string {
	combined := strings.ToUpper(f.Rules.Pattern + " " + f.Rules.PatternHint + " " + f.Label)
	switch {
	case strings.Contains(combined, "A-HJ") || strings.Contains(f.Rules.PatternHint, "统一社会信用代码") || strings.Contains(f.Label, "信用代码"):
		return "91110108MA01ABC23X"
	case strings.Contains(combined, "1[3-9]") || strings.Contains(f.Label, "手机"):
		return "13812345678"
	case strings.Contains(f.Label, "邮箱") || f.Type == model.TypeEmail:
		return "zhang.san@example.com"
	case strings.Contains(f.Label, "银行账号") || strings.Contains(f.Label, "账号"):
		return "6222021234567890123"
	case strings.Contains(f.Label, "开户银行") || strings.Contains(f.Label, "银行"):
		return "中国工商银行北京中关村支行"
	case strings.Contains(f.Label, "公司") || strings.Contains(f.Label, "企业名称") || strings.Contains(f.Label, "抬头"):
		return "北京星河示例科技有限公司"
	case strings.Contains(f.Label, "姓名") || strings.Contains(f.Label, "联系人"):
		return "张三"
	case strings.Contains(f.Label, "地址"):
		return "北京市海淀区中关村大街 1 号"
	case strings.Contains(f.Label, "邮编") || strings.Contains(f.Label, "邮政编码"):
		return "100080"
	case strings.Contains(f.Label, "备注"):
		return "示例备注内容"
	}
	if f.Rules.MaxLength > 0 && f.Rules.MaxLength <= 12 {
		return "示例内容"
	}
	return "示例文本，请替换为真实信息"
}

func textareaExample(f *model.Field) string {
	if strings.Contains(f.Label, "备注") || strings.Contains(f.Purpose, "备注") {
		return "如有特殊情况请在此说明，例如：希望工作日上午联系。"
	}
	return "这是一段示例说明，用于演示帮助文案中的示例格式，请替换为真实内容。"
}

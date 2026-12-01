package engine

import (
	"fmt"
	"regexp"
	"strings"

	"formhelp/internal/model"
)

var conditionOps = map[string]bool{
	"eq": true, "neq": true, "in": true, "nonempty": true, "empty": true, "gte": true, "lte": true,
}

var crossTypes = map[string]bool{"gte": true, "lte": true, "eq": true, "neq": true}

// ValidateRules 校验规则自身一致性以及对其他字段的引用。
func ValidateRules(r model.Rules, fields []*model.Field) error {
	if r.MinLength < 0 || r.MaxLength < 0 {
		return fmt.Errorf("长度限制不能为负数")
	}
	if r.MinLength > 0 && r.MaxLength > 0 && r.MinLength > r.MaxLength {
		return fmt.Errorf("最小长度 %d 大于最大长度 %d", r.MinLength, r.MaxLength)
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return fmt.Errorf("数值下限 %s 大于上限 %s", formatFloat(*r.Min), formatFloat(*r.Max))
	}
	if r.Pattern != "" {
		if _, err := regexp.Compile(r.Pattern); err != nil {
			return fmt.Errorf("正则表达式无效：%w", err)
		}
	}
	known := map[string]bool{}
	for _, f := range fields {
		known[f.ID] = true
	}
	optValues := map[string]bool{}
	for i, o := range r.Options {
		if strings.TrimSpace(o.Value) == "" {
			return fmt.Errorf("第 %d 个选项的值不能为空", i+1)
		}
		if strings.TrimSpace(o.Label) == "" {
			return fmt.Errorf("第 %d 个选项的文案不能为空", i+1)
		}
		if optValues[o.Value] {
			return fmt.Errorf("选项值重复：%s", o.Value)
		}
		optValues[o.Value] = true
	}
	if v := r.VisibleWhen; v != nil {
		if len(v.Conditions) == 0 {
			return fmt.Errorf("条件显示至少需要一条条件")
		}
		if v.Mode == "" {
			v.Mode = "all"
		}
		if v.Mode != "all" && v.Mode != "any" {
			return fmt.Errorf("条件组合方式只能是 all 或 any")
		}
		for i, c := range v.Conditions {
			if !known[c.Field] {
				return fmt.Errorf("第 %d 条显示条件引用了不存在的字段：%s", i+1, c.Field)
			}
			if !conditionOps[c.Op] {
				return fmt.Errorf("第 %d 条条件的操作符无效：%s", i+1, c.Op)
			}
			if c.Op != "nonempty" && c.Op != "empty" && strings.TrimSpace(c.Value) == "" {
				return fmt.Errorf("第 %d 条条件缺少比较值", i+1)
			}
		}
	}
	if c := r.Cross; c != nil {
		if c.Field == "" {
			return fmt.Errorf("跨字段校验必须指定关联字段")
		}
		if !known[c.Field] {
			return fmt.Errorf("跨字段校验引用了不存在的字段：%s", c.Field)
		}
		if !crossTypes[c.Type] {
			return fmt.Errorf("跨字段比较类型无效：%s", c.Type)
		}
	}
	for _, dep := range r.DependsOn {
		if !known[dep] {
			return fmt.Errorf("显式依赖引用了不存在的字段：%s", dep)
		}
	}
	return nil
}

// SummarizeRules 生成规则变更的中文摘要条目。
func SummarizeRules(old, next model.Rules) []string {
	var out []string
	if old.Required != next.Required {
		if next.Required {
			out = append(out, "必填：否 → 是")
		} else {
			out = append(out, "必填：是 → 否")
		}
	}
	if old.MinLength != next.MinLength {
		out = append(out, fmt.Sprintf("最小长度：%d → %d", old.MinLength, next.MinLength))
	}
	if old.MaxLength != next.MaxLength {
		out = append(out, fmt.Sprintf("最大长度：%d → %d", old.MaxLength, next.MaxLength))
	}
	if old.Pattern != next.Pattern {
		out = append(out, "格式正则已修改")
	}
	if old.PatternHint != next.PatternHint {
		out = append(out, "格式说明已修改")
	}
	if !floatPtrEqual(old.Min, next.Min) {
		out = append(out, fmt.Sprintf("数值下限：%s → %s", floatPtrText(old.Min), floatPtrText(next.Min)))
	}
	if !floatPtrEqual(old.Max, next.Max) {
		out = append(out, fmt.Sprintf("数值上限：%s → %s", floatPtrText(old.Max), floatPtrText(next.Max)))
	}
	if !optionsEqual(old.Options, next.Options) {
		out = append(out, summarizeOptions(old.Options, next.Options))
	}
	if !visibilityEqual(old.VisibleWhen, next.VisibleWhen) {
		out = append(out, "条件显示规则已修改")
	}
	if !crossEqual(old.Cross, next.Cross) {
		out = append(out, "跨字段校验已修改")
	}
	if !stringSliceEqual(old.DependsOn, next.DependsOn) {
		out = append(out, "显式依赖已修改")
	}
	if len(out) == 0 {
		out = append(out, "规则内容未变化（仍触发一次重算检查）")
	}
	return out
}

func summarizeOptions(old, next []model.Option) string {
	oldVals := map[string]model.Option{}
	for _, o := range old {
		oldVals[o.Value] = o
	}
	newVals := map[string]model.Option{}
	for _, o := range next {
		newVals[o.Value] = o
	}
	var parts []string
	for _, o := range next {
		if prev, ok := oldVals[o.Value]; !ok {
			parts = append(parts, "新增选项「"+o.Label+"」")
		} else if prev.Label != o.Label {
			parts = append(parts, "选项更名「"+prev.Label+"」→「"+o.Label+"」")
		}
	}
	for _, o := range old {
		if _, ok := newVals[o.Value]; !ok {
			parts = append(parts, "移除选项「"+o.Label+"」")
		}
	}
	if len(parts) == 0 {
		return "选项顺序或配置已调整"
	}
	return "选项变更：" + strings.Join(parts, "；")
}

func floatPtrEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func floatPtrText(v *float64) string {
	if v == nil {
		return "无"
	}
	return formatFloat(*v)
}

func formatFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}

func optionsEqual(a, b []model.Option) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func visibilityEqual(a, b *model.Visibility) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Mode != b.Mode || len(a.Conditions) != len(b.Conditions) {
		return false
	}
	for i := range a.Conditions {
		if a.Conditions[i] != b.Conditions[i] {
			return false
		}
	}
	return true
}

func crossEqual(a, b *model.CrossCheck) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

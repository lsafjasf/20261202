package engine

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"formhelp/internal/mockgen"
	"formhelp/internal/model"
	"formhelp/internal/store"
)

// FieldInput 是新建/编辑字段时用户提交的元数据。
type FieldInput struct {
	Label        string      `json:"label"`
	Purpose      string      `json:"purpose"`
	CommonErrors string      `json:"commonErrors"`
	Type         FieldTypeIn `json:"type"`
	Placeholder  string      `json:"placeholder"`
	Rules        model.Rules `json:"rules"`
}

// FieldTypeIn 允许空类型（默认 text）。
type FieldTypeIn string

func (t FieldTypeIn) Normalize() model.FieldType {
	switch model.FieldType(t) {
	case model.TypeTextarea, model.TypeEmail, model.TypePhone, model.TypeNumber,
		model.TypeDate, model.TypeSelect, model.TypeRadio:
		return model.FieldType(t)
	default:
		return model.TypeText
	}
}

// ErrFieldNotFound 表示目标字段不存在。
var ErrFieldNotFound = errors.New("字段不存在")

func findField(st *model.State, id string) *model.Field {
	for _, f := range st.Fields {
		if f.ID == id {
			return f
		}
	}
	return nil
}

// FindField 导出按 ID 查找字段。
func FindField(st *model.State, id string) *model.Field { return findField(st, id) }

// CreateField 新增字段并校验规则。
func CreateField(st *model.State, in FieldInput, now time.Time) (*model.Field, error) {
	label := strings.TrimSpace(in.Label)
	if label == "" {
		return nil, fmt.Errorf("字段名不能为空")
	}
	for _, f := range st.Fields {
		if f.Label == label {
			return nil, fmt.Errorf("已存在同名字段：%s", label)
		}
	}
	if err := ValidateRules(in.Rules, st.Fields); err != nil {
		return nil, err
	}
	maxOrder := 0
	for _, f := range st.Fields {
		if f.Order > maxOrder {
			maxOrder = f.Order
		}
	}
	f := &model.Field{
		ID:           store.NewID(st, "f"),
		Label:        label,
		Purpose:      strings.TrimSpace(in.Purpose),
		CommonErrors: strings.TrimSpace(in.CommonErrors),
		Type:         in.Type.Normalize(),
		Placeholder:  strings.TrimSpace(in.Placeholder),
		Order:        maxOrder + 1,
		Rules:        in.Rules,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	st.Fields = append(st.Fields, f)
	store.AddEvent(st, "field-created", f.ID, fmt.Sprintf("新增字段「%s」", f.Label),
		map[string]any{"type": f.Type})
	return f, nil
}

// UpdateFieldMeta 更新字段名/用途/常见错误/类型。
func UpdateFieldMeta(st *model.State, id string, in FieldInput, now time.Time) (*model.Field, error) {
	f := findField(st, id)
	if f == nil {
		return nil, ErrFieldNotFound
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		return nil, fmt.Errorf("字段名不能为空")
	}
	for _, other := range st.Fields {
		if other.ID != id && other.Label == label {
			return nil, fmt.Errorf("已存在同名字段：%s", label)
		}
	}
	f.Label = label
	f.Purpose = strings.TrimSpace(in.Purpose)
	f.CommonErrors = strings.TrimSpace(in.CommonErrors)
	f.Type = in.Type.Normalize()
	f.Placeholder = strings.TrimSpace(in.Placeholder)
	f.UpdatedAt = now
	store.AddEvent(st, "field-meta-updated", f.ID, fmt.Sprintf("更新字段「%s」的名称/用途/常见错误", f.Label), nil)
	return f, nil
}

// UpdateRules 保存新规则，归档旧规则并返回变更摘要与影响报告。
func UpdateRules(st *model.State, id string, next model.Rules, now time.Time) ([]string, model.ImpactReport, error) {
	f := findField(st, id)
	if f == nil {
		return nil, model.ImpactReport{}, ErrFieldNotFound
	}
	if err := ValidateRules(next, st.Fields); err != nil {
		return nil, model.ImpactReport{}, err
	}
	summary := SummarizeRules(f.Rules, next)
	f.RuleHistory = append(f.RuleHistory, model.RuleRevision{At: now, Summary: strings.Join(summary, "；"), Rules: f.Rules})
	if len(f.RuleHistory) > 20 {
		f.RuleHistory = f.RuleHistory[len(f.RuleHistory)-20:]
	}
	f.Rules = next
	f.UpdatedAt = now
	store.AddEvent(st, "rules-updated", f.ID,
		fmt.Sprintf("字段「%s」规则变更：%s", f.Label, strings.Join(summary, "；")),
		map[string]any{"summary": summary})
	report, err := Analyze(st, id)
	if err != nil {
		return summary, model.ImpactReport{}, err
	}
	return summary, report, nil
}

// GenerateFor 为单个字段运行 Mock 生成，更新提案并返回模型调用记录。
func GenerateFor(st *model.State, f *model.Field, gen *mockgen.Generator) model.ModelCall {
	p := gen.Generate(f, st.Fields)
	f.Proposal = &p
	f.UpdatedAt = p.GeneratedAt
	call := gen.CallRecord(f, p, 0)
	call.ID = store.NewID(st, "m")
	store.AddEvent(st, "copy-generated", f.ID,
		fmt.Sprintf("Mock 模型为「%s」生成帮助文案与示例（%d tokens）", f.Label, p.Tokens),
		map[string]any{"model": p.Model, "tokens": p.Tokens})
	return call
}

// Bootstrap 首次播种时为全部字段生成初稿；没有生效文案的字段直接采用 Mock 版。
func Bootstrap(st *model.State, gen *mockgen.Generator) []model.ModelCall {
	var calls []model.ModelCall
	now := time.Now()
	for _, f := range st.Fields {
		p := gen.Generate(f, st.Fields)
		f.Proposal = &p
		call := gen.CallRecord(f, p, 0)
		call.ID = store.NewID(st, "m")
		calls = append(calls, call)
		if f.Applied == nil {
			f.Applied = &model.Copy{
				Help: p.Help, Example: p.Example, Marks: append([]model.Mark{}, p.Marks...),
				Origin: "mock", Revision: 1, UpdatedAt: now,
			}
		}
	}
	store.AddEvent(st, "workspace-seeded", "",
		fmt.Sprintf("初始化示例表单工作区（%d 个字段，Mock 模型已生成首版文案）", len(st.Fields)),
		map[string]any{"fields": len(st.Fields)})
	return calls
}

// Recompute 沿依赖链批量重算 changedID 影响到的全部文案。
// Mock 来源的生效文案自动更新；人工版本原样保留并生成逐字段冲突。
func Recompute(st *model.State, changedID string, gen *mockgen.Generator) (model.RecomputeResult, []model.ModelCall, error) {
	report, err := Analyze(st, changedID)
	if err != nil {
		return model.RecomputeResult{}, nil, err
	}
	now := time.Now()
	nodeByID := map[string]model.AffectedNode{}
	for _, n := range report.Affected {
		nodeByID[n.FieldID] = n
	}
	result := model.RecomputeResult{
		ChangedFieldID: changedID,
		Total:          len(report.Affected),
		Regenerated:    []string{},
		AutoUpdated:    []string{},
		Conflicts:      []string{},
		Unchanged:      []string{},
	}
	var calls []model.ModelCall

	for _, node := range report.Affected {
		f := findField(st, node.FieldID)
		if f == nil {
			continue
		}
		p := gen.Generate(f, st.Fields)
		f.Proposal = &p
		call := gen.CallRecord(f, p, 0)
		call.ID = store.NewID(st, "m")
		calls = append(calls, call)
		result.Regenerated = append(result.Regenerated, f.ID)

		switch {
		case f.Applied == nil:
			result.Unchanged = append(result.Unchanged, f.ID)
		case f.Applied.Origin == "mock":
			if f.Applied.Help == p.Help && f.Applied.Example == p.Example {
				result.Unchanged = append(result.Unchanged, f.ID)
				continue
			}
			archiveApplied(f, "规则变更批量重算：旧的 Mock 文案已归档")
			rev := f.Applied.Revision + 1
			f.Applied = &model.Copy{
				Help: p.Help, Example: p.Example, Marks: append([]model.Mark{}, p.Marks...),
				Origin: "mock", Revision: rev, UpdatedAt: now,
			}
			result.AutoUpdated = append(result.AutoUpdated, f.ID)
			store.AddEvent(st, "copy-auto-updated", f.ID,
				fmt.Sprintf("「%s」的 Mock 文案随规则变更沿依赖链自动重算并更新到 r%d", f.Label, rev),
				map[string]any{"chain": node.Path, "depth": node.Depth})
		default:
			reasons := DetectConflictReasons(st, f, node, changedID, report.ChangedLabel)
			conflict := model.Conflict{
				ID:          store.NewID(st, "c"),
				FieldID:     f.ID,
				Reasons:     reasons,
				Chain:       append([]string{}, node.Path...),
				OldHelp:     f.Applied.Help,
				OldExample:  f.Applied.Example,
				NewProposal: p,
				CreatedAt:   now,
				Status:      "pending",
			}
			f.Conflict = &conflict
			result.Conflicts = append(result.Conflicts, f.ID)
			store.AddEvent(st, "conflict-pending", f.ID,
				fmt.Sprintf("「%s」的人工版本与新规则/新建议存在冲突，等待逐字段确认（%d 条理由）", f.Label, len(reasons)),
				map[string]any{"conflictId": conflict.ID, "chain": node.Path, "reasons": reasons})
		}
	}
	store.AddEvent(st, "batch-recomputed", changedID,
		fmt.Sprintf("批量重算完成：重算 %d 个字段，自动更新 %d，待确认冲突 %d",
			result.Total, len(result.AutoUpdated), len(result.Conflicts)),
		map[string]any{
			"regenerated": result.Regenerated, "autoUpdated": result.AutoUpdated,
			"conflicts": result.Conflicts,
		})
	return result, calls, nil
}

func archiveApplied(f *model.Field, note string) {
	if f.Applied == nil {
		return
	}
	f.History = append(f.History, model.CopyRevision{
		Revision: f.Applied.Revision,
		Help:     f.Applied.Help,
		Example:  f.Applied.Example,
		Origin:   f.Applied.Origin,
		Note:     note,
		At:       f.Applied.UpdatedAt,
	})
	if len(f.History) > 50 {
		f.History = f.History[len(f.History)-50:]
	}
}

// AdoptProposal 逐字段采纳最新提案为生效文案。
func AdoptProposal(st *model.State, fieldID string) (*model.Field, error) {
	f := findField(st, fieldID)
	if f == nil {
		return nil, ErrFieldNotFound
	}
	if f.Proposal == nil {
		return nil, fmt.Errorf("该字段还没有生成建议，请先生成")
	}
	p := *f.Proposal
	hadConflict := f.Conflict != nil
	archiveApplied(f, "用户逐字段采纳 Mock 生成建议")
	rev := 1
	if f.Applied != nil {
		rev = f.Applied.Revision + 1
	}
	f.Applied = &model.Copy{
		Help: p.Help, Example: p.Example, Marks: append([]model.Mark{}, p.Marks...),
		Origin: "mock", Revision: rev, UpdatedAt: time.Now(),
	}
	if hadConflict {
		store.AddEvent(st, "conflict-resolved", f.ID,
			fmt.Sprintf("「%s」冲突确认：采纳新建议（r%d），人工旧版本已保留在历史中", f.Label, rev),
			map[string]any{"decision": "adopt"})
	} else {
		store.AddEvent(st, "copy-adopted", f.ID,
			fmt.Sprintf("「%s」已采纳生成建议作为表单帮助文案（r%d）", f.Label, rev), nil)
	}
	f.Conflict = nil
	f.UpdatedAt = time.Now()
	return f, nil
}

// SaveManualCopy 保存用户改写的人工版本；若存在待确认冲突则视为冲突改写确认。
func SaveManualCopy(st *model.State, fieldID, help, example string) (*model.Field, error) {
	f := findField(st, fieldID)
	if f == nil {
		return nil, ErrFieldNotFound
	}
	help = strings.TrimSpace(help)
	if help == "" {
		return nil, fmt.Errorf("说明文案不能为空")
	}
	hadConflict := f.Conflict != nil
	archiveApplied(f, "用户改写并保存人工版本")
	rev := 1
	if f.Applied != nil {
		rev = f.Applied.Revision + 1
	}
	f.Applied = &model.Copy{
		Help: help, Example: strings.TrimSpace(example), Marks: nil,
		Origin: "manual", Revision: rev, UpdatedAt: time.Now(),
	}
	f.Conflict = nil
	f.UpdatedAt = time.Now()
	if hadConflict {
		store.AddEvent(st, "conflict-resolved", f.ID,
			fmt.Sprintf("「%s」冲突确认：以用户改写的人工版本为准（r%d）", f.Label, rev),
			map[string]any{"decision": "edit"})
	} else {
		store.AddEvent(st, "copy-manual-saved", f.ID,
			fmt.Sprintf("「%s」已保存人工改写版本（r%d），后续批量重算将保留该版本", f.Label, rev), nil)
	}
	return f, nil
}

// ResolveConflictKeep 在冲突队列中选择保留人工版本。
func ResolveConflictKeep(st *model.State, fieldID string) (*model.Field, error) {
	f := findField(st, fieldID)
	if f == nil {
		return nil, ErrFieldNotFound
	}
	if f.Conflict == nil {
		return nil, fmt.Errorf("该字段没有待确认的冲突")
	}
	cid := f.Conflict.ID
	f.Conflict = nil
	f.UpdatedAt = time.Now()
	store.AddEvent(st, "conflict-resolved", f.ID,
		fmt.Sprintf("「%s」冲突确认：保留人工版本，不采纳新建议（冲突 %s）", f.Label, cid),
		map[string]any{"decision": "keep", "conflictId": cid})
	return f, nil
}

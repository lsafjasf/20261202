// Package extract 用本地确定性规则模拟“模型”提炼能力，不依赖任何外部服务。
package extract

import (
	"strings"

	"tasktpl/internal/model"
)

// Draft 是提炼出的模板草稿。
type Draft struct {
	Name             string                  `json:"name"`
	Description      string                  `json:"description"`
	Scope            string                  `json:"scope"`
	Steps            []model.TemplateStep    `json:"steps"`
	Fields           []model.TemplateField   `json:"fields"`
	NonReusableSteps []model.NonReusableStep `json:"nonReusableSteps"`
	Source           model.TemplateSource    `json:"source"`
}

// 触发“任务专属”判断的关键词（mock 模型规则）。
var specificKeywords = []string{"特定", "专属", "本任务", "一次性", "临时", "客户A", "客户B", "定制"}

// reusableKeywords 标记明显可复用的通用动作。
var reusableKeywords = []string{"确认", "准备", "检查", "备份", "通知", "验收", "评审", "记录"}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// FromTask 对一项已完成任务执行提炼。
func FromTask(task model.Task) Draft {
	draft := Draft{
		Name:             task.Title + "模板",
		Description:      "由任务「" + task.Title + "」自动提炼，可在编辑后保存。",
		Scope:            task.Category + "类任务",
		Steps:            []model.TemplateStep{},
		Fields:           []model.TemplateField{},
		NonReusableSteps: []model.NonReusableStep{},
	}

	fieldSeen := map[string]bool{}
	for _, f := range task.Fields {
		if fieldSeen[f.Key] {
			continue
		}
		fieldSeen[f.Key] = true
		draft.Fields = append(draft.Fields, model.TemplateField{
			Key:       f.Key,
			Label:     f.Label,
			Required:  !f.Sensitive,
			Sensitive: f.Sensitive,
		})
		draft.Source.FieldMapping = append(draft.Source.FieldMapping, model.FieldMapping{
			TemplateFieldKey:   f.Key,
			TemplateFieldLabel: f.Label,
			TaskFieldKey:       f.Key,
			TaskFieldLabel:     f.Label,
		})
	}

	for _, step := range task.Steps {
		text := step.Name + " " + step.Detail
		taskSpecific := step.TaskSpecific || containsAny(text, specificKeywords)
		reusable := !taskSpecific && (containsAny(text, reusableKeywords) || len(step.Checkpoints) > 0)

		if taskSpecific {
			reason := step.SpecificReason
			if reason == "" {
				reason = "包含仅与来源任务相关的上下文或一次性动作"
			}
			draft.NonReusableSteps = append(draft.NonReusableSteps, model.NonReusableStep{
				TaskID: task.ID, TaskTitle: task.Title,
				StepID: step.ID, Name: step.Name, Reason: reason,
			})
			continue
		}

		cps := make([]model.Checkpoint, len(step.Checkpoints))
		copy(cps, step.Checkpoints)
		draft.Steps = append(draft.Steps, model.TemplateStep{
			ID:            step.ID,
			Name:          step.Name,
			Detail:        step.Detail,
			Reusable:      reusable,
			Checkpoints:   cps,
			SourceTaskIDs: []string{task.ID},
			DiffKind:      "common",
		})
	}

	draft.Source.TaskID = task.ID
	draft.Source.TaskTitle = task.Title
	return draft
}

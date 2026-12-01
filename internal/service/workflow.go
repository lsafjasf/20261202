package service

import (
	"context"
	"fmt"
	"strings"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/domain"
	"feedbackrewrite/internal/rewrite"
)

type AddBranchInput struct {
	RecipientID     string    `json:"recipient_id"`
	RecipientName   string    `json:"recipient_name"`
	Salutation      string    `json:"salutation"`
	TemplateID      string    `json:"template_id"`
	TemplateVersion string    `json:"template_version"`
	FactIDs         *[]string `json:"fact_ids"`
}

// AddBranch 为同一反馈新增一个“收件人 × 模板版本”分支，并独立建立事实约束。
func (s *Service) AddBranch(id string, input AddBranchInput) (domain.Feedback, error) {
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	tpl, err := resolveTemplate(s.catalog, strings.TrimSpace(input.TemplateID), strings.TrimSpace(input.TemplateVersion))
	if err != nil {
		return domain.Feedback{}, err
	}

	recipientID := strings.TrimSpace(input.RecipientID)
	recipientLabel := "自定义收件人"
	defaultName, defaultSalutation := "", ""
	if recipientID != "" && recipientID != "custom" {
		recipient, ok := catalog.RecipientByID(s.catalog, recipientID)
		if !ok {
			return domain.Feedback{}, &ValidationError{Field: "recipient_id", Message: "未知的收件人类型: " + recipientID}
		}
		recipientLabel = recipient.Label
		defaultName = recipient.DefaultName
		defaultSalutation = recipient.DefaultSalutation
	}
	recipientName := strings.TrimSpace(input.RecipientName)
	if recipientName == "" {
		recipientName = defaultName
	}
	if recipientName == "" {
		return domain.Feedback{}, &ValidationError{Field: "recipient_name", Message: "请填写收件人姓名"}
	}
	if len([]rune(recipientName)) > 80 {
		return domain.Feedback{}, &ValidationError{Field: "recipient_name", Message: "收件人姓名不能超过 80 个字符"}
	}
	salutation := strings.TrimSpace(input.Salutation)
	if salutation == "" {
		salutation = defaultSalutation
	}
	if salutation == "" {
		salutation = recipientName
	}
	if len([]rune(salutation)) > 40 {
		return domain.Feedback{}, &ValidationError{Field: "salutation", Message: "称谓不能超过 40 个字符"}
	}

	constraints, err := s.buildConstraints(&feedback, input.FactIDs)
	if err != nil {
		return domain.Feedback{}, err
	}

	now := s.now().UTC()
	branch := domain.Branch{
		ID:              newID("BR", now),
		RecipientID:     recipientID,
		RecipientLabel:  recipientLabel,
		RecipientName:   recipientName,
		Salutation:      salutation,
		TemplateID:      tpl.ID,
		TemplateVersion: tpl.Version,
		TemplateName:    tpl.Name,
		Constraints:     constraints,
		Status:          domain.BranchDraft,
		Versions:        []domain.Version{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		fb.Branches = append(fb.Branches, branch)
		fb.UpdatedAt = now
		fb.Events = append(fb.Events, newEvent("EV", now, "branch_added", fb.Manager,
			"新增分支："+branch.BranchLabel()+"，追踪 "+fmt.Sprint(len(constraints))+" 个事实约束"))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

func (s *Service) buildConstraints(feedback *domain.Feedback, selected *[]string) ([]domain.FactConstraint, error) {
	if selected == nil {
		constraints := make([]domain.FactConstraint, 0, len(feedback.Facts))
		for _, fact := range feedback.Facts {
			constraints = append(constraints, domain.FactConstraint{FactID: fact.ID, Required: true})
		}
		return constraints, nil
	}
	if len(*selected) == 0 {
		return nil, &ValidationError{Field: "fact_ids", Message: "每个分支至少选择一个事实约束"}
	}
	factSet := make(map[string]bool, len(feedback.Facts))
	for _, fact := range feedback.Facts {
		factSet[fact.ID] = true
	}
	constraints := make([]domain.FactConstraint, 0, len(*selected))
	seen := make(map[string]bool)
	for _, factID := range *selected {
		factID = strings.TrimSpace(factID)
		if factID == "" || seen[factID] {
			continue
		}
		if !factSet[factID] {
			return nil, &ValidationError{Field: "fact_ids", Message: "事实点不存在: " + factID}
		}
		seen[factID] = true
		constraints = append(constraints, domain.FactConstraint{FactID: factID, Required: true})
	}
	if len(constraints) == 0 {
		return nil, &ValidationError{Field: "fact_ids", Message: "每个分支至少选择一个事实约束"}
	}
	return constraints, nil
}

type UpdateBranchInput struct {
	RecipientName   string    `json:"recipient_name"`
	Salutation      string    `json:"salutation"`
	TemplateID      string    `json:"template_id"`
	TemplateVersion string    `json:"template_version"`
	FactIDs         *[]string `json:"fact_ids"`
}

// UpdateBranch 更新分支称谓、收件人姓名、模板版本或事实约束范围。
// 称谓变更后，读取时会自动标记该分支中使用旧称谓的句子。
func (s *Service) UpdateBranch(id, branchID string, input UpdateBranchInput) (domain.Feedback, error) {
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	branch := findBranch(&feedback, strings.TrimSpace(branchID))
	if branch == nil {
		return domain.Feedback{}, ErrBranchNotFound
	}

	changes := make([]string, 0, 4)
	if name := strings.TrimSpace(input.RecipientName); name != "" && name != branch.RecipientName {
		if len([]rune(name)) > 80 {
			return domain.Feedback{}, &ValidationError{Field: "recipient_name", Message: "收件人姓名不能超过 80 个字符"}
		}
		branch.RecipientName = name
		changes = append(changes, "收件人姓名更新")
	}
	if salutation := strings.TrimSpace(input.Salutation); salutation != "" && salutation != branch.Salutation {
		if len([]rune(salutation)) > 40 {
			return domain.Feedback{}, &ValidationError{Field: "salutation", Message: "称谓不能超过 40 个字符"}
		}
		changes = append(changes, fmt.Sprintf("称谓由「%s」改为「%s」", branch.Salutation, salutation))
		branch.Salutation = salutation
	}
	if input.TemplateID != "" && (input.TemplateID != branch.TemplateID || input.TemplateVersion != branch.TemplateVersion) {
		tpl, err := resolveTemplate(s.catalog, strings.TrimSpace(input.TemplateID), strings.TrimSpace(input.TemplateVersion))
		if err != nil {
			return domain.Feedback{}, err
		}
		changes = append(changes, fmt.Sprintf("模板切换为「%s %s」", tpl.Name, tpl.Version))
		branch.TemplateID = tpl.ID
		branch.TemplateVersion = tpl.Version
		branch.TemplateName = tpl.Name
	}
	if input.FactIDs != nil {
		constraints, err := s.buildConstraints(&feedback, input.FactIDs)
		if err != nil {
			return domain.Feedback{}, err
		}
		branch.Constraints = constraints
		changes = append(changes, fmt.Sprintf("事实约束调整为 %d 个", len(constraints)))
	}

	if len(changes) == 0 {
		return s.Get(feedback.ID)
	}
	now := s.now().UTC()
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		target := findBranch(fb, branch.ID)
		if target == nil {
			return ErrBranchNotFound
		}
		*target = *branch
		target.UpdatedAt = now
		fb.UpdatedAt = now
		fb.Events = append(fb.Events, newEvent("EV", now, "branch_updated", fb.Manager,
			"分支 "+branch.BranchLabel()+" 配置变更："+strings.Join(changes, "；")))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

type GenerateInput struct {
	Style string `json:"style"`
}

// Generate 调用本地 Mock 生成改写提案；提案只挂在分支上，确认前不产生正式版本。
func (s *Service) Generate(ctx context.Context, id, branchID string, input GenerateInput) (domain.Feedback, error) {
	style := strings.TrimSpace(input.Style)
	if _, ok := catalog.StyleByValue(s.catalog, style); !ok {
		return domain.Feedback{}, &ValidationError{Field: "style", Message: "请选择改写方式：事实清晰、支持改进或简洁直接"}
	}
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	branch := findBranch(&feedback, strings.TrimSpace(branchID))
	if branch == nil {
		return domain.Feedback{}, ErrBranchNotFound
	}
	tpl, err := resolveTemplate(s.catalog, branch.TemplateID, branch.TemplateVersion)
	if err != nil {
		return domain.Feedback{}, err
	}

	result, err := s.model.Generate(ctx, rewrite.GenerateRequest{
		Style:          style,
		RecipientLabel: branch.RecipientLabel,
		Salutation:     branch.Salutation,
		Template:       tpl,
		Facts:          feedback.Facts,
		Constraints:    branch.Constraints,
	})
	if err != nil {
		return domain.Feedback{}, fmt.Errorf("generate rewrite: %w", err)
	}

	now := s.now().UTC()
	proposal := domain.Proposal{
		ID:              newID("PR", now),
		Style:           style,
		Model:           rewrite.MockModelName,
		TemplateID:      tpl.ID,
		TemplateVersion: tpl.Version,
		Salutation:      branch.Salutation,
		CreatedAt:       now,
		Sentences:       result.Sentences,
		Notes:           result.Notes,
		FactReports:     result.FactReports,
		FactSnapshots:   result.FactSnapshots,
		Edited:          false,
	}
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		target := findBranch(fb, branch.ID)
		if target == nil {
			return ErrBranchNotFound
		}
		target.Pending = &proposal
		target.Status = domain.BranchPending
		target.UpdatedAt = now
		fb.UpdatedAt = now
		fb.Events = append(fb.Events, newEvent("EV", now, "proposal_generated", fb.Manager,
			fmt.Sprintf("为分支 %s 生成「%s」提案（%d 句，%d 条修改说明），等待管理者确认",
				target.BranchLabel(), domain.StyleLabel(style), len(proposal.Sentences), len(proposal.Notes))))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

type SentenceEdit struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type EditProposalInput struct {
	Sentences []SentenceEdit `json:"sentences"`
}

// EditProposal 保存管理者对提案句子的手动修改，并按最新文本重算事实保留核对。
func (s *Service) EditProposal(id, branchID string, input EditProposalInput) (domain.Feedback, error) {
	if len(input.Sentences) == 0 {
		return domain.Feedback{}, &ValidationError{Field: "sentences", Message: "没有需要保存的句子修改"}
	}
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	branch := findBranch(&feedback, strings.TrimSpace(branchID))
	if branch == nil {
		return domain.Feedback{}, ErrBranchNotFound
	}
	if branch.Pending == nil {
		return domain.Feedback{}, ErrProposalNotFound
	}

	edits := make(map[string]string, len(input.Sentences))
	for _, edit := range input.Sentences {
		text := strings.TrimSpace(edit.Text)
		if text == "" {
			return domain.Feedback{}, &ValidationError{Field: "sentences", Message: "句子内容不能为空"}
		}
		if len([]rune(text)) > 2000 {
			return domain.Feedback{}, &ValidationError{Field: "sentences", Message: "单句不能超过 2000 个字符"}
		}
		edits[strings.TrimSpace(edit.ID)] = text
	}
	changed := 0
	for i := range branch.Pending.Sentences {
		sentence := &branch.Pending.Sentences[i]
		if text, ok := edits[sentence.ID]; ok && text != sentence.Text {
			sentence.Text = text
			changed++
		}
	}
	branch.Pending.Edited = true
	branch.Pending.FactReports = rewrite.BuildFactReports(branch.Pending.Sentences, feedback.Facts, branch.Constraints)

	now := s.now().UTC()
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		target := findBranch(fb, branch.ID)
		if target == nil || target.Pending == nil {
			return ErrProposalNotFound
		}
		target.Pending = branch.Pending
		target.UpdatedAt = now
		fb.UpdatedAt = now
		if changed > 0 {
			fb.Events = append(fb.Events, newEvent("EV", now, "proposal_edited", fb.Manager,
				fmt.Sprintf("管理者手动修订分支 %s 的 %d 个句子，并重新核对事实保留", target.BranchLabel(), changed)))
		}
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

type ConfirmInput struct {
	Manager string `json:"manager"`
	Note    string `json:"note"`
}

// Confirm 校验必保事实全部保留后，把提案固化为不可变的分支版本并追加确认事件。
func (s *Service) Confirm(id, branchID string, input ConfirmInput) (domain.Feedback, error) {
	manager, err := validateManager(input.Manager)
	if err != nil {
		return domain.Feedback{}, err
	}
	note := strings.TrimSpace(input.Note)
	if len([]rune(note)) > 500 {
		return domain.Feedback{}, &ValidationError{Field: "note", Message: "确认备注不能超过 500 个字符"}
	}
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	branch := findBranch(&feedback, strings.TrimSpace(branchID))
	if branch == nil {
		return domain.Feedback{}, ErrBranchNotFound
	}
	if branch.Pending == nil {
		return domain.Feedback{}, ErrProposalNotFound
	}
	pending := branch.Pending
	if len(pending.Sentences) == 0 {
		return domain.Feedback{}, &ValidationError{Field: "proposal", Message: "提案没有可保存的句子"}
	}
	reports := rewrite.BuildFactReports(pending.Sentences, feedback.Facts, branch.Constraints)
	missing := make([]domain.FactReport, 0)
	for _, report := range reports {
		if report.Required && !report.Preserved {
			missing = append(missing, report)
		}
	}
	if len(missing) > 0 {
		return domain.Feedback{}, &ConstraintViolation{Missing: missing}
	}

	now := s.now().UTC()
	versionNumber := branch.CurrentVersion + 1
	for _, version := range branch.Versions {
		if version.Number >= versionNumber {
			versionNumber = version.Number + 1
		}
	}
	sentences := make([]domain.Sentence, len(pending.Sentences))
	copy(sentences, pending.Sentences)
	for i := range sentences {
		sentences[i].Affected = false
		sentences[i].AffectedReasons = nil
	}
	version := domain.Version{
		Number:          versionNumber,
		ID:              newID("VER", now),
		Style:           pending.Style,
		Model:           pending.Model,
		TemplateID:      pending.TemplateID,
		TemplateVersion: pending.TemplateVersion,
		Salutation:      pending.Salutation,
		ConfirmedBy:     manager,
		ConfirmNote:     note,
		ConfirmedAt:     now,
		Sentences:       sentences,
		Notes:           append([]string(nil), pending.Notes...),
		FactReports:     append([]domain.FactReport(nil), reports...),
		FactSnapshots:   append([]domain.FactSnapshot(nil), pending.FactSnapshots...),
	}
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		target := findBranch(fb, branch.ID)
		if target == nil {
			return ErrBranchNotFound
		}
		target.Versions = append(target.Versions, version)
		target.CurrentVersion = version.Number
		target.Pending = nil
		target.Status = domain.BranchCurrent
		target.UpdatedAt = now
		fb.UpdatedAt = now
		message := fmt.Sprintf("管理者 %s 确认保存分支 %s 的版本 v%d（%s，%d 句）",
			manager, target.BranchLabel(), version.Number, domain.StyleLabel(version.Style), len(version.Sentences))
		if note != "" {
			message += "；备注：" + note
		}
		fb.Events = append(fb.Events, newEvent("EV", now, "version_confirmed", manager, message))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

// Discard 放弃当前待确认提案，不产生任何正式版本。
func (s *Service) Discard(id, branchID string) (domain.Feedback, error) {
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	branch := findBranch(&feedback, strings.TrimSpace(branchID))
	if branch == nil {
		return domain.Feedback{}, ErrBranchNotFound
	}
	if branch.Pending == nil {
		return s.Get(feedback.ID)
	}
	now := s.now().UTC()
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		target := findBranch(fb, branch.ID)
		if target == nil {
			return ErrBranchNotFound
		}
		target.Pending = nil
		target.UpdatedAt = now
		fb.UpdatedAt = now
		fb.Events = append(fb.Events, newEvent("EV", now, "proposal_discarded", fb.Manager,
			"放弃分支 "+target.BranchLabel()+" 的待确认提案（未保存为版本）"))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

// Impact 返回事实/称谓变更对各分支的影响分析。
func (s *Service) Impact(id string) (domain.ImpactReport, error) {
	feedback, err := s.Get(id)
	if err != nil {
		return domain.ImpactReport{}, err
	}
	return rewrite.BuildImpactReport(&feedback), nil
}

// CompareRef 指定比较的一侧：已确认版本号或待确认提案。
type CompareRef struct {
	BranchID string
	Version  int
	Pending  bool
}

// Compare 并列比较两个分支版本；ref 为 nil 时自动选择前两个分支的当前内容。
func (s *Service) Compare(id string, leftRef, rightRef *CompareRef) (domain.CompareResult, error) {
	feedback, err := s.Get(id)
	if err != nil {
		return domain.CompareResult{}, err
	}
	if leftRef == nil || rightRef == nil {
		leftRef, rightRef = s.defaultCompareRefs(&feedback)
	}
	left, err := s.resolveCompareSide(&feedback, *leftRef)
	if err != nil {
		return domain.CompareResult{}, err
	}
	right, err := s.resolveCompareSide(&feedback, *rightRef)
	if err != nil {
		return domain.CompareResult{}, err
	}
	pairs := rewrite.AlignSentences(left.Sentences, right.Sentences)
	result := domain.CompareResult{Left: left, Right: right, Pairs: pairs}
	for _, pair := range pairs {
		switch pair.Kind {
		case domain.PairEqual:
			result.Stats.Equal++
		case domain.PairModified:
			result.Stats.Modified++
		case domain.PairOnlyLeft:
			result.Stats.OnlyLeft++
		case domain.PairOnlyRight:
			result.Stats.OnlyRight++
		}
	}
	return result, nil
}

func (s *Service) defaultCompareRefs(fb *domain.Feedback) (*CompareRef, *CompareRef) {
	pick := func(branch *domain.Branch) CompareRef {
		if branch.CurrentVersion > 0 {
			return CompareRef{BranchID: branch.ID, Version: branch.CurrentVersion}
		}
		return CompareRef{BranchID: branch.ID, Pending: branch.Pending != nil}
	}
	if len(fb.Branches) == 0 {
		return &CompareRef{}, &CompareRef{}
	}
	left := pick(&fb.Branches[0])
	right := left
	if len(fb.Branches) > 1 {
		right = pick(&fb.Branches[1])
	}
	return &left, &right
}

func (s *Service) resolveCompareSide(fb *domain.Feedback, ref CompareRef) (domain.CompareSide, error) {
	branch := findBranch(fb, ref.BranchID)
	if branch == nil {
		return domain.CompareSide{}, ErrBranchNotFound
	}
	side := domain.CompareSide{
		BranchID:       branch.ID,
		BranchLabel:    branch.BranchLabel(),
		RecipientLabel: branch.RecipientLabel,
		RecipientName:  branch.RecipientName,
		Salutation:     branch.Salutation,
	}

	if ref.Pending {
		if branch.Pending == nil {
			return domain.CompareSide{}, ErrProposalNotFound
		}
		p := branch.Pending
		side.IsPending = true
		side.Style = p.Style
		side.Salutation = p.Salutation
		side.TemplateID = p.TemplateID
		side.TemplateVersion = p.TemplateVersion
		side.TemplateLabel = s.templateLabel(p.TemplateID, p.TemplateVersion, branch.TemplateName)
		side.Sentences = append([]domain.Sentence(nil), p.Sentences...)
		return side, nil
	}
	versionNumber := ref.Version
	if versionNumber == 0 {
		versionNumber = branch.CurrentVersion
	}
	version := rewrite.FindVersion(branch, versionNumber)
	if version == nil {
		return domain.CompareSide{}, ErrVersionNotFound
	}
	confirmedAt := version.ConfirmedAt
	side.VersionNumber = version.Number
	side.Style = version.Style
	side.Salutation = version.Salutation
	side.TemplateID = version.TemplateID
	side.TemplateVersion = version.TemplateVersion
	side.TemplateLabel = s.templateLabel(version.TemplateID, version.TemplateVersion, branch.TemplateName)
	side.ConfirmedBy = version.ConfirmedBy
	side.ConfirmedAt = &confirmedAt
	side.Sentences = append([]domain.Sentence(nil), version.Sentences...)
	return side, nil
}

func (s *Service) templateLabel(id, version, fallbackName string) string {
	if tpl, ok := catalog.TemplateByIDAndVersion(s.catalog, id, version); ok {
		return catalog.TemplateLabel(tpl)
	}
	if fallbackName != "" {
		return fallbackName + " " + version
	}
	return id + " " + version
}

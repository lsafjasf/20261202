package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/domain"
	"feedbackrewrite/internal/rewrite"
	"feedbackrewrite/internal/store"
)

var (
	ErrBranchNotFound   = errors.New("branch not found")
	ErrProposalNotFound = errors.New("pending proposal not found")
	ErrVersionNotFound  = errors.New("version not found")
)

// ValidationError 表示请求字段校验失败。
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ConstraintViolation 表示确认时仍有必保事实锚点未出现在改写文本中。
type ConstraintViolation struct {
	Missing []domain.FactReport
}

func (e *ConstraintViolation) Error() string {
	ids := make([]string, 0, len(e.Missing))
	for _, report := range e.Missing {
		ids = append(ids, report.FactID)
	}
	return "fact constraints not preserved: " + strings.Join(ids, ",")
}

type Service struct {
	catalog domain.Catalog
	model   rewrite.Rewriter
	store   *store.FileStore
	now     func() time.Time
}

func New(cat domain.Catalog, model rewrite.Rewriter, st *store.FileStore) *Service {
	return &Service{catalog: cat, model: model, store: st, now: time.Now}
}

func (s *Service) Catalog() domain.Catalog { return s.catalog }

func (s *Service) Sample(id string) (domain.Sample, bool) {
	for _, sample := range s.catalog.Samples {
		if sample.ID == id || id == "" {
			return sample, true
		}
	}
	return domain.Sample{}, false
}

// Get 返回带影响标记的反馈副本。
func (s *Service) Get(id string) (domain.Feedback, error) {
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}
	rewrite.Annotate(&feedback)
	return feedback, nil
}

// List 返回反馈摘要列表（含派生的分支状态计数）。
func (s *Service) List() []domain.FeedbackSummary {
	items := s.store.List()
	summaries := make([]domain.FeedbackSummary, 0, len(items))
	for _, feedback := range items {
		rewrite.Annotate(&feedback)
		summary := domain.FeedbackSummary{
			ID:          feedback.ID,
			Title:       feedback.Title,
			Manager:     feedback.Manager,
			RawPreview:  preview(feedback.RawText, 80),
			FactCount:   len(feedback.Facts),
			BranchCount: len(feedback.Branches),
			CreatedAt:   feedback.CreatedAt,
			UpdatedAt:   feedback.UpdatedAt,
		}
		for _, branch := range feedback.Branches {
			if branch.Status == domain.BranchStale {
				summary.StaleBranchCount++
			}
			if branch.Pending != nil {
				summary.PendingCount++
			}
			summary.VersionCount += len(branch.Versions)
		}
		summaries = append(summaries, summary)
	}
	return summaries
}

type CreateInput struct {
	Manager string `json:"manager"`
	Title   string `json:"title"`
	RawText string `json:"raw_text"`
}

// Create 创建反馈、抽取事实点，并自动建立一个默认分支（目录首个收件人 + 首个模板）。
func (s *Service) Create(ctx context.Context, input CreateInput) (domain.Feedback, error) {
	manager, err := validateManager(input.Manager)
	if err != nil {
		return domain.Feedback{}, err
	}
	raw := strings.TrimSpace(input.RawText)
	if raw == "" {
		return domain.Feedback{}, &ValidationError{Field: "raw_text", Message: "请输入原始反馈内容"}
	}
	if len([]rune(raw)) > 8000 {
		return domain.Feedback{}, &ValidationError{Field: "raw_text", Message: "原始反馈不能超过 8000 个字符"}
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = preview(raw, 24)
	}
	if len([]rune(title)) > 120 {
		title = string([]rune(title)[:120])
	}

	facts := s.model.ExtractFacts(raw)
	now := s.now().UTC()
	feedback := domain.Feedback{
		ID:        newID("FB", now),
		Manager:   manager,
		Title:     title,
		RawText:   raw,
		CreatedAt: now,
		UpdatedAt: now,
		Facts:     facts,
		Branches:  []domain.Branch{},
		Events: []domain.Event{
			newEvent("EV", now, "feedback_created", manager,
				fmt.Sprintf("创建原始反馈，本地 Mock 抽取 %d 个事实点", len(facts))),
		},
	}
	defaultBranch, err := s.newDefaultBranch(&feedback, now)
	if err != nil {
		return domain.Feedback{}, err
	}
	feedback.Branches = append(feedback.Branches, defaultBranch)
	feedback.Events = append(feedback.Events, newEvent("EV", now, "branch_added", manager,
		"自动建立默认分支："+defaultBranch.BranchLabel()))

	if err := s.store.Create(feedback); err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

func (s *Service) newDefaultBranch(feedback *domain.Feedback, now time.Time) (domain.Branch, error) {
	if len(s.catalog.Recipients) == 0 || len(s.catalog.Templates) == 0 {
		return domain.Branch{}, errors.New("catalog 缺少收件人或模板")
	}
	recipient := s.catalog.Recipients[0]
	tpl := s.catalog.Templates[0]
	constraints := make([]domain.FactConstraint, 0, len(feedback.Facts))
	for _, fact := range feedback.Facts {
		constraints = append(constraints, domain.FactConstraint{FactID: fact.ID, Required: true})
	}
	return domain.Branch{
		ID:              newID("BR", now),
		RecipientID:     recipient.ID,
		RecipientLabel:  recipient.Label,
		RecipientName:   recipient.DefaultName,
		Salutation:      recipient.DefaultSalutation,
		TemplateID:      tpl.ID,
		TemplateVersion: tpl.Version,
		TemplateName:    tpl.Name,
		Constraints:     constraints,
		Status:          domain.BranchDraft,
		Versions:        []domain.Version{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}, nil
}

// FactInput 是事实点编辑入参；ID 为空表示新增。
type FactInput struct {
	ID      string   `json:"id"`
	Content string   `json:"content"`
	Anchors []string `json:"anchors"`
}

type ReplaceFactsInput struct {
	Facts []FactInput `json:"facts"`
}

// ReplaceFacts 用管理者编辑后的完整事实列表替换规范事实集，
// 服务端按 ID 对账新增/修改/删除，并记录审计事件；影响标记在读取时派生。
func (s *Service) ReplaceFacts(id string, input ReplaceFactsInput) (domain.Feedback, error) {
	if len(input.Facts) == 0 {
		return domain.Feedback{}, &ValidationError{Field: "facts", Message: "至少保留一个事实点"}
	}
	feedback, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Feedback{}, err
	}

	existing := make(map[string]domain.Fact, len(feedback.Facts))
	maxNumericID := 0
	for _, fact := range feedback.Facts {
		existing[fact.ID] = fact
		if n := numericSuffix(fact.ID); n > maxNumericID {
			maxNumericID = n
		}
	}

	next := make([]domain.Fact, 0, len(input.Facts))
	seenIDs := make(map[string]bool)
	added, modified, removed := 0, 0, 0
	for _, item := range input.Facts {
		content := strings.TrimSpace(item.Content)
		if content == "" {
			return domain.Feedback{}, &ValidationError{Field: "facts", Message: "事实点内容不能为空"}
		}
		if len([]rune(content)) > 500 {
			return domain.Feedback{}, &ValidationError{Field: "facts", Message: "单个事实点不能超过 500 个字符"}
		}
		anchors := normalizeAnchors(item.Anchors)
		if len(anchors) > 12 {
			return domain.Feedback{}, &ValidationError{Field: "facts", Message: "单个事实点最多 12 个锚点"}
		}
		factID := strings.TrimSpace(item.ID)
		if factID == "" {
			maxNumericID++
			factID = fmt.Sprintf("F%d", maxNumericID)
			added++
		} else if _, ok := existing[factID]; !ok {
			return domain.Feedback{}, &ValidationError{Field: "facts", Message: "未知事实点 ID: " + factID}
		} else {
			if seenIDs[factID] {
				return domain.Feedback{}, &ValidationError{Field: "facts", Message: "事实点 ID 重复: " + factID}
			}
			old := existing[factID]
			if rewrite.FactSnapshotChanged(domain.FactSnapshot{FactID: factID, Content: old.Content, Anchors: old.Anchors},
				domain.Fact{Content: content, Anchors: anchors}) {
				modified++
			}
		}
		seenIDs[factID] = true
		next = append(next, domain.Fact{ID: factID, Content: content, Anchors: anchors})
	}
	for _, fact := range feedback.Facts {
		if !seenIDs[fact.ID] {
			removed++
		}
	}

	now := s.now().UTC()
	eventMessage := fmt.Sprintf("事实约束变更：新增 %d 个、修改 %d 个、删除 %d 个；受影响句子已自动标记", added, modified, removed)
	_, err = s.store.Update(feedback.ID, func(fb *domain.Feedback) error {
		fb.Facts = next
		fb.UpdatedAt = now
		fb.Events = append(fb.Events, newEvent("EV", now, "facts_updated", fb.Manager, eventMessage))
		return nil
	})
	if err != nil {
		return domain.Feedback{}, err
	}
	return s.Get(feedback.ID)
}

func validateManager(manager string) (string, error) {
	manager = strings.TrimSpace(manager)
	if manager == "" {
		return "", &ValidationError{Field: "manager", Message: "请填写管理者姓名"}
	}
	if len([]rune(manager)) > 80 {
		return "", &ValidationError{Field: "manager", Message: "管理者姓名不能超过 80 个字符"}
	}
	return manager, nil
}

func normalizeAnchors(raw []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(raw))
	for _, anchor := range raw {
		anchor = strings.TrimSpace(anchor)
		if anchor == "" || len([]rune(anchor)) > 60 {
			continue
		}
		key := normalizeKey(anchor)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, anchor)
	}
	return out
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s))
}

func preview(text string, runes int) string {
	text = strings.Join(strings.Fields(text), " ")
	return truncate(text, runes)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func numericSuffix(id string) int {
	var n int
	for _, r := range id {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
			continue
		}
		if n > 0 {
			return n
		}
	}
	return n
}

func newID(prefix string, now time.Time) string {
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Sprintf("%s-%s-%d", prefix, now.Format("20060102"), now.UnixNano())
	}
	return fmt.Sprintf("%s-%s-%s", prefix, now.Format("20060102"), strings.ToUpper(hex.EncodeToString(random[:])))
}

func newEvent(prefix string, now time.Time, typ, actor, message string) domain.Event {
	return domain.Event{ID: newID(prefix, now), At: now, Type: typ, Actor: actor, Message: message}
}

func findBranch(feedback *domain.Feedback, branchID string) *domain.Branch {
	for i := range feedback.Branches {
		if feedback.Branches[i].ID == branchID {
			return &feedback.Branches[i]
		}
	}
	return nil
}

func resolveTemplate(cat domain.Catalog, id, version string) (domain.Template, error) {
	tpl, ok := catalog.TemplateByIDAndVersion(cat, id, version)
	if !ok {
		return domain.Template{}, &ValidationError{Field: "template_id", Message: "未知的模板版本: " + id}
	}
	return tpl, nil
}

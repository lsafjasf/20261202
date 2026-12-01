package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"handbook/internal/checker"
	"handbook/internal/domain"
	"handbook/internal/policy"
	"handbook/internal/store"
)

var (
	ErrRevisionNotFound = errors.New("revision not found")
	ErrClauseNotFound   = errors.New("clause not found in revision")
	ErrNotCurrent       = errors.New("only the current revision can be confirmed")
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

type ConfirmationInput struct {
	Revision int    `json:"revision"`
	ClauseID string `json:"clause_id"`
	Decision string `json:"decision"`
	Note     string `json:"note"`
	Manager  string `json:"manager"`
}

type Service struct {
	policy domain.Policy
	model  checker.Evaluator
	store  *store.FileStore
	now    func() time.Time
}

func New(p domain.Policy, model checker.Evaluator, checks *store.FileStore) *Service {
	return &Service{
		policy: p,
		model:  model,
		store:  checks,
		now:    time.Now,
	}
}

func (s *Service) Policy() domain.Policy {
	return s.policy
}

func (s *Service) List() []domain.CheckSummary {
	return s.store.List()
}

func (s *Service) Get(id string) (domain.Check, error) {
	return s.store.Get(strings.TrimSpace(id))
}

func (s *Service) Create(ctx context.Context, input domain.Input) (domain.Check, error) {
	input, err := s.validateInput(input)
	if err != nil {
		return domain.Check{}, err
	}

	assessments, err := s.model.Evaluate(ctx, s.policy, input)
	if err != nil {
		return domain.Check{}, fmt.Errorf("evaluate clauses: %w", err)
	}
	now := s.now().UTC()
	revision := s.newRevision(1, 0, "首次判定", input, assessments, now)
	check := domain.Check{
		ID:              newID("CHK", now),
		CreatedAt:       now,
		UpdatedAt:       now,
		CurrentRevision: revision.Number,
		Revisions:       []domain.Revision{revision},
		Confirmations:   []domain.Confirmation{},
	}
	if err := s.store.Create(check); err != nil {
		return domain.Check{}, err
	}
	return s.store.Get(check.ID)
}

func (s *Service) Reassess(ctx context.Context, id string, input domain.Input) (domain.Check, error) {
	input, err := s.validateInput(input)
	if err != nil {
		return domain.Check{}, err
	}
	existing, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return domain.Check{}, err
	}
	latest, ok := findRevision(existing, existing.CurrentRevision)
	if !ok {
		return domain.Check{}, ErrRevisionNotFound
	}

	assessments, err := s.model.Evaluate(ctx, s.policy, input)
	if err != nil {
		return domain.Check{}, fmt.Errorf("evaluate clauses: %w", err)
	}

	now := s.now().UTC()
	number := nextRevisionNumber(existing)
	revision := s.newRevision(number, latest.Number, reassessmentReason(latest.Context, input), input, assessments, now)
	return s.store.Update(existing.ID, func(check *domain.Check) error {
		check.Revisions = append(check.Revisions, revision)
		check.CurrentRevision = revision.Number
		check.UpdatedAt = now
		return nil
	})
}

func (s *Service) Confirm(id string, input ConfirmationInput) (domain.Check, error) {
	clauseID := strings.TrimSpace(input.ClauseID)
	if clauseID == "" {
		return domain.Check{}, &ValidationError{Field: "clause_id", Message: "条款不能为空"}
	}
	if !validDecision(input.Decision) {
		return domain.Check{}, &ValidationError{Field: "decision", Message: "确认结论无效"}
	}
	manager := strings.TrimSpace(input.Manager)
	if manager == "" {
		return domain.Check{}, &ValidationError{Field: "manager", Message: "请填写确认人"}
	}
	if len([]rune(manager)) > 80 {
		return domain.Check{}, &ValidationError{Field: "manager", Message: "确认人不能超过 80 个字符"}
	}
	note := strings.TrimSpace(input.Note)
	if len([]rune(note)) > 2000 {
		return domain.Check{}, &ValidationError{Field: "note", Message: "备注不能超过 2000 个字符"}
	}

	return s.store.Update(strings.TrimSpace(id), func(check *domain.Check) error {
		revisionNumber := input.Revision
		if revisionNumber == 0 {
			revisionNumber = check.CurrentRevision
		}
		if revisionNumber != check.CurrentRevision {
			return ErrNotCurrent
		}
		revision, ok := findRevision(*check, revisionNumber)
		if !ok {
			return ErrRevisionNotFound
		}
		if !hasAssessment(revision, clauseID) {
			return ErrClauseNotFound
		}

		now := s.now().UTC()
		check.Confirmations = append(check.Confirmations, domain.Confirmation{
			ID:            newID("CNF", now),
			Revision:      revisionNumber,
			ClauseID:      clauseID,
			Decision:      input.Decision,
			Note:          note,
			Manager:       manager,
			ConfirmedAt:   now,
			PolicyVersion: revision.PolicyVersion,
			PolicyDigest:  revision.PolicyDigest,
		})
		check.UpdatedAt = now
		return nil
	})
}

func (s *Service) validateInput(input domain.Input) (domain.Input, error) {
	input.EmploymentType = strings.TrimSpace(input.EmploymentType)
	input.WorkLocation = strings.TrimSpace(input.WorkLocation)
	input.Situation = strings.TrimSpace(input.Situation)

	if input.EmploymentType == "" {
		return input, &ValidationError{Field: "employment_type", Message: "请选择员工雇佣类型"}
	}
	employmentType, ok := policy.NormalizeEmploymentType(s.policy, input.EmploymentType)
	if !ok {
		return input, &ValidationError{Field: "employment_type", Message: "未知的雇佣类型"}
	}
	input.EmploymentType = employmentType
	if input.WorkLocation == "" {
		return input, &ValidationError{Field: "work_location", Message: "请选择工作地点"}
	}
	workLocation, ok := policy.NormalizeWorkLocation(s.policy, input.WorkLocation)
	if !ok {
		return input, &ValidationError{Field: "work_location", Message: "未知的工作地点"}
	}
	input.WorkLocation = workLocation
	if input.Situation == "" {
		return input, &ValidationError{Field: "situation", Message: "请描述具体情形"}
	}
	if len([]rune(input.Situation)) > 4000 {
		return input, &ValidationError{Field: "situation", Message: "情形描述不能超过 4000 个字符"}
	}
	return input, nil
}

func (s *Service) newRevision(number, source int, reason string, input domain.Input, assessments []domain.Assessment, now time.Time) domain.Revision {
	digest := s.policy.Digest
	if len(digest) > 12 {
		digest = digest[:12]
	}
	return domain.Revision{
		Number:         number,
		CreatedAt:      now,
		Reason:         reason,
		SourceRevision: source,
		Context:        input,
		PolicyVersion:  s.policy.Version,
		PolicyDigest:   digest,
		Model:          checker.MockModelName,
		Assessments:    assessments,
	}
}

func findRevision(check domain.Check, number int) (domain.Revision, bool) {
	for _, revision := range check.Revisions {
		if revision.Number == number {
			return revision, true
		}
	}
	return domain.Revision{}, false
}

func hasAssessment(revision domain.Revision, clauseID string) bool {
	for _, assessment := range revision.Assessments {
		if assessment.ClauseID == clauseID {
			return true
		}
	}
	return false
}

func nextRevisionNumber(check domain.Check) int {
	max := 0
	for _, revision := range check.Revisions {
		if revision.Number > max {
			max = revision.Number
		}
	}
	return max + 1
}

func reassessmentReason(before, after domain.Input) string {
	var changes []string
	if before.EmploymentType != after.EmploymentType {
		changes = append(changes, "雇佣类型变更")
	}
	if before.WorkLocation != after.WorkLocation {
		changes = append(changes, "工作地点变更")
	}
	if before.Situation != after.Situation {
		changes = append(changes, "情形描述更新")
	}
	if len(changes) == 0 {
		return "手动重新判定"
	}
	return strings.Join(changes, "、")
}

func validDecision(value string) bool {
	switch value {
	case domain.DecisionApplicable, domain.DecisionNotApplicable, domain.DecisionNeedsMoreInfo:
		return true
	default:
		return false
	}
}

func newID(prefix string, now time.Time) string {
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Sprintf("%s-%s-%d", prefix, now.Format("20060102"), now.UnixNano())
	}
	return fmt.Sprintf("%s-%s-%s", prefix, now.Format("20060102"), strings.ToUpper(hex.EncodeToString(random[:])))
}

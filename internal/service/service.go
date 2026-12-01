package service

import (
	"fmt"
	"strings"
	"time"

	"metriccaliber/internal/analyzer"
	"metriccaliber/internal/model"
	"metriccaliber/internal/store"
)

// Service 编排口径变更分析、误报排除、确认传播与复核任务生成。
type Service struct {
	db *store.DB
}

func New(db *store.DB) *Service {
	return &Service{db: db}
}

// SubmitRequest 是分析员提交新旧口径对照的请求。
type SubmitRequest struct {
	MetricID    string            `json:"metricId"`
	Draft       model.MetricDraft `json:"draft"`
	SubmittedBy string            `json:"submittedBy"`
}

// Submit 对比旧版与新版口径，调用本地 mock 模型解释变化并生成影响清单。
func (s *Service) Submit(req SubmitRequest) (*model.Change, error) {
	if strings.TrimSpace(req.MetricID) == "" {
		return nil, fmt.Errorf("metricId 不能为空")
	}
	metric, err := s.db.GetMetric(req.MetricID)
	if err != nil {
		return nil, err
	}
	if err := validateDraft(req.Draft); err != nil {
		return nil, err
	}
	old := store.CurrentMetricVersion(metric)
	diffs := analyzer.BuildDiffs(old, req.Draft)
	impacts := analyzer.BuildImpacts(s.db.ListAssets(), metric.ID, diffs, req.Draft.EffectiveAt)
	explanations := analyzer.MockExplain(metric.Name, old, req.Draft, diffs)

	now := time.Now().UTC()
	change := &model.Change{
		ID:           s.db.NextID("CHG"),
		MetricID:     metric.ID,
		MetricName:   metric.Name,
		OldVersion:   old.Version,
		Draft:        req.Draft,
		Diffs:        diffs,
		Impacts:      impacts,
		Explanations: explanations,
		Status:       model.StatusAnalyzing,
		SubmittedBy:  defaultString(req.SubmittedBy, "分析员"),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.db.SaveChangeAndTask(change, nil); err != nil {
		return nil, err
	}
	return change, nil
}

func validateDraft(d model.MetricDraft) error {
	missing := make([]string, 0, 4)
	if strings.TrimSpace(d.Formula) == "" {
		missing = append(missing, "formula")
	}
	if strings.TrimSpace(d.Scope) == "" {
		missing = append(missing, "scope")
	}
	if strings.TrimSpace(d.TimeWindow) == "" {
		missing = append(missing, "timeWindow")
	}
	if strings.TrimSpace(d.EffectiveAt) == "" {
		missing = append(missing, "effectiveAt")
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必填字段: %s", strings.Join(missing, ", "))
	}
	if _, err := time.Parse("2006-01-02", d.EffectiveAt); err != nil {
		return fmt.Errorf("effectiveAt 必须是 YYYY-MM-DD 格式")
	}
	return nil
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

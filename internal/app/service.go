package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"titlecompare/internal/domain"
	"titlecompare/internal/model"
	"titlecompare/internal/store"
)

var (
	ErrValidation = errors.New("validation error")
	ErrConflict   = errors.New("conflict")
)

type Service struct {
	store *store.Store
}

func New(s *store.Store) *Service {
	return &Service{store: s}
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func nowUTC() time.Time { return time.Now().UTC() }

// CreateProject 保存摘要、抽取事实约束并一次性生成五条候选标题。
func (svc *Service) CreateProject(summary string) (domain.Project, error) {
	summary = strings.TrimSpace(summary)
	if len([]rune(summary)) < 10 {
		return domain.Project{}, fmt.Errorf("%w: 摘要至少需要 10 个字符", ErrValidation)
	}

	id := newID("prj")
	created := nowUTC()
	err := svc.store.Mutate(func(db *domain.DB) error {
		facts := model.Extract(summary, db.FactRuleVersion)
		facts.Version = 1

		titles := model.GenerateTitles(facts, summary)
		candidates := make([]domain.Candidate, 0, len(titles))
		for _, text := range titles {
			snap := model.Score(text, facts, db.ScoringRuleVersion)
			candidates = append(candidates, domain.Candidate{
				ID:      newID("cand"),
				ActiveV: 1,
				Versions: []domain.TitleVersion{{
					Version:       1,
					Text:          text,
					Note:          "mock 模型初始生成",
					FactVersion:   facts.Version,
					FactSnapshot:  facts,
					ScoreSnapshot: snap,
					CreatedAt:     created,
				}},
				CreatedAt: created,
			})
		}

		db.Projects[id] = &domain.Project{
			ID:          id,
			Summary:     summary,
			Facts:       []domain.FactSet{facts},
			ActiveFactV: 1,
			Candidates:  candidates,
			CreatedAt:   created,
			UpdatedAt:   created,
		}
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(id)
}

func (svc *Service) GetProject(id string) (domain.Project, error) {
	return svc.store.ProjectSnapshot(id)
}

func (svc *Service) ListProjects() []domain.Project {
	snap := svc.store.Snapshot()
	out := make([]domain.Project, 0, len(snap.Projects))
	for _, p := range snap.Projects {
		out = append(out, *p)
	}
	return out
}

func findCandidate(p *domain.Project, candidateID string) *domain.Candidate {
	for i := range p.Candidates {
		if p.Candidates[i].ID == candidateID {
			return &p.Candidates[i]
		}
	}
	return nil
}

func activeVersion(c *domain.Candidate) *domain.TitleVersion {
	for i := range c.Versions {
		if c.Versions[i].Version == c.ActiveV {
			return &c.Versions[i]
		}
	}
	return nil
}

// RewriteCandidate 改写标题：先校验事实约束，通过后追加新版本并保留全部历史快照。
func (svc *Service) RewriteCandidate(projectID, candidateID, instruction string) (domain.Project, error) {
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		return domain.Project{}, fmt.Errorf("%w: 改写指令不能为空", ErrValidation)
	}
	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		c := findCandidate(p, candidateID)
		if c == nil {
			return fmt.Errorf("%w: 候选不存在", store.ErrNotFound)
		}
		current := activeVersion(c)
		newText := strings.TrimSpace(model.Rewrite(current.Text, instruction))
		if newText == current.Text {
			return fmt.Errorf("%w: 改写结果与当前标题相同，未产生新版本", ErrConflict)
		}

		// 改写必须保留当前事实版本中的硬约束（实体、数字）。
		var facts domain.FactSet
		for _, f := range p.Facts {
			if f.Version == current.FactVersion {
				facts = f
			}
		}
		if missing := model.MissingRetainedFacts(current.Text, newText, facts); len(missing) > 0 {
			return fmt.Errorf("%w: 改写丢失事实约束 %v，已拒绝保存", ErrValidation, missing)
		}

		next := len(c.Versions) + 1
		c.Versions = append(c.Versions, domain.TitleVersion{
			Version:       next,
			Text:          newText,
			Note:          "改写：" + instruction,
			FactVersion:   facts.Version,
			FactSnapshot:  facts,
			ScoreSnapshot: model.Score(newText, facts, db.ScoringRuleVersion),
			CreatedAt:     nowUTC(),
		})
		c.ActiveV = next
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

// RollbackCandidate 将候选的活动版本切回任意历史版本，历史本身不删除，可再次回切。
func (svc *Service) RollbackCandidate(projectID, candidateID string, version int) (domain.Project, error) {
	err := svc.store.Mutate(func(db *domain.DB) error {
		p, ok := db.Projects[projectID]
		if !ok {
			return fmt.Errorf("%w: 项目不存在", store.ErrNotFound)
		}
		c := findCandidate(p, candidateID)
		if c == nil {
			return fmt.Errorf("%w: 候选不存在", store.ErrNotFound)
		}
		exists := false
		for _, v := range c.Versions {
			if v.Version == version {
				exists = true
			}
		}
		if !exists {
			return fmt.Errorf("%w: 版本 v%d 不存在", store.ErrNotFound, version)
		}
		if c.ActiveV == version {
			return fmt.Errorf("%w: 当前已经是 v%d", ErrConflict, version)
		}
		c.ActiveV = version
		p.UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Project{}, err
	}
	return svc.store.ProjectSnapshot(projectID)
}

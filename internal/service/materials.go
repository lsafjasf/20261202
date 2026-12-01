package service

import (
	"fmt"
	"strings"

	"briefgen/internal/model"
	"briefgen/internal/store"
)

type CreateMaterialInput struct {
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Tags    []string `json:"tags"`
}

func (in *CreateMaterialInput) validate() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Title == "" {
		return fmt.Errorf("%w: 资料标题为必填", ErrValidation)
	}
	tags := make([]string, 0, len(in.Tags))
	for _, tag := range in.Tags {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	in.Tags = tags
	return nil
}

func (s *Service) ListMaterials() ([]model.Material, error) {
	var out []model.Material
	s.store.Read(func(db *store.DB) {
		out = append([]model.Material(nil), db.Materials...)
	})
	return out, nil
}

func (s *Service) CreateMaterial(in CreateMaterialInput) (model.Material, error) {
	if err := in.validate(); err != nil {
		return model.Material{}, err
	}
	var out model.Material
	err := s.store.WithLock(func(db *store.DB) error {
		now := nowUTC()
		mat := model.Material{
			ID:             s.store.NextID("mat"),
			Title:          in.Title,
			Summary:        in.Summary,
			Tags:           in.Tags,
			Status:         model.MaterialActive,
			CurrentVersion: "v1.0",
			Versions: []model.MaterialVersion{
				{Version: "v1.0", Note: "初始版本", CreatedAt: now},
			},
			CreatedAt: now,
			UpdatedAt: now,
		}
		db.Materials = append(db.Materials, mat)
		out = mat
		return nil
	})
	return out, err
}

// PublishVersion 发布新版本：记录版本历史，并把引用旧版本的建议标记为过期。
func (s *Service) PublishVersion(materialID, version, note string) (model.Material, error) {
	version = strings.TrimSpace(version)
	note = strings.TrimSpace(note)
	if version == "" {
		return model.Material{}, fmt.Errorf("%w: 版本号为必填", ErrValidation)
	}
	var out model.Material
	err := s.store.WithLock(func(db *store.DB) error {
		mat := findMaterial(db, materialID)
		if mat == nil {
			return ErrNotFound
		}
		oldVersion := mat.CurrentVersion
		if oldVersion == version {
			return fmt.Errorf("%w: 版本 %s 已存在", ErrConflict, version)
		}
		for _, v := range mat.Versions {
			if v.Version == version {
				return fmt.Errorf("%w: 版本 %s 已存在", ErrConflict, version)
			}
		}
		now := nowUTC()
		mat.Versions = append(mat.Versions, model.MaterialVersion{
			Version: version, Note: note, CreatedAt: now,
		})
		mat.CurrentVersion = version
		mat.UpdatedAt = now
		for i := range db.Briefings {
			markStaleByMaterial(&db.Briefings[i], mat.ID, oldVersion, version)
			db.Briefings[i].UpdatedAt = now
			db.Briefings[i].Events = append(db.Briefings[i].Events, model.BriefingEvent{
				At:     now,
				Reason: "material_version_changed",
				Detail: fmt.Sprintf("来源《%s》由 %s 升级为 %s，相关建议已标记过期", mat.Title, oldVersion, version),
			})
		}
		out = *mat
		return nil
	})
	return out, err
}

// SwitchVersion 切换资料当前版本：标记过期并重算所有引用该资料的简报。
func (s *Service) SwitchVersion(materialID, version string) (model.Material, error) {
	version = strings.TrimSpace(version)
	var out model.Material
	err := s.store.WithLock(func(db *store.DB) error {
		mat := findMaterial(db, materialID)
		if mat == nil {
			return ErrNotFound
		}
		found := false
		for _, v := range mat.Versions {
			if v.Version == version {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%w: 版本 %s 不存在", ErrValidation, version)
		}
		oldVersion := mat.CurrentVersion
		now := nowUTC()
		affected := make(map[string]bool)
		for i := range db.Briefings {
			b := &db.Briefings[i]
			if briefingReferences(b, mat.ID) {
				affected[b.ID] = true
				if oldVersion != version {
					markStaleByMaterial(b, mat.ID, oldVersion, version)
				}
			}
		}
		mat.CurrentVersion = version
		mat.UpdatedAt = now
		if oldVersion == version && len(affected) == 0 {
			out = *mat
			return nil
		}
		for i := range db.Briefings {
			b := &db.Briefings[i]
			if affected[b.ID] {
				s.recomputeLocked(db, b, "material_version_switch")
			}
		}
		out = *mat
		return nil
	})
	return out, err
}

// SetStatus 归档或撤回资料：标记引用建议过期；重算时该来源被排除。
func (s *Service) SetStatus(materialID, status string) (model.Material, error) {
	if status != model.MaterialActive && status != model.MaterialArchived && status != model.MaterialWithdrawn {
		return model.Material{}, fmt.Errorf("%w: 非法状态 %s", ErrValidation, status)
	}
	var out model.Material
	err := s.store.WithLock(func(db *store.DB) error {
		mat := findMaterial(db, materialID)
		if mat == nil {
			return ErrNotFound
		}
		if mat.Status == status {
			out = *mat
			return nil
		}
		now := nowUTC()
		mat.Status = status
		mat.UpdatedAt = now
		for i := range db.Briefings {
			b := &db.Briefings[i]
			if briefingReferences(b, mat.ID) {
				markStaleByStatus(b, mat.ID, status)
				b.UpdatedAt = now
				b.Events = append(b.Events, model.BriefingEvent{
					At:     now,
					Reason: "material_status_changed",
					Detail: fmt.Sprintf("来源《%s》状态变为 %s，相关建议已标记过期", mat.Title, status),
				})
			}
		}
		out = *mat
		return nil
	})
	return out, err
}

func briefingReferences(b *model.Briefing, materialID string) bool {
	for _, sug := range b.Suggestions {
		for _, ref := range sug.Sources {
			if ref.MaterialID == materialID {
				return true
			}
		}
	}
	return false
}

package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
	"csvquality/internal/quality"
)

type mappingEntryRequest struct {
	ColumnIndex int    `json:"columnIndex"`
	FieldID     string `json:"fieldId"`
	CreateName  string `json:"createName"`
	Type        string `json:"type"`
}

type commitMappingRequest struct {
	Entries []mappingEntryRequest `json:"entries"`
	Types   map[string]string     `json:"types"`
	Actor   string                `json:"actor"`
}

var allowedFieldTypes = map[string]bool{
	model.TypeString: true, model.TypeInteger: true, model.TypeNumber: true,
	model.TypeBoolean: true, model.TypeDate: true, model.TypeEmail: true, model.TypePhone: true,
}

func (s *Server) handleCommitMapping(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req commitMappingRequest
	if !decodeJSON(w, r, &req, 2<<20) {
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		if ds.Mapping == nil || ds.Revision == nil {
			return nil, httpError(http.StatusConflict, "数据集缺少当前映射或版本")
		}
		if len(req.Entries) == 0 {
			return nil, httpError(http.StatusBadRequest, "映射条目不能为空")
		}

		fieldByID := map[string]*model.Field{}
		for _, f := range ds.Fields {
			fieldByID[f.ID] = f
		}
		columnValues := revisionColumnValues(ds.Revision)

		newEntries := make([]model.MappingEntry, len(ds.Revision.Header))
		for i, col := range ds.Revision.Header {
			newEntries[i] = model.MappingEntry{ColumnIndex: i, ColumnName: col}
		}
		usedFields := map[string]bool{}
		var bindingChanges []map[string]any
		var typeMigrations []map[string]any

		for _, e := range req.Entries {
			if e.ColumnIndex < 0 || e.ColumnIndex >= len(newEntries) {
				return nil, httpError(http.StatusBadRequest, "列序号越界："+itoa(e.ColumnIndex))
			}
			colName := ds.Revision.Header[e.ColumnIndex]
			fieldID := strings.TrimSpace(e.FieldID)
			if fieldID == "" && strings.TrimSpace(e.CreateName) != "" {
				ftype := normalizeFieldType(e.Type)
				if ftype == "" {
					ftype = csvx.InferType(columnValues[e.ColumnIndex], quality.DefaultMissingTokens)
				}
				f := &model.Field{
					ID:          quality.NewID("fld"),
					Name:        strings.TrimSpace(e.CreateName),
					Type:        ftype,
					AutoCreated: true,
					CreatedAt:   now,
					UpdatedAt:   now,
				}
				ds.Fields = append(ds.Fields, f)
				fieldByID[f.ID] = f
				fieldID = f.ID
				st.AddAudit(model.AuditEvent{
					At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
					Action: "field_create", TargetType: "field", TargetID: f.ID,
					Summary: "新建稳定字段「" + f.Name + "」（类型 " + f.Type + "）并绑定列「" + colName + "」",
					Detail:  map[string]any{"fieldId": f.ID, "name": f.Name, "type": f.Type, "column": colName},
				})
			}
			if fieldID != "" {
				f, ok := fieldByID[fieldID]
				if !ok {
					return nil, httpError(http.StatusBadRequest, "稳定字段不存在："+fieldID)
				}
				if usedFields[fieldID] {
					return nil, httpError(http.StatusBadRequest, "字段「"+f.Name+"」被绑定到多个 CSV 列")
				}
				usedFields[fieldID] = true
				newEntries[e.ColumnIndex].FieldID = fieldID
				oldField := mappingEntryField(ds.Mapping, e.ColumnIndex)
				if oldField != fieldID {
					bindingChanges = append(bindingChanges, map[string]any{
						"column": colName, "columnIndex": e.ColumnIndex,
						"fromField": oldField, "toField": fieldID, "fieldName": f.Name,
					})
				}
				if newType, ok := req.Types[fieldID]; ok {
					applyTypeMigration(f, newType, now, &typeMigrations, st, ds, r, req.Actor)
				} else if t := normalizeFieldType(e.Type); t != "" && t != f.Type {
					applyTypeMigration(f, t, now, &typeMigrations, st, ds, r, req.Actor)
				}
			}
		}
		for fieldID, newType := range req.Types {
			f, ok := fieldByID[fieldID]
			if !ok {
				return nil, httpError(http.StatusBadRequest, "类型迁移目标字段不存在："+fieldID)
			}
			if usedFields[fieldID] {
				continue // handled with the entry above
			}
			applyTypeMigration(f, newType, now, &typeMigrations, st, ds, r, req.Actor)
		}

		newVersion := ds.Mapping.Version + 1
		ds.Mapping = &model.Mapping{
			Version:     newVersion,
			RevisionID:  ds.Revision.ID,
			CommittedAt: now,
			Entries:     newEntries,
		}

		rec := quality.Run(ds, now, "mapping", false)
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "mapping_commit", TargetType: "mapping", TargetID: ds.ID,
			Summary: "提交字段映射 v" + itoa(newVersion) + "：绑定变化 " + itoa(len(bindingChanges)) + " 处、类型迁移 " + itoa(len(typeMigrations)) + " 处；增量重跑 " + itoa(rec.Reran) + " 条规则、复用 " + itoa(rec.Reused) + " 条",
			Detail: map[string]any{
				"mappingVersion": newVersion,
				"bindingChanges": bindingChanges,
				"typeMigrations": typeMigrations,
				"reranRules":     rec.Reran,
				"reusedRules":    rec.Reused,
			},
		})
		return map[string]any{"mapping": ds.Mapping, "run": rec, "dataset": detailView(ds, s.model.Name())}, nil
	})
}

type updateFieldRequest struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Actor string `json:"actor"`
}

func (s *Server) handleUpdateField(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	fieldID := r.PathValue("fieldId")
	var req updateFieldRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		var field *model.Field
		for _, f := range ds.Fields {
			if f.ID == fieldID {
				field = f
				break
			}
		}
		if field == nil {
			return nil, httpError(http.StatusNotFound, "稳定字段不存在："+fieldID)
		}
		changes := map[string]any{}
		if strings.TrimSpace(req.Name) != "" && req.Name != field.Name {
			changes["nameFrom"] = field.Name
			changes["nameTo"] = req.Name
			field.Name = strings.TrimSpace(req.Name)
		}
		if t := normalizeFieldType(req.Type); t != "" && t != field.Type {
			changes["typeFrom"] = field.Type
			changes["typeTo"] = t
			field.Type = t
		}
		field.UpdatedAt = now
		if len(changes) == 0 {
			return map[string]any{"field": field, "run": nil, "message": "字段无变化"}, nil
		}
		rec := quality.Run(ds, now, "field", false)
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "field_update", TargetType: "field", TargetID: field.ID,
			Summary: "更新稳定字段「" + field.Name + "」：" + formatChanges(changes) + "；仅重跑受影响规则 " + itoa(rec.Reran) + " 条",
			Detail:  changes,
		})
		return map[string]any{"field": field, "run": rec}, nil
	})
}

func applyTypeMigration(f *model.Field, newType string, now time.Time, migrations *[]map[string]any, st *model.State, ds *model.Dataset, r *http.Request, actor string) {
	newType = normalizeFieldType(newType)
	if newType == "" || newType == f.Type {
		return
	}
	old := f.Type
	f.Type = newType
	f.UpdatedAt = now
	*migrations = append(*migrations, map[string]any{"fieldId": f.ID, "fieldName": f.Name, "from": old, "to": newType})
	st.AddAudit(model.AuditEvent{
		At: now, DatasetID: ds.ID, Actor: actorFrom(r, actor),
		Action: "field_type_migration", TargetType: "field", TargetID: f.ID,
		Summary: "字段「" + f.Name + "」类型迁移：" + old + " → " + newType + "（稳定字段标识 " + f.ID + " 不变）",
		Detail:  map[string]any{"fieldId": f.ID, "fromType": old, "toType": newType},
	})
}

func normalizeFieldType(t string) string {
	t = strings.TrimSpace(strings.ToLower(t))
	if allowedFieldTypes[t] {
		return t
	}
	return ""
}

func formatChanges(changes map[string]any) string {
	parts := []string{}
	if v, ok := changes["nameFrom"]; ok {
		parts = append(parts, "名称 "+fmt.Sprint(v)+" → "+fmt.Sprint(changes["nameTo"]))
	}
	if v, ok := changes["typeFrom"]; ok {
		parts = append(parts, "类型 "+fmt.Sprint(v)+" → "+fmt.Sprint(changes["typeTo"]))
	}
	return strings.Join(parts, "；")
}

// revisionColumnValues returns each column's raw values aligned by index.
func revisionColumnValues(rev *model.Revision) [][]string {
	out := make([][]string, len(rev.Header))
	for _, row := range rev.Rows {
		for i := 0; i < len(rev.Header); i++ {
			v := ""
			if i < len(row.Cells) {
				v = row.Cells[i]
			}
			out[i] = append(out[i], v)
		}
	}
	return out
}

func mappingEntryField(m *model.Mapping, columnIndex int) string {
	if m == nil {
		return ""
	}
	for _, e := range m.Entries {
		if e.ColumnIndex == columnIndex {
			return e.FieldID
		}
	}
	return ""
}

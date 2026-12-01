package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
	"csvquality/internal/quality"
)

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.readJSON(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"rules": ds.Rules, "runStates": ds.RunStates}, nil
	})
}

type createRuleRequest struct {
	Name     string           `json:"name"`
	Kind     string           `json:"kind"`
	FieldIDs []string         `json:"fieldIds"`
	Config   model.RuleConfig `json:"config"`
	Actor    string           `json:"actor"`
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req createRuleRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		req.Kind = strings.TrimSpace(req.Kind)
		if !validKind(req.Kind) {
			return nil, httpError(http.StatusBadRequest, "未知规则类型："+req.Kind)
		}
		if strings.TrimSpace(req.Name) == "" {
			return nil, httpError(http.StatusBadRequest, "规则名称不能为空")
		}
		if err := validateRuleBinding(ds, req.Kind, req.FieldIDs, req.Config); err != nil {
			return nil, err
		}
		cfg := withRuleDefaults(req.Kind, req.Config, ds, req.FieldIDs)
		rule := &model.Rule{
			ID:        quality.NewID("rule"),
			Kind:      req.Kind,
			Name:      strings.TrimSpace(req.Name),
			Version:   1,
			Enabled:   true,
			Builtin:   false,
			FieldIDs:  append([]string{}, req.FieldIDs...),
			Config:    cfg,
			CreatedAt: now,
			UpdatedAt: now,
		}
		ds.Rules = append(ds.Rules, rule)
		rec := quality.Run(ds, now, "rule", false)
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "rule_create", TargetType: "rule", TargetID: rule.ID,
			Summary: "新建规则「" + rule.Name + "」（" + kindLabel(rule.Kind) + "）v1，首次执行重跑 " + itoa(rec.Reran) + " 条",
			Detail:  map[string]any{"ruleId": rule.ID, "kind": rule.Kind, "version": 1, "fieldIds": rule.FieldIDs},
		})
		return map[string]any{"rule": rule, "run": rec}, nil
	})
}

type updateRuleRequest struct {
	Name     *string           `json:"name"`
	Enabled  *bool             `json:"enabled"`
	FieldIDs *[]string         `json:"fieldIds"`
	Config   *model.RuleConfig `json:"config"`
	Actor    string            `json:"actor"`
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ruleID := r.PathValue("ruleId")
	var req updateRuleRequest
	if !decodeJSON(w, r, &req, 1<<20) {
		return
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		var rule *model.Rule
		for _, candidate := range ds.Rules {
			if candidate.ID == ruleID {
				rule = candidate
				break
			}
		}
		if rule == nil {
			return nil, httpError(http.StatusNotFound, "规则不存在："+ruleID)
		}

		versionBumped := false
		changeDetail := map[string]any{}
		fromVersion := rule.Version

		if req.Name != nil {
			name := strings.TrimSpace(*req.Name)
			if name == "" {
				return nil, httpError(http.StatusBadRequest, "规则名称不能为空")
			}
			if name != rule.Name {
				changeDetail["nameFrom"] = rule.Name
				changeDetail["nameTo"] = name
				rule.Name = name
				versionBumped = true
			}
		}
		if req.FieldIDs != nil {
			if err := validateFieldIDs(ds, *req.FieldIDs); err != nil {
				return nil, err
			}
			if !sameStringSet(rule.FieldIDs, *req.FieldIDs) {
				changeDetail["fieldIdsChanged"] = true
				rule.FieldIDs = append([]string{}, (*req.FieldIDs)...)
				versionBumped = true
			}
		}
		if req.Config != nil {
			if err := validateRuleConfig(rule.Kind, *req.Config); err != nil {
				return nil, err
			}
			if !configEqual(rule.Config, *req.Config) {
				changeDetail["configChanged"] = true
				rule.Config = withRuleDefaults(rule.Kind, *req.Config, ds, rule.FieldIDs)
				versionBumped = true
			}
		}
		toggled := false
		if req.Enabled != nil && *req.Enabled != rule.Enabled {
			rule.Enabled = *req.Enabled
			toggled = true
		}

		if versionBumped {
			rule.Version++
			rule.UpdatedAt = now
		}

		rec := quality.Run(ds, now, "rule", false)
		if versionBumped {
			st.AddAudit(model.AuditEvent{
				At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
				Action: "rule_update", TargetType: "rule", TargetID: rule.ID,
				Summary: "规则「" + rule.Name + "」版本 v" + itoa(fromVersion) + " → v" + itoa(rule.Version) + "；仅重跑受影响规则（本次重跑 " + itoa(rec.Reran) + " 条、复用 " + itoa(rec.Reused) + " 条）",
				Detail:  map[string]any{"ruleId": rule.ID, "fromVersion": fromVersion, "toVersion": rule.Version, "changes": changeDetail, "reranRules": rec.Reran, "reusedRules": rec.Reused},
			})
		} else if toggled {
			state := "启用"
			if !rule.Enabled {
				state = "停用"
			}
			st.AddAudit(model.AuditEvent{
				At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
				Action: "rule_toggle", TargetType: "rule", TargetID: rule.ID,
				Summary: "规则「" + rule.Name + "」已" + state,
				Detail:  map[string]any{"ruleId": rule.ID, "enabled": rule.Enabled},
			})
		}
		return map[string]any{"rule": rule, "run": rec}, nil
	})
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ruleID := r.PathValue("ruleId")
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		idx := -1
		for i, candidate := range ds.Rules {
			if candidate.ID == ruleID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, httpError(http.StatusNotFound, "规则不存在："+ruleID)
		}
		rule := ds.Rules[idx]
		if rule.Builtin {
			return nil, httpError(http.StatusBadRequest, "内置规则不可删除，可在规则列表中停用")
		}
		ds.Rules = append(ds.Rules[:idx], ds.Rules[idx+1:]...)
		for key, iss := range ds.Issues {
			if iss.RuleID == ruleID {
				delete(ds.Issues, key)
			}
		}
		delete(ds.RunStates, ruleID)
		st.AddAudit(model.AuditEvent{
			At: s.now(), DatasetID: ds.ID, Actor: actorFrom(r, ""),
			Action: "rule_delete", TargetType: "rule", TargetID: ruleID,
			Summary: "删除自定义规则「" + rule.Name + "」及其问题",
			Detail:  map[string]any{"ruleId": ruleID, "kind": rule.Kind},
		})
		return map[string]any{"ok": true}, nil
	})
}

type runRequest struct {
	Force   bool   `json:"force"`
	Trigger string `json:"trigger"`
	Actor   string `json:"actor"`
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req runRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	_ = json.NewDecoder(r.Body).Decode(&req)
	trigger := req.Trigger
	if trigger == "" {
		trigger = "manual"
	}
	now := s.now()
	s.mutate(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		rec := quality.Run(ds, now, trigger, req.Force)
		note := "增量检查：重跑 " + itoa(rec.Reran) + " 条、复用 " + itoa(rec.Reused) + " 条"
		if req.Force {
			note = "强制全量重跑：" + itoa(rec.Reran) + " 条规则全部重新执行"
		}
		st.AddAudit(model.AuditEvent{
			At: now, DatasetID: ds.ID, Actor: actorFrom(r, req.Actor),
			Action: "run", TargetType: "dataset", TargetID: ds.ID,
			Summary: note + "，当前问题 " + itoa(rec.TotalIssues) + " 个",
			Detail:  map[string]any{"trigger": trigger, "force": req.Force, "reranRules": rec.Reran, "reusedRules": rec.Reused, "skippedRules": rec.Skipped, "totalIssues": rec.TotalIssues},
		})
		return map[string]any{"run": rec, "plan": quality.Plan(ds)}, nil
	})
}

func (s *Server) handleRunPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.readJSON(w, r, func(st *model.State) (any, error) {
		ds, err := datasetFromState(st, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"plan": quality.Plan(ds)}, nil
	})
}

func validKind(kind string) bool {
	switch kind {
	case model.KindMissing, model.KindDuplicate, model.KindFormat, model.KindOutlier:
		return true
	}
	return false
}

func kindLabel(kind string) string {
	switch kind {
	case model.KindMissing:
		return "缺失值"
	case model.KindDuplicate:
		return "重复记录"
	case model.KindFormat:
		return "格式异常"
	case model.KindOutlier:
		return "疑似异常数值"
	}
	return kind
}

func validateFieldIDs(ds *model.Dataset, ids []string) error {
	known := map[string]bool{}
	for _, f := range ds.Fields {
		known[f.ID] = true
	}
	for _, fid := range ids {
		if !known[fid] {
			return httpError(http.StatusBadRequest, "绑定的稳定字段不存在："+fid)
		}
	}
	return nil
}

func validateRuleBinding(ds *model.Dataset, kind string, fieldIDs []string, cfg model.RuleConfig) error {
	if err := validateFieldIDs(ds, fieldIDs); err != nil {
		return err
	}
	return validateRuleConfig(kind, cfg)
}

func validateRuleConfig(kind string, cfg model.RuleConfig) error {
	switch kind {
	case model.KindFormat:
		switch cfg.FormatType {
		case model.TypeEmail, model.TypePhone, model.TypeDate, model.TypeInteger,
			model.TypeNumber, model.TypeBoolean, "regex":
		default:
			return httpError(http.StatusBadRequest, "格式类型不合法："+cfg.FormatType)
		}
		if cfg.FormatType == "regex" && strings.TrimSpace(cfg.Pattern) != "" {
			if _, err := csvx.CompilePattern(cfg.Pattern); err != nil {
				return httpError(http.StatusBadRequest, "正则表达式无效："+err.Error())
			}
		}
	case model.KindOutlier:
		if cfg.Method != "" && cfg.Method != "iqr" && cfg.Method != "zscore" {
			return httpError(http.StatusBadRequest, "离群检测方法只支持 iqr 或 zscore")
		}
		if cfg.Sensitivity < 0 {
			return httpError(http.StatusBadRequest, "灵敏度不能为负数")
		}
	}
	return nil
}

func withRuleDefaults(kind string, cfg model.RuleConfig, ds *model.Dataset, fieldIDs []string) model.RuleConfig {
	switch kind {
	case model.KindMissing:
		if len(cfg.MissingTokens) == 0 {
			cfg.MissingTokens = append([]string{}, quality.DefaultMissingTokens...)
		}
	case model.KindDuplicate:
		if len(cfg.KeyFieldIDs) == 0 && len(fieldIDs) == 0 {
			// whole-row duplicate
		}
	case model.KindFormat:
		if cfg.FormatType == "" {
			if len(fieldIDs) == 1 {
				for _, f := range ds.Fields {
					if f.ID == fieldIDs[0] {
						cfg.FormatType = f.Type
						break
					}
				}
			}
			if cfg.FormatType == "" {
				cfg.FormatType = "regex"
			}
		}
		if cfg.FormatType == model.TypeDate && cfg.DateLayout == "" {
			cfg.DateLayout = "2006-01-02"
		}
	case model.KindOutlier:
		if cfg.Method == "" {
			cfg.Method = "iqr"
		}
		if cfg.Sensitivity <= 0 {
			if cfg.Method == "zscore" {
				cfg.Sensitivity = quality.DefaultZSensitivity
			} else {
				cfg.Sensitivity = quality.DefaultIQRSensitivity
			}
		}
	}
	return cfg
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, v := range a {
		m[v]++
	}
	for _, v := range b {
		m[v]--
		if m[v] < 0 {
			return false
		}
	}
	return true
}

func configEqual(a, b model.RuleConfig) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}

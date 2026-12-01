package cache

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"semanticcache/internal/knowledge"
	"semanticcache/internal/semantic"
	"semanticcache/internal/store"
)

// SimilarityThreshold 语义命中阈值：四维全部匹配且相似度达到该值才命中。
const SimilarityThreshold = 0.55

// Service 组合存储、知识索引与 mock 模型，提供缓存问答与分层淘汰。
type Service struct {
	store *store.Store
	know  *knowledge.Knowledge
}

// New 创建缓存服务。
func New(st *store.Store, know *knowledge.Knowledge) *Service {
	return &Service{store: st, know: know}
}

// Answer 处理一次问答请求，返回命中或新生成的结果。
func (s *Service) Answer(req store.QueryRequest) (*store.QueryResponse, error) {
	if req.TenantID == "" || req.UserID == "" || req.Question == "" {
		return nil, fmt.Errorf("tenantId, userId and question are required")
	}
	if req.ModelVersion == "" || req.IndexID == "" {
		return nil, fmt.Errorf("modelVersion and indexId are required")
	}
	if !s.know.HasModel(req.ModelVersion) {
		return nil, fmt.Errorf("model version %q is not available in local mock", req.ModelVersion)
	}
	meta, err := s.know.IndexVersion(req.IndexID)
	if err != nil {
		return nil, err
	}
	user, err := s.know.User(req.UserID)
	if err != nil {
		return nil, err
	}
	if user.TenantID != req.TenantID {
		return nil, fmt.Errorf("user %s does not belong to tenant %s", req.UserID, req.TenantID)
	}

	reqScopes := store.SortedScopes(req.PermScopes)
	norm := semantic.Normalize(req.Question)
	qVec := semantic.Embed(norm)
	now := time.Now().UTC()

	// 显式重新生成：跳过查找，但保留审计轨迹。
	if req.Regenerate {
		return s.generateAndCache(req, norm, qVec, meta.Version, reqScopes, now, true)
	}

	best, bestScore, missReasons := s.match(req.TenantID, req.ModelVersion, req.IndexID, meta.Version, reqScopes, norm, qVec)
	if best != nil {
		if err := s.store.RecordHit(best.ID, now); err != nil {
			return nil, err
		}
		reason := fmt.Sprintf(
			"租户 %s 内，规范化问题语义相似度 %.2f（阈值 %.2f），且模型版本 %s、知识索引 %s@%s、权限范围 %v 全部一致",
			req.TenantID, bestScore, SimilarityThreshold, best.ModelVersion, best.IndexID, best.IndexVersion, best.PermScopes,
		)
		ev := store.AuditEvent{
			ID: newID(), At: now, Kind: "hit", TenantID: req.TenantID, UserID: req.UserID,
			Question: req.Question, NormQuestion: norm, ModelVersion: req.ModelVersion,
			IndexID: req.IndexID, IndexVersion: meta.Version, PermScopes: reqScopes,
			CacheID: best.ID, Score: bestScore, Reason: reason,
		}
		if err := s.store.AppendAudit(ev); err != nil {
			return nil, err
		}
		return &store.QueryResponse{
			FromCache: true, CacheID: best.ID, HitReason: reason, Score: bestScore,
			Answer: best.Answer, Citations: append([]store.Citation(nil), best.Citations...),
			ModelVersion: best.ModelVersion, IndexID: best.IndexID, IndexVersion: best.IndexVersion,
			PermScopes: append([]string(nil), best.PermScopes...), CreatedAt: best.CreatedAt,
		}, nil
	}

	resp, err := s.generateAndCache(req, norm, qVec, meta.Version, reqScopes, now, false)
	if err != nil {
		return nil, err
	}
	resp.MissReasons = missReasons
	detail := ""
	for i, r := range missReasons {
		if i > 0 {
			detail += " | "
		}
		detail += r
	}
	ev := store.AuditEvent{
		ID: newID(), At: now, Kind: "miss", TenantID: req.TenantID, UserID: req.UserID,
		Question: req.Question, NormQuestion: norm, ModelVersion: req.ModelVersion,
		IndexID: req.IndexID, IndexVersion: meta.Version, PermScopes: reqScopes,
		Reason: "无满足四维匹配条件的缓存条目", Detail: detail,
	}
	if err := s.store.AppendAudit(ev); err != nil {
		return nil, err
	}
	return resp, nil
}

// match 执行租户硬隔离 + 模型/索引/权限/语义四维匹配，返回最佳条目与全部未命中原因。
func (s *Service) match(tenantID, modelVersion, indexID, indexVersion string, reqScopes []string, normQuestion string, qVec []float64) (*store.CacheEntry, float64, []string) {
	entries := s.store.ListEntries()
	var best *store.CacheEntry
	bestScore := 0.0
	reasons := []string{}
	candidates := 0

	for _, e := range entries {
		// 租户硬隔离：上一租户的答案绝不能复用于当前请求。
		if e.TenantID != tenantID {
			continue
		}
		candidates++
		var fails []string
		if e.ModelVersion != modelVersion {
			fails = append(fails, fmt.Sprintf("缓存 %s 模型版本 %s ≠ 请求 %s（版本变化即失效）", e.ID, e.ModelVersion, modelVersion))
		}
		if e.IndexID != indexID || e.IndexVersion != indexVersion {
			fails = append(fails, fmt.Sprintf("缓存 %s 索引 %s@%s ≠ 请求 %s@%s（索引版本变化即失效）", e.ID, e.IndexID, e.IndexVersion, indexID, indexVersion))
		}
		if !store.IsSubset(e.PermScopes, reqScopes) {
			fails = append(fails, fmt.Sprintf("缓存 %s 权限范围 %v 不是请求权限 %v 的子集（禁止越权复用）", e.ID, e.PermScopes, reqScopes))
		}
		score := semantic.Similarity(qVec, e.Vector, normQuestion, e.NormQuestion)
		if score < SimilarityThreshold {
			fails = append(fails, fmt.Sprintf("缓存 %s 语义相似度 %.2f 低于阈值 %.2f", e.ID, score, SimilarityThreshold))
		}
		if len(fails) > 0 {
			reasons = append(reasons, fails...)
			continue
		}
		if score > bestScore {
			bestScore = score
			best = e
		}
	}

	if best == nil {
		if candidates == 0 {
			reasons = append([]string{fmt.Sprintf("租户 %s 下不存在任何缓存条目（其他租户缓存被硬隔离，不可见）", tenantID)}, reasons...)
		}
		return nil, 0, reasons
	}
	return best, bestScore, nil
}

func (s *Service) generateAndCache(req store.QueryRequest, norm string, qVec []float64, indexVersion string, reqScopes []string, now time.Time, regenerate bool) (*store.QueryResponse, error) {
	answer, citations, usedScopes := s.know.Generate(req.IndexID, norm, reqScopes)
	entryScopes := usedScopes
	if len(entryScopes) == 0 {
		// 无引用答案不携带可越权信息，但仍要求权限范围完全一致才可复用。
		entryScopes = append([]string(nil), reqScopes...)
	}
	entry := &store.CacheEntry{
		ID: newID(), TenantID: req.TenantID, Question: req.Question, NormQuestion: norm,
		Vector: qVec, ModelVersion: req.ModelVersion, IndexID: req.IndexID, IndexVersion: indexVersion,
		PermScopes: entryScopes, Answer: answer, Citations: citations,
		CreatedAt: now, LastHitAt: now,
	}
	if err := s.store.PutEntry(entry); err != nil {
		return nil, err
	}
	if regenerate {
		ev := store.AuditEvent{
			ID: newID(), At: now, Kind: "regenerate", TenantID: req.TenantID, UserID: req.UserID,
			Question: req.Question, NormQuestion: norm, ModelVersion: req.ModelVersion,
			IndexID: req.IndexID, IndexVersion: indexVersion, PermScopes: reqScopes,
			CacheID: entry.ID, Reason: "用户要求重新生成，已跳过缓存并写入新条目，引用随结果保留",
		}
		if err := s.store.AppendAudit(ev); err != nil {
			return nil, err
		}
	}
	return &store.QueryResponse{
		FromCache: false, CacheID: entry.ID, Answer: entry.Answer,
		Citations:    append([]store.Citation(nil), citations...),
		ModelVersion: entry.ModelVersion, IndexID: entry.IndexID, IndexVersion: entry.IndexVersion,
		PermScopes: append([]string(nil), entryScopes...), CreatedAt: entry.CreatedAt,
	}, nil
}

// Invalidate 分层淘汰：仅清理受影响缓存，未受影响条目保留并记录原因。
func (s *Service) Invalidate(req store.InvalidateRequest) (*store.InvalidateResult, error) {
	if req.TenantID == "" {
		return nil, fmt.Errorf("tenantId is required for layered invalidation")
	}
	req.PermScopes = store.SortedScopes(req.PermScopes)
	entries := s.store.ListEntries()
	result := &store.InvalidateResult{Requested: req}
	var removeIDs []string
	now := time.Now().UTC()

	for _, e := range entries {
		item := store.InvalidateItem{
			CacheID: e.ID, TenantID: e.TenantID, IndexID: e.IndexID, IndexVersion: e.IndexVersion,
			ModelVersion: e.ModelVersion, PermScopes: append([]string(nil), e.PermScopes...),
		}
		if e.TenantID != req.TenantID {
			item.Removed = false
			item.Reason = "属于其他租户，分层淘汰不跨租户，保留"
			result.Items = append(result.Items, item)
			continue
		}
		var why []string
		if req.ModelVersion != "" && e.ModelVersion == req.ModelVersion {
			why = append(why, fmt.Sprintf("模型版本 %s 已变更", e.ModelVersion))
		}
		if req.IndexID != "" && e.IndexID == req.IndexID {
			if req.IndexVersion == "" || e.IndexVersion == req.IndexVersion {
				why = append(why, fmt.Sprintf("索引 %s@%s 受影响", e.IndexID, e.IndexVersion))
			}
		}
		if len(req.PermScopes) > 0 {
			hit := intersect(e.PermScopes, req.PermScopes)
			if len(hit) > 0 {
				why = append(why, fmt.Sprintf("权限范围 %v 被收紧，存在交集 %v", e.PermScopes, hit))
			}
		}
		if len(why) > 0 {
			item.Removed = true
			item.Reason = joinReasons(why)
			removeIDs = append(removeIDs, e.ID)
			result.Removed++
		} else {
			item.Removed = false
			item.Reason = "模型、索引版本与权限范围均不在受影响范围内，保留"
			result.Kept++
		}
		result.Items = append(result.Items, item)
	}

	if len(removeIDs) > 0 {
		if _, err := s.store.Remove(removeIDs); err != nil {
			return nil, err
		}
	}
	ev := store.AuditEvent{
		ID: newID(), At: now, Kind: "invalidate", TenantID: req.TenantID,
		ModelVersion: req.ModelVersion, IndexID: req.IndexID, IndexVersion: req.IndexVersion,
		PermScopes: req.PermScopes,
		Reason:     fmt.Sprintf("分层淘汰完成：清理 %d 条，保留 %d 条；操作原因：%s", result.Removed, result.Kept, req.Reason),
		Detail:     invalidateDetail(result.Items),
	}
	if err := s.store.AppendAudit(ev); err != nil {
		return nil, err
	}
	return result, nil
}

func intersect(a, b []string) []string {
	set := map[string]bool{}
	for _, v := range b {
		set[v] = true
	}
	var out []string
	for _, v := range a {
		if set[v] {
			out = append(out, v)
		}
	}
	return out
}

func joinReasons(rs []string) string {
	out := ""
	for i, r := range rs {
		if i > 0 {
			out += "；"
		}
		out += r
	}
	return out
}

func invalidateDetail(items []store.InvalidateItem) string {
	out := ""
	for _, item := range items {
		action := "保留"
		if item.Removed {
			action = "清理"
		}
		if out != "" {
			out += " | "
		}
		out += fmt.Sprintf("%s %s：%s", action, item.CacheID, item.Reason)
	}
	return out
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

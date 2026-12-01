package store

import "time"

// CacheEntry 是一条语义缓存记录。
type CacheEntry struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	Question     string     `json:"question"`
	NormQuestion string     `json:"normQuestion"`
	Vector       []float64  `json:"vector"`
	ModelVersion string     `json:"modelVersion"`
	IndexID      string     `json:"indexId"`
	IndexVersion string     `json:"indexVersion"`
	PermScopes   []string   `json:"permScopes"`
	Answer       string     `json:"answer"`
	Citations    []Citation `json:"citations"`
	Hits         int        `json:"hits"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastHitAt    time.Time  `json:"lastHitAt"`
}

// Citation 保留答案引用，缓存复用时必须原样返回。
type Citation struct {
	DocID   string   `json:"docId"`
	Title   string   `json:"title"`
	Scopes  []string `json:"scopes"`
	Snippet string   `json:"snippet"`
}

// AuditEvent 记录命中、未命中与失效原因。
type AuditEvent struct {
	ID           string    `json:"id"`
	At           time.Time `json:"at"`
	Kind         string    `json:"kind"` // hit | miss | invalidate | regenerate
	TenantID     string    `json:"tenantId"`
	UserID       string    `json:"userId"`
	Question     string    `json:"question"`
	NormQuestion string    `json:"normQuestion,omitempty"`
	ModelVersion string    `json:"modelVersion,omitempty"`
	IndexID      string    `json:"indexId,omitempty"`
	IndexVersion string    `json:"indexVersion,omitempty"`
	PermScopes   []string  `json:"permScopes,omitempty"`
	CacheID      string    `json:"cacheId,omitempty"`
	Score        float64   `json:"score,omitempty"`
	Reason       string    `json:"reason"`
	Detail       string    `json:"detail,omitempty"`
}

// QueryRequest 是问答请求。
type QueryRequest struct {
	TenantID     string   `json:"tenantId"`
	UserID       string   `json:"userId"`
	Question     string   `json:"question"`
	ModelVersion string   `json:"modelVersion"`
	IndexID      string   `json:"indexId"`
	PermScopes   []string `json:"permScopes"`
	Regenerate   bool     `json:"regenerate"`
}

// QueryResponse 返回答案与缓存命中信息。
type QueryResponse struct {
	FromCache    bool       `json:"fromCache"`
	CacheID      string     `json:"cacheId,omitempty"`
	HitReason    string     `json:"hitReason,omitempty"`
	Score        float64    `json:"score,omitempty"`
	Answer       string     `json:"answer"`
	Citations    []Citation `json:"citations"`
	ModelVersion string     `json:"modelVersion"`
	IndexID      string     `json:"indexId"`
	IndexVersion string     `json:"indexVersion"`
	PermScopes   []string   `json:"permScopes"`
	CreatedAt    time.Time  `json:"createdAt"`
	MissReasons  []string   `json:"missReasons,omitempty"`
}

// InvalidateRequest 分层淘汰请求；字段为空表示该维度不限定。
type InvalidateRequest struct {
	TenantID     string   `json:"tenantId"`
	IndexID      string   `json:"indexId,omitempty"`
	IndexVersion string   `json:"indexVersion,omitempty"`
	ModelVersion string   `json:"modelVersion,omitempty"`
	PermScopes   []string `json:"permScopes,omitempty"`
	Reason       string   `json:"reason"`
}

// InvalidateResult 汇报淘汰结果与每条缓存的失效原因。
type InvalidateResult struct {
	Requested InvalidateRequest `json:"requested"`
	Removed   int               `json:"removed"`
	Kept      int               `json:"kept"`
	Items     []InvalidateItem  `json:"items"`
}

// InvalidateItem 描述单条缓存被保留或淘汰的原因。
type InvalidateItem struct {
	CacheID      string   `json:"cacheId"`
	TenantID     string   `json:"tenantId"`
	IndexID      string   `json:"indexId"`
	IndexVersion string   `json:"indexVersion"`
	ModelVersion string   `json:"modelVersion"`
	PermScopes   []string `json:"permScopes"`
	Removed      bool     `json:"removed"`
	Reason       string   `json:"reason"`
}

// Document 知识索引中的文档。
type Document struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Scopes  []string `json:"scopes"`
	Content string   `json:"content"`
}

// KnowledgeFile 是 JSON 知识文件的结构。
type KnowledgeFile struct {
	Indexes       map[string]IndexMeta  `json:"indexes"`
	Users         map[string]UserMeta   `json:"users"`
	Docs          map[string][]Document `json:"docs"`
	ModelVersions map[string]string     `json:"modelVersions"`
}

// IndexMeta 描述知识索引及其当前版本。
type IndexMeta struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// UserMeta 描述用户归属租户与权限范围。
type UserMeta struct {
	Name     string   `json:"name"`
	TenantID string   `json:"tenantId"`
	Scopes   []string `json:"scopes"`
}

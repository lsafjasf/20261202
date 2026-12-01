// Package store 用 JSON 文件持久化内容审批聚合，并提供乐观并发控制与字段级冲突信息。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"contentapproval/internal/ai"
	"contentapproval/internal/model"
)

var (
	// ErrNotFound 表示文章不存在。
	ErrNotFound = errors.New("article not found")
)

// ValidationError 表示请求内容不合法（HTTP 400）。
type ValidationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Message }

// StatusError 表示当前审批状态不允许该操作（HTTP 409）。
type StatusError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *StatusError) Error() string { return e.Message }

// FieldConflict 描述一个字段在并发期间的三方取值（基线 / 客户端 / 服务器）。
type FieldConflict struct {
	Key           string         `json:"key"`
	Label         string         `json:"label"`
	Kind          string         `json:"kind"`   // title|paragraph|reviews|status
	Change        string         `json:"change"` // both|client|server
	ParagraphID   string         `json:"paragraphId,omitempty"`
	Base          string         `json:"base,omitempty"`
	Client        string         `json:"client,omitempty"`
	Server        string         `json:"server,omitempty"`
	BaseCount     int            `json:"baseCount,omitempty"`
	ServerCount   int            `json:"serverCount,omitempty"`
	ServerReviews []model.Review `json:"serverReviews,omitempty"`
	BaseStatus    string         `json:"baseStatus,omitempty"`
	ServerStatus  string         `json:"serverStatus,omitempty"`
}

// Conflict 是乐观锁失败时返回的字段级冲突载荷（HTTP 409）。
type Conflict struct {
	BaseRevision     int64           `json:"baseRevision"`
	CurrentRevision  int64           `json:"currentRevision"`
	BaseVersionNo    int             `json:"baseVersionNo"`
	CurrentVersionNo int             `json:"currentVersionNo"`
	Fields           []FieldConflict `json:"fields"`
	Article          *model.Article  `json:"article"`
}

// ContentInput 是编辑保存 / 提交的正文载荷。
type ContentInput struct {
	Title        string            `json:"title"`
	Paragraphs   []model.Paragraph `json:"paragraphs"`
	BaseRevision int64             `json:"baseRevision"`
	Author       string            `json:"author"`
	Note         string            `json:"note"`
}

// CreateInput 是新建文章载荷。
type CreateInput struct {
	Title      string            `json:"title"`
	Paragraphs []model.Paragraph `json:"paragraphs"`
	Owner      string            `json:"owner"`
}

// ReviewInput 是审批操作载荷。
type ReviewInput struct {
	Action       string         `json:"action"`
	Comment      string         `json:"comment"`
	Reviewer     string         `json:"reviewer"`
	Anchors      []model.Anchor `json:"anchors"`
	BaseRevision int64          `json:"baseRevision"`
}

// Summary 是文章列表项。
type Summary struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Status         string    `json:"status"`
	Owner          string    `json:"owner"`
	VersionNo      int       `json:"versionNo"`
	Revision       int64     `json:"revision"`
	ReviewCount    int       `json:"reviewCount"`
	LatestAction   string    `json:"latestAction,omitempty"`
	LatestReviewAt time.Time `json:"latestReviewAt,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Store 是 JSON 文件存储，所有方法串行化并在每次变更后原子落盘。
type Store struct {
	mu   sync.Mutex
	path string
	db   *model.DB
}

// Open 打开数据文件；文件不存在时写入内置演示数据。
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.db = SeedDB()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var db model.DB
	if err := json.Unmarshal(data, &db); err != nil {
		return nil, fmt.Errorf("解析数据文件 %s 失败: %w", path, err)
	}
	if db.Articles == nil {
		db.Articles = []*model.Article{}
	}
	s.db = &db
	return s, nil
}

// OpenEmpty 打开（或创建）空库，主要用于测试。
func OpenEmpty(path string) (*Store, error) {
	s := &Store{path: path, db: &model.DB{Articles: []*model.Article{}}}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// ResetSeed 用内置演示数据覆盖当前库。
func (s *Store) ResetSeed() (*model.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = SeedDB()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneDB(s.db), nil
}

// List 返回文章摘要列表，按更新时间倒序。
func (s *Store) List() []Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Summary, 0, len(s.db.Articles))
	for _, a := range s.db.Articles {
		sum := Summary{
			ID: a.ID, Title: a.Title, Status: a.Status, Owner: a.Owner,
			VersionNo: a.VersionNo, Revision: a.Revision,
			ReviewCount: len(a.Reviews), UpdatedAt: a.UpdatedAt,
		}
		if n := len(a.Reviews); n > 0 {
			last := a.Reviews[n-1]
			sum.LatestAction = last.Action
			sum.LatestReviewAt = last.CreatedAt
		}
		out = append(out, sum)
	}
	// 简单稳定排序：更新时间倒序，ID 兜底。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if out[j].UpdatedAt.After(out[j-1].UpdatedAt) ||
				(out[j].UpdatedAt.Equal(out[j-1].UpdatedAt) && out[j].ID > out[j-1].ID) {
				out[j], out[j-1] = out[j-1], out[j]
			} else {
				break
			}
		}
	}
	return out
}

// Get 返回文章深拷贝。
func (s *Store) Get(id string) (*model.Article, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findByIDLocked(id)
	if a == nil {
		return nil, ErrNotFound
	}
	return cloneArticle(a), nil
}

// Create 新建文章并写入首个 create 版本。
func (s *Store) Create(in CreateInput) (*model.Article, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, &ValidationError{Code: "title_required", Message: "文章标题不能为空"}
	}
	owner := strings.TrimSpace(in.Owner)
	if owner == "" {
		owner = "编辑"
	}
	paras := normalizeParagraphs(in.Paragraphs, s)
	now := time.Now()
	a := &model.Article{
		ID:         s.newIDLocked("art"),
		Title:      title,
		Paragraphs: paras,
		Status:     model.StatusDraft,
		Owner:      owner,
		Revision:   1,
		VersionNo:  1,
		Versions: []model.Version{{
			No: 1, Revision: 1, Kind: model.VersionCreate,
			Title: title, Paragraphs: cloneParagraphs(paras),
			Author: owner, CreatedAt: now,
		}},
		Reviews:   []model.Review{},
		Analyses:  map[string]model.Analysis{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.db.Articles = append(s.db.Articles, a)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneArticle(a), nil
}

// SaveContent 保存正文（kind=save）或提交审批（kind=submit，并生成 Mock 分析）。
// 基础修订号过期时返回 *Conflict（不写入）。
func (s *Store) SaveContent(id string, in ContentInput, submit bool) (*model.Article, *Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findByIDLocked(id)
	if a == nil {
		return nil, nil, ErrNotFound
	}
	if a.Status == model.StatusApproved {
		return nil, nil, &StatusError{
			Code: "status_locked", Message: "文章已通过审批并归档；如需修改请先在版本历史中回退到旧版本",
		}
	}
	if in.BaseRevision != 0 && in.BaseRevision != a.Revision {
		return nil, s.buildConflictLocked(a, in.BaseRevision, &in), nil
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, nil, &ValidationError{Code: "title_required", Message: "文章标题不能为空"}
	}
	paras := normalizeParagraphs(in.Paragraphs, s)
	author := strings.TrimSpace(in.Author)
	if author == "" {
		author = a.Owner
	}
	now := time.Now()
	contentChanged := !sameContent(title, paras, a.Title, a.Paragraphs)

	if submit {
		// 提交始终生成不可变 submit 版本（即使正文与上一版相同），
		// 保证审阅动作有明确版本可指、修订号推进，并发基线可判定。
		prev := previousVersion(a)
		a.VersionNo++
		a.Revision++
		v := model.Version{
			No: a.VersionNo, Revision: a.Revision, Kind: model.VersionSubmit,
			Title: title, Paragraphs: cloneParagraphs(paras),
			Note: firstNonEmpty(strings.TrimSpace(in.Note), "提交审批"), Author: author, CreatedAt: now,
		}
		a.Versions = append(a.Versions, v)
		a.Title = title
		a.Paragraphs = cloneParagraphs(paras)
		analysis := ai.Analyze(v, prev)
		a.Analyses[strconv.Itoa(v.No)] = analysis
		a.Status = model.StatusSubmitted
	} else if contentChanged {
		a.VersionNo++
		a.Revision++
		v := model.Version{
			No: a.VersionNo, Revision: a.Revision, Kind: model.VersionSave,
			Title: title, Paragraphs: cloneParagraphs(paras),
			Note: strings.TrimSpace(in.Note), Author: author, CreatedAt: now,
		}
		a.Versions = append(a.Versions, v)
		a.Title = title
		a.Paragraphs = cloneParagraphs(paras)
	}
	a.UpdatedAt = now
	if err := s.persistLocked(); err != nil {
		return nil, nil, err
	}
	return cloneArticle(a), nil, nil
}

// AddReview 记录一次审批操作（通过/退回/要求补充），保留意见、版本与锚点。
func (s *Store) AddReview(id string, in ReviewInput) (*model.Review, *Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findByIDLocked(id)
	if a == nil {
		return nil, nil, ErrNotFound
	}
	if a.Status != model.StatusSubmitted {
		return nil, nil, &StatusError{
			Code:    "invalid_status",
			Message: fmt.Sprintf("当前状态为「%s」，只有待审阅（submitted）文章可以提交审批结果", statusLabel(a.Status)),
		}
	}
	action := strings.TrimSpace(in.Action)
	if !validAction(action) {
		return nil, nil, &ValidationError{Code: "invalid_action", Message: "审批动作必须是 approve / return / supplement"}
	}
	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		return nil, nil, &ValidationError{Code: "comment_required", Message: "请填写审批意见后再提交"}
	}
	reviewer := strings.TrimSpace(in.Reviewer)
	if reviewer == "" {
		reviewer = "审阅人"
	}
	if in.BaseRevision != 0 && in.BaseRevision != a.Revision {
		return nil, s.buildConflictLocked(a, in.BaseRevision, nil), nil
	}
	now := time.Now()
	a.Revision++
	r := model.Review{
		ID:        s.newIDLocked("rev"),
		Action:    action,
		Comment:   comment,
		Reviewer:  reviewer,
		VersionNo: a.VersionNo,
		Revision:  a.Revision,
		Anchors:   normalizeAnchors(in.Anchors, s),
		CreatedAt: now,
	}
	a.Reviews = append(a.Reviews, r)
	switch action {
	case model.ActionApprove:
		a.Status = model.StatusApproved
	case model.ActionReturn:
		a.Status = model.StatusReturned
	case model.ActionSupplement:
		a.Status = model.StatusSupplement
	}
	a.UpdatedAt = now
	if err := s.persistLocked(); err != nil {
		return nil, nil, err
	}
	return cloneReview(&r), nil, nil
}

// Rollback 基于目标旧版本快照生成一个新的 rollback 版本；历史版本全部保留。
func (s *Store) Rollback(id string, targetNo int, baseRevision int64, author, note string) (*model.Article, *Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.findByIDLocked(id)
	if a == nil {
		return nil, nil, ErrNotFound
	}
	if baseRevision != 0 && baseRevision != a.Revision {
		return nil, s.buildConflictLocked(a, baseRevision, nil), nil
	}
	var target *model.Version
	for i := range a.Versions {
		if a.Versions[i].No == targetNo {
			target = &a.Versions[i]
			break
		}
	}
	if target == nil {
		return nil, nil, &ValidationError{Code: "version_not_found", Message: fmt.Sprintf("版本 v%d 不存在", targetNo)}
	}
	if target.No == a.VersionNo {
		return nil, nil, &ValidationError{Code: "already_current", Message: "该版本就是当前版本，无需回退"}
	}
	who := strings.TrimSpace(author)
	if who == "" {
		who = a.Owner
	}
	n := strings.TrimSpace(note)
	if n == "" {
		n = fmt.Sprintf("回退到 v%d 的内容快照", targetNo)
	}
	now := time.Now()
	a.VersionNo++
	a.Revision++
	v := model.Version{
		No: a.VersionNo, Revision: a.Revision, Kind: model.VersionRollback,
		Title: target.Title, Paragraphs: cloneParagraphs(target.Paragraphs),
		Note: n, Author: who, BasedOn: targetNo, CreatedAt: now,
	}
	a.Versions = append(a.Versions, v)
	a.Title = target.Title
	a.Paragraphs = cloneParagraphs(target.Paragraphs)
	// 回退产生新的草稿修订，需要重新走提交与审批，避免状态与内容不一致。
	a.Status = model.StatusDraft
	a.UpdatedAt = now
	if err := s.persistLocked(); err != nil {
		return nil, nil, err
	}
	return cloneArticle(a), nil, nil
}

// ResetSeed 见 ResetSeed；保留一个导出别名供 handler 语义清晰。
func (s *Store) Reset() (*model.DB, error) { return s.ResetSeed() }

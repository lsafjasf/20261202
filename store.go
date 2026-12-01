package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	errNotFound = errors.New("resource not found")
	errConflict = errors.New("conflicting operation")
)

// Store 以单个 JSON 文件保存全部课程状态，进程内用读写锁保证并发安全。
type Store struct {
	mu        sync.RWMutex
	path      string
	courses   map[string]*Course
	chapters  map[string]*Chapter
	questions map[string]*Question
	hashIdx   map[string]map[string]bool // courseID -> question hash 集合，用于去重
	papers    map[string]*Paper
}

func NewStore(path string) *Store {
	return &Store{
		path:      path,
		courses:   map[string]*Course{},
		chapters:  map[string]*Chapter{},
		questions: map[string]*Question{},
		hashIdx:   map[string]map[string]bool{},
		papers:    map[string]*Paper{},
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(b)
}

// Load 读取 JSON 状态文件；文件不存在时初始化为空状态。
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var st stateFile
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("parse state file: %w", err)
	}
	for _, c := range st.Courses {
		s.courses[c.ID] = c
		for _, ch := range c.Chapters {
			s.chapters[ch.ID] = ch
		}
	}
	for _, q := range st.Questions {
		s.questions[q.ID] = q
		if s.hashIdx[q.CourseID] == nil {
			s.hashIdx[q.CourseID] = map[string]bool{}
		}
		s.hashIdx[q.CourseID][q.Hash] = true
	}
	for _, p := range st.Papers {
		s.papers[p.ID] = p
	}
	return nil
}

// save 调用方必须已持有写锁。先写临时文件再 rename，保证原子落盘。
func (s *Store) saveLocked() error {
	st := stateFile{UpdatedAt: time.Now().UTC()}
	for _, c := range s.courses {
		st.Courses = append(st.Courses, c)
	}
	sort.Slice(st.Courses, func(i, j int) bool { return st.Courses[i].CreatedAt.Before(st.Courses[j].CreatedAt) })
	for _, q := range s.questions {
		st.Questions = append(st.Questions, q)
	}
	sort.Slice(st.Questions, func(i, j int) bool { return st.Questions[i].CreatedAt.Before(st.Questions[j].CreatedAt) })
	for _, p := range s.papers {
		st.Papers = append(st.Papers, p)
	}
	sort.Slice(st.Papers, func(i, j int) bool { return st.Papers[i].CreatedAt.Before(st.Papers[j].CreatedAt) })

	data, err := json.MarshalIndent(&st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) getCourseLocked(id string) (*Course, error) {
	c, ok := s.courses[id]
	if !ok {
		return nil, fmt.Errorf("%w: course %s", errNotFound, id)
	}
	return c, nil
}

func (s *Store) findChapterLocked(courseID, chapterID string) (*Course, *Chapter, error) {
	c, err := s.getCourseLocked(courseID)
	if err != nil {
		return nil, nil, err
	}
	for _, ch := range c.Chapters {
		if ch.ID == chapterID {
			return c, ch, nil
		}
	}
	return nil, nil, fmt.Errorf("%w: chapter %s", errNotFound, chapterID)
}

// ---------- 课程 / 章节 ----------

func (s *Store) CreateCourse(title string) (*Course, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("course title is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	c := &Course{ID: newID("course"), Title: title, CreatedAt: now, UpdatedAt: now}
	s.courses[c.ID] = c
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Store) ListCourses() []*Course {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Course, 0, len(s.courses))
	for _, c := range s.courses {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) GetCourse(id string) (*Course, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getCourseLocked(id)
}

func (s *Store) AddChapter(courseID, title, content string) (*Chapter, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("chapter title is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.getCourseLocked(courseID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	ch := &Chapter{ID: newID("chap"), Title: title, Content: content, Version: 1, UpdatedAt: now}
	c.Chapters = append(c.Chapters, ch)
	c.UpdatedAt = now
	s.chapters[ch.ID] = ch
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return ch, nil
}

// ChapterUpdateResult 汇总一次章节更新带来的连锁影响。
type ChapterUpdateResult struct {
	Chapter              *Chapter `json:"chapter"`
	InvalidatedQuestions []string `json:"invalidatedQuestions"`
	StalePapers          []string `json:"stalePapers"`
}

// UpdateChapter 修改章节内容：版本号 +1，绑定旧版本的题目失效，
// 引用这些题目的试卷统一标记为 stale。
func (s *Store) UpdateChapter(courseID, chapterID, title, content string) (*ChapterUpdateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ch, err := s.findChapterLocked(courseID, chapterID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(title) != "" {
		ch.Title = strings.TrimSpace(title)
	}
	ch.Content = content
	ch.Version++
	ch.UpdatedAt = time.Now().UTC()
	c.UpdatedAt = ch.UpdatedAt

	res := &ChapterUpdateResult{Chapter: ch}
	invalid := map[string]bool{}
	for _, q := range s.questions {
		if q.ChapterID == chapterID && q.Valid && q.ChapterVersion != ch.Version {
			q.Valid = false
			q.InvalidReason = fmt.Sprintf("章节《%s》已更新到 v%d，题目基于 v%d", ch.Title, ch.Version, q.ChapterVersion)
			q.UpdatedAt = ch.UpdatedAt
			invalid[q.ID] = true
			res.InvalidatedQuestions = append(res.InvalidatedQuestions, q.ID)
		}
	}
	sort.Strings(res.InvalidatedQuestions)

	res.StalePapers = s.markPapersStaleLocked(ch.UpdatedAt)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return res, nil
}

// markPapersStaleLocked 重新评估所有试卷：题目失效、被删除或章节版本漂移都会使试卷过期。
func (s *Store) markPapersStaleLocked(now time.Time) []string {
	staleSet := map[string]bool{}
	for _, p := range s.papers {
		var reasons []string
		for _, qid := range p.QuestionIDs {
			q, ok := s.questions[qid]
			if !ok {
				reasons = append(reasons, fmt.Sprintf("题目 %s 已被删除", qid))
				continue
			}
			if !q.Valid {
				reasons = append(reasons, fmt.Sprintf("题目 %s 已失效", qid))
			}
			if ver, ok := p.ChapterVersions[q.ChapterID]; ok && ver != q.ChapterVersion {
				reasons = append(reasons, fmt.Sprintf("章节版本从 v%d 漂移到 v%d", ver, q.ChapterVersion))
			}
		}
		if len(reasons) > 0 && !p.Stale {
			p.Stale = true
			p.UpdatedAt = now
			staleSet[p.ID] = true
		}
		if len(reasons) > 0 {
			p.StaleReasons = reasons
		}
	}
	out := make([]string, 0, len(staleSet))
	for id := range staleSet {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ---------- 题目 ----------

type QuestionFilter struct {
	CourseID       string
	ChapterID      string
	IncludeInvalid bool
}

func (s *Store) ListQuestions(f QuestionFilter) []*Question {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*Question
	for _, q := range s.questions {
		if f.CourseID != "" && q.CourseID != f.CourseID {
			continue
		}
		if f.ChapterID != "" && q.ChapterID != f.ChapterID {
			continue
		}
		if !f.IncludeInvalid && !q.Valid {
			continue
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) GetQuestion(id string) (*Question, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q, ok := s.questions[id]
	if !ok {
		return nil, fmt.Errorf("%w: question %s", errNotFound, id)
	}
	return q, nil
}

// QuestionEdit 教师手动修改题目时可调整的字段。
type QuestionEdit struct {
	Type        QuestionType `json:"type"`
	Stem        string       `json:"stem"`
	Options     []string     `json:"options"`
	Answer      []int        `json:"answer"`
	Explanation string       `json:"explanation"`
}

// UpdateQuestion 教师改题：重新校验答案唯一性与题型合法性，并重算去重哈希。
func (s *Store) UpdateQuestion(id string, edit QuestionEdit) (*Question, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.questions[id]
	if !ok {
		return nil, fmt.Errorf("%w: question %s", errNotFound, id)
	}
	ch, ok := s.chapters[q.ChapterID]
	if !ok {
		return nil, fmt.Errorf("%w: chapter %s", errNotFound, q.ChapterID)
	}
	if err := validateQuestionPayload(edit.Type, edit.Stem, edit.Options, edit.Answer); err != nil {
		return nil, err
	}
	newHash := questionHash(q.CourseID, q.ChapterID, edit.Type, edit.Stem, edit.Options)
	for h := range s.hashIdx[q.CourseID] {
		if h == newHash {
			if h == q.Hash {
				break // 哈希未变化，属于自身
			}
			return nil, fmt.Errorf("%w: 与课程内已有题目重复", errConflict)
		}
	}
	if newHash != q.Hash {
		delete(s.hashIdx[q.CourseID], q.Hash)
		s.hashIdx[q.CourseID][newHash] = true
	}

	q.Type = edit.Type
	q.Stem = strings.TrimSpace(edit.Stem)
	q.Options = edit.Options
	q.Answer = edit.Answer
	q.Explanation = strings.TrimSpace(edit.Explanation)
	q.Hash = newHash
	q.UpdatedAt = time.Now().UTC()
	// 手工修订后若仍与当前章节版本一致，可恢复有效状态。
	if q.ChapterVersion == ch.Version {
		q.Valid = true
		q.InvalidReason = ""
	}
	s.markPapersStaleLocked(q.UpdatedAt)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return q, nil
}

// DeleteQuestion 教师删除不合格题目，引用它的试卷同步标记 stale。
func (s *Store) DeleteQuestion(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.questions[id]
	if !ok {
		return fmt.Errorf("%w: question %s", errNotFound, id)
	}
	delete(s.questions, id)
	if set := s.hashIdx[q.CourseID]; set != nil {
		delete(set, q.Hash)
	}
	s.markPapersStaleLocked(time.Now().UTC())
	return s.saveLocked()
}

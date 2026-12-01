package factcheck

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("fact has unresolved source conflicts")
	ErrInvalidInput  = errors.New("invalid input")
	ErrSourceMissing = errors.New("source not found")
)

type SourceRevision struct {
	Claim     string    `json:"claim"`
	Quote     string    `json:"quote"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Source struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	URL       string           `json:"url"`
	Kind      string           `json:"kind"`
	Claim     string           `json:"claim"`
	Quote     string           `json:"quote"`
	Version   int              `json:"version"`
	AddedAt   time.Time        `json:"addedAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
	Revisions []SourceRevision `json:"revisions,omitempty"`
}

type EvidenceGroup struct {
	Key           string    `json:"key"`
	Value         string    `json:"value"`
	SourceIDs     []string  `json:"sourceIds"`
	SourceCount   int       `json:"sourceCount"`
	OfficialCount int       `json:"officialCount"`
	LastUpdated   time.Time `json:"lastUpdated"`
}

type Confirmation struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	Note string    `json:"note,omitempty"`
}

type FactEvent struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Message string    `json:"message"`
	Actor   string    `json:"actor"`
	At      time.Time `json:"at"`
}

type Fact struct {
	ID                string          `json:"id"`
	Category          string          `json:"category"`
	Value             string          `json:"value"`
	Span              Span            `json:"span"`
	Context           string          `json:"context"`
	Confidence        float64         `json:"confidence"`
	Model             string          `json:"model"`
	Status            string          `json:"status"`
	Level             string          `json:"level"`
	RiskNote          string          `json:"riskNote"`
	Conflict          bool            `json:"conflict"`
	ConflictCount     int             `json:"conflictCount"`
	Sources           []Source        `json:"sources"`
	Evidence          []EvidenceGroup `json:"evidence"`
	Confirmation      *Confirmation   `json:"confirmation,omitempty"`
	InvalidatedAt     *time.Time      `json:"invalidatedAt,omitempty"`
	InvalidatedReason string          `json:"invalidatedReason,omitempty"`
	History           []FactEvent     `json:"history"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

type Release struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Editor    string    `json:"editor"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Facts     []Fact    `json:"facts"`
}

type Stats struct {
	Total       int `json:"total"`
	Unverified  int `json:"unverified"`
	Confirmed   int `json:"confirmed"`
	Invalidated int `json:"invalidated"`
	Conflicts   int `json:"conflicts"`
	HighRisk    int `json:"highRisk"`
}

type ReleaseSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Editor    string    `json:"editor"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Stats     Stats     `json:"stats"`
	Progress  int       `json:"progress"`
}

type View struct {
	Release
	Stats    Stats `json:"stats"`
	Progress int   `json:"progress"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	model Model
	items []Release
}

func NewStore(path string, model Model) (*Store, error) {
	store := &Store{path: path, model: model}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.items = []Release{}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read data file: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		s.items = []Release{}
		return nil
	}
	if err := json.Unmarshal(data, &s.items); err != nil {
		return fmt.Errorf("decode data file: %w", err)
	}
	if s.items == nil {
		s.items = []Release{}
	}
	return nil
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	data, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return fmt.Errorf("encode data: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".releases-*.json")
	if err != nil {
		return fmt.Errorf("create temp data file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp data file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp data file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp data file: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace data file: %w", err)
	}
	return nil
}

func (s *Store) List() []ReleaseSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ReleaseSummary, 0, len(s.items))
	for _, release := range s.items {
		stats, progress := summarize(&release)
		result = append(result, ReleaseSummary{
			ID:        release.ID,
			Title:     release.Title,
			Editor:    release.Editor,
			CreatedAt: release.CreatedAt,
			UpdatedAt: release.UpdatedAt,
			Stats:     stats,
			Progress:  progress,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *Store) Get(id string) (View, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	release, ok := s.findLocked(id)
	if !ok {
		return View{}, ErrNotFound
	}
	return makeView(release), nil
}

func (s *Store) Create(ctx context.Context, title, body, editor string) (View, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	editor = strings.TrimSpace(editor)
	if body == "" {
		return View{}, fmt.Errorf("%w: body is required", ErrInvalidInput)
	}
	if editor == "" {
		editor = "值班编辑"
	}
	if title == "" {
		title = fallbackTitle(body)
	}
	drafts, err := s.model.Extract(ctx, body)
	if err != nil {
		return View{}, fmt.Errorf("extract facts: %w", err)
	}
	now := nowUTC()
	release := Release{
		ID:        newID("rel"),
		Title:     title,
		Body:      body,
		Editor:    editor,
		CreatedAt: now,
		UpdatedAt: now,
		Facts:     make([]Fact, 0, len(drafts)),
	}
	for _, draft := range drafts {
		release.Facts = append(release.Facts, Fact{
			ID:         newID("fact"),
			Category:   draft.Category,
			Value:      draft.Value,
			Span:       draft.Span,
			Context:    draft.Context,
			Confidence: draft.Confidence,
			Model:      draft.Model,
			Status:     StatusUnverified,
			Level:      initialLevel(draft.Category),
			RiskNote:   initialRiskNote(draft.Category),
			Sources:    []Source{},
			Evidence:   []EvidenceGroup{},
			History: []FactEvent{{
				ID:      newID("evt"),
				Type:    "extracted",
				Message: "本地 Mock 模型标记为待核对" + CategoryLabel(draft.Category),
				Actor:   "本地 Mock 模型",
				At:      now,
			}},
			UpdatedAt: now,
		})
	}
	if len(release.Facts) > 0 {
		release.Facts[0].History = append(release.Facts[0].History, FactEvent{
			ID:      newID("evt"),
			Type:    "release_note",
			Message: fmt.Sprintf("本稿共抽取 %d 条待核对事实，原文位置已保留", len(release.Facts)),
			Actor:   "系统",
			At:      now,
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, release)
	if err := s.saveLocked(); err != nil {
		return View{}, err
	}
	return makeView(&release), nil
}

func (s *Store) Confirm(releaseID, factID, editor, note string) (View, error) {
	editor = strings.TrimSpace(editor)
	if editor == "" {
		return View{}, fmt.Errorf("%w: editor is required", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	release, ok := s.findLocked(releaseID)
	if !ok {
		return View{}, ErrNotFound
	}
	fact, ok := findFact(release, factID)
	if !ok {
		return View{}, ErrNotFound
	}
	if fact.Conflict {
		return View{}, ErrConflict
	}
	now := nowUTC()
	fact.Status = StatusConfirmed
	fact.Confirmation = &Confirmation{By: editor, At: now, Note: strings.TrimSpace(note)}
	fact.InvalidatedAt = nil
	fact.InvalidatedReason = ""
	fact.UpdatedAt = now
	release.UpdatedAt = now
	fact.History = append(fact.History, FactEvent{
		ID:      newID("evt"),
		Type:    "confirmed",
		Message: fmt.Sprintf("%s 确认事实无误", editor),
		Actor:   editor,
		At:      now,
	})
	s.recalculate(fact)
	if err := s.saveLocked(); err != nil {
		return View{}, err
	}
	return makeView(release), nil
}

type SourceInput struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Kind  string `json:"kind"`
	Claim string `json:"claim"`
	Quote string `json:"quote"`
}

func (s *Store) AddSource(releaseID, factID string, input SourceInput, actor string) (View, error) {
	input, err := normalizeSourceInput(input)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	release, ok := s.findLocked(releaseID)
	if !ok {
		return View{}, ErrNotFound
	}
	fact, ok := findFact(release, factID)
	if !ok {
		return View{}, ErrNotFound
	}
	now := nowUTC()
	if strings.TrimSpace(input.Claim) == "" {
		input.Claim = fact.Value
	}
	source := Source{
		ID:        newID("src"),
		Name:      input.Name,
		URL:       input.URL,
		Kind:      input.Kind,
		Claim:     input.Claim,
		Quote:     input.Quote,
		Version:   1,
		AddedAt:   now,
		UpdatedAt: now,
	}
	fact.Sources = append(fact.Sources, source)
	fact.UpdatedAt = now
	release.UpdatedAt = now
	fact.History = append(fact.History, FactEvent{
		ID:      newID("evt"),
		Type:    "source_added",
		Message: fmt.Sprintf("%s 补充来源「%s」，主张「%s」", actor, source.Name, source.Claim),
		Actor:   actor,
		At:      now,
	})
	s.invalidateForEvidenceChange(fact, actor, now, "补充了新来源")
	s.recalculate(fact)
	s.addRecalcEvents(fact, actor, now)
	if err := s.saveLocked(); err != nil {
		return View{}, err
	}
	return makeView(release), nil
}

func (s *Store) UpdateSource(releaseID, factID, sourceID string, input SourceInput, actor string) (View, error) {
	input, err := normalizeSourceInput(input)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	release, ok := s.findLocked(releaseID)
	if !ok {
		return View{}, ErrNotFound
	}
	fact, ok := findFact(release, factID)
	if !ok {
		return View{}, ErrNotFound
	}
	source, ok := findSource(fact, sourceID)
	if !ok {
		return View{}, ErrSourceMissing
	}
	now := nowUTC()
	source.Revisions = append(source.Revisions, SourceRevision{
		Claim:     source.Claim,
		Quote:     source.Quote,
		UpdatedAt: source.UpdatedAt,
	})
	source.Name = input.Name
	source.URL = input.URL
	source.Kind = input.Kind
	source.Claim = input.Claim
	if strings.TrimSpace(source.Claim) == "" {
		source.Claim = fact.Value
	}
	source.Quote = input.Quote
	source.Version++
	source.UpdatedAt = now
	fact.UpdatedAt = now
	release.UpdatedAt = now
	fact.History = append(fact.History, FactEvent{
		ID:      newID("evt"),
		Type:    "source_updated",
		Message: fmt.Sprintf("%s 更新来源「%s」至 v%d，主张「%s」", actor, source.Name, source.Version, source.Claim),
		Actor:   actor,
		At:      now,
	})
	s.invalidateForEvidenceChange(fact, actor, now, "来源引用被更新")
	s.recalculate(fact)
	s.addRecalcEvents(fact, actor, now)
	if err := s.saveLocked(); err != nil {
		return View{}, err
	}
	return makeView(release), nil
}

func (s *Store) DeleteSource(releaseID, factID, sourceID, actor string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, ok := s.findLocked(releaseID)
	if !ok {
		return View{}, ErrNotFound
	}
	fact, ok := findFact(release, factID)
	if !ok {
		return View{}, ErrNotFound
	}
	index := -1
	for i := range fact.Sources {
		if fact.Sources[i].ID == sourceID {
			index = i
			break
		}
	}
	if index < 0 {
		return View{}, ErrSourceMissing
	}
	now := nowUTC()
	name := fact.Sources[index].Name
	fact.Sources = append(fact.Sources[:index], fact.Sources[index+1:]...)
	fact.UpdatedAt = now
	release.UpdatedAt = now
	fact.History = append(fact.History, FactEvent{
		ID:      newID("evt"),
		Type:    "source_deleted",
		Message: fmt.Sprintf("%s 移除来源「%s」", actor, name),
		Actor:   actor,
		At:      now,
	})
	s.invalidateForEvidenceChange(fact, actor, now, "来源被移除")
	s.recalculate(fact)
	s.addRecalcEvents(fact, actor, now)
	if err := s.saveLocked(); err != nil {
		return View{}, err
	}
	return makeView(release), nil
}

func (s *Store) invalidateForEvidenceChange(fact *Fact, actor string, now time.Time, reason string) {
	if fact.Status != StatusConfirmed {
		return
	}
	previous := fact.Confirmation
	fact.Status = StatusInvalidated
	fact.InvalidatedAt = &now
	fact.InvalidatedReason = reason
	message := "证据发生变化，原确认已失效"
	if previous != nil {
		message = fmt.Sprintf("证据发生变化，%s 于 %s 的确认已失效", previous.By, previous.At.Local().Format("2006-01-02 15:04"))
	}
	fact.History = append(fact.History, FactEvent{
		ID:      newID("evt"),
		Type:    "invalidated",
		Message: message,
		Actor:   actor,
		At:      now,
	})
}

func (s *Store) recalculate(fact *Fact) {
	groups := mergeEvidence(fact.Sources)
	fact.Evidence = groups
	fact.ConflictCount = len(groups)
	fact.Conflict = len(groups) > 1
	fact.Level, fact.RiskNote = assessLevel(fact, groups)
}

func (s *Store) addRecalcEvents(fact *Fact, actor string, now time.Time) {
	if fact.Conflict {
		fact.History = append(fact.History, FactEvent{
			ID:      newID("evt"),
			Type:    "conflict",
			Message: fmt.Sprintf("重新计算后仍有 %d 组冲突证据，风险等级为%s", fact.ConflictCount, levelLabel(fact.Level)),
			Actor:   actor,
			At:      now,
		})
	}
}

func (s *Store) findLocked(id string) (*Release, bool) {
	for i := range s.items {
		if s.items[i].ID == id {
			return &s.items[i], true
		}
	}
	return nil, false
}

func findFact(release *Release, id string) (*Fact, bool) {
	for i := range release.Facts {
		if release.Facts[i].ID == id {
			return &release.Facts[i], true
		}
	}
	return nil, false
}

func findSource(fact *Fact, id string) (*Source, bool) {
	for i := range fact.Sources {
		if fact.Sources[i].ID == id {
			return &fact.Sources[i], true
		}
	}
	return nil, false
}

func normalizeSourceInput(input SourceInput) (SourceInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.URL = strings.TrimSpace(input.URL)
	input.Kind = strings.TrimSpace(input.Kind)
	input.Claim = strings.TrimSpace(input.Claim)
	input.Quote = strings.TrimSpace(input.Quote)
	if input.Name == "" {
		return SourceInput{}, fmt.Errorf("%w: source name is required", ErrInvalidInput)
	}
	if input.Kind == "" {
		input.Kind = "media"
	}
	switch input.Kind {
	case "official", "media", "internal", "other":
	default:
		input.Kind = "other"
	}
	if len(input.Quote) > 1000 {
		return SourceInput{}, fmt.Errorf("%w: quote is too long", ErrInvalidInput)
	}
	return input, nil
}

func mergeEvidence(sources []Source) []EvidenceGroup {
	groups := make(map[string]*EvidenceGroup)
	order := make([]string, 0)
	for _, source := range sources {
		key := normalizeClaim(source.Claim)
		group, ok := groups[key]
		if !ok {
			group = &EvidenceGroup{Key: key, Value: source.Claim}
			groups[key] = group
			order = append(order, key)
		}
		group.SourceIDs = append(group.SourceIDs, source.ID)
		group.SourceCount++
		if source.Kind == "official" || source.Kind == "internal" {
			group.OfficialCount++
		}
		if source.UpdatedAt.After(group.LastUpdated) {
			group.LastUpdated = source.UpdatedAt
		}
	}
	result := make([]EvidenceGroup, 0, len(groups))
	for _, key := range order {
		result = append(result, *groups[key])
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].SourceCount == result[j].SourceCount {
			return result[i].OfficialCount > result[j].OfficialCount
		}
		return result[i].SourceCount > result[j].SourceCount
	})
	return result
}

func normalizeClaim(claim string) string {
	claim = strings.ToLower(strings.TrimSpace(claim))
	replacer := strings.NewReplacer(
		" ", "", "\t", "", "\n", "", ",", "", "，", "",
		"。", "", ".", "", "％", "%", "：", ":", "；", ";",
	)
	return replacer.Replace(claim)
}

func assessLevel(fact *Fact, groups []EvidenceGroup) (string, string) {
	if fact.Status == StatusConfirmed {
		return LevelLow, "编辑已确认，当前证据一致"
	}
	if fact.Status == StatusInvalidated && !fact.Conflict {
		return LevelMedium, "证据已变化，需重新确认"
	}
	if fact.Conflict {
		officialSplit := false
		for _, group := range groups {
			if group.OfficialCount > 0 {
				officialSplit = true
				break
			}
		}
		if len(groups) >= 3 || officialSplit || isCriticalCategory(fact.Category) {
			return LevelHigh, fmt.Sprintf("%d 组证据相互冲突，需优先处理", len(groups))
		}
		return LevelMedium, fmt.Sprintf("%d 组证据存在分歧", len(groups))
	}
	if len(fact.Sources) == 0 {
		if isCriticalCategory(fact.Category) {
			return LevelHigh, "尚无来源，且属于高风险事实类型"
		}
		return LevelMedium, "尚无佐证来源"
	}
	return LevelMedium, "已有来源，等待编辑确认"
}

func isCriticalCategory(category string) bool {
	return category == CategoryNumber || category == CategoryQuote || category == CategoryCompany
}

func initialLevel(category string) string {
	if isCriticalCategory(category) {
		return LevelHigh
	}
	return LevelMedium
}

func initialRiskNote(category string) string {
	if isCriticalCategory(category) {
		return "尚未核验，且属于高风险事实类型"
	}
	return "尚未核验"
}

func levelLabel(level string) string {
	switch level {
	case LevelHigh:
		return "高"
	case LevelMedium:
		return "中"
	default:
		return "低"
	}
}

func summarize(release *Release) (Stats, int) {
	stats := Stats{Total: len(release.Facts)}
	for _, fact := range release.Facts {
		switch fact.Status {
		case StatusConfirmed:
			stats.Confirmed++
		case StatusInvalidated:
			stats.Invalidated++
		default:
			stats.Unverified++
		}
		if fact.Conflict {
			stats.Conflicts++
		}
		if fact.Level == LevelHigh {
			stats.HighRisk++
		}
	}
	progress := 0
	if stats.Total > 0 {
		progress = stats.Confirmed * 100 / stats.Total
	}
	return stats, progress
}

func makeView(release *Release) View {
	stats, progress := summarize(release)
	snapshot := *release
	if data, err := json.Marshal(release); err == nil {
		_ = json.Unmarshal(data, &snapshot)
	}
	return View{Release: snapshot, Stats: stats, Progress: progress}
}

func fallbackTitle(body string) string {
	line := strings.TrimSpace(strings.SplitN(body, "\n", 2)[0])
	runes := []rune(line)
	if len(runes) > 34 {
		return string(runes[:34]) + "…"
	}
	if line == "" {
		return "未命名新闻稿"
	}
	return line
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return prefix + "_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

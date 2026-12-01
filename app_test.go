package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func testInput() JobInput {
	return JobInput{
		Title: "高级后端工程师",
		Responsibilities: []string{
			"负责交易服务架构设计与开发，保障稳定性和性能",
			"负责交易服务开发与优化，提升系统性能和稳定性",
		},
		Skills: []string{
			"熟悉 Go、MySQL 和消息队列",
			"熟悉 Go、MySQL 和消息队列",
		},
		TeamBackground: "支付平台研发团队",
		Locale:         "zh-CN",
	}
}

func TestQualityFindsBroadAndDuplicateRequirements(t *testing.T) {
	version := newGeneratedVersion(testInput(), "质量检查", "zh-CN", "")
	var broad, duplicate bool
	for _, flag := range version.Quality {
		if flag.Kind == flagBroad {
			broad = true
		}
		if flag.Kind == flagDuplicate {
			duplicate = true
		}
	}
	if !broad {
		t.Fatal("expected broad requirement flag")
	}
	if !duplicate {
		t.Fatal("expected duplicate requirement flag")
	}
}

func TestSaveConflictKeepsBothDrafts(t *testing.T) {
	store := testStore(t)
	server := httptest.NewServer(NewApp(store).Handler())
	defer server.Close()

	job, _ := store.Job("job-demo")
	original := job.Versions[0]
	saved := putVersion(t, server.URL, job.ID, original, 1, "第一次保存")
	if saved.StatusCode != http.StatusOK {
		t.Fatalf("first save status = %d, body = %s", saved.StatusCode, readBody(t, saved))
	}

	staleSections := cloneSections(original.Sections)
	staleSections[0].Text = "未被服务器采纳的并发草稿"
	stale := putRawVersion(t, server.URL, job.ID, original.ID, 1, "并发草稿", staleSections)
	if stale.StatusCode != http.StatusConflict {
		t.Fatalf("stale save status = %d, body = %s", stale.StatusCode, readBody(t, stale))
	}
	var response struct {
		Job        *Job        `json:"job"`
		Comparison *Comparison `json:"comparison"`
		Draft      *Version    `json:"draftVersion"`
	}
	decodeResponse(t, stale, &response)
	if response.Draft == nil || response.Draft.Origin != kindConflict {
		t.Fatal("expected retained conflict draft")
	}
	if len(response.Job.Versions) != 2 {
		t.Fatalf("expected current and conflict drafts, got %d versions", len(response.Job.Versions))
	}
	if response.Comparison == nil || len(response.Comparison.Clauses) == 0 {
		t.Fatal("expected clause-level comparison")
	}
	var sawConflict bool
	for _, version := range response.Job.Versions {
		if len(version.Conflicts) > 0 {
			sawConflict = true
		}
	}
	if !sawConflict {
		t.Fatal("expected persisted conflict metadata")
	}
}

func TestAlignPreservesManualLockedClause(t *testing.T) {
	job := seedJob()
	current := job.Versions[0]
	submitted := cloneSections(current.Sections)
	for _, section := range submitted {
		if section.ID == "skill-1" {
			section.Text = "三年以上高并发支付系统经验"
			section.Locked = true
		}
	}
	edited := applySubmitted(current, submitted, current.Name)
	input := testInput()
	input.Skills[0] = "精通 Rust"
	input.Skills[1] = "能够设计可观测性体系"

	aligned := alignVersion(edited, input, "")
	locked := findSection(aligned, "skill-1")
	if locked == nil {
		t.Fatal("missing aligned clause")
	}
	if locked.Text != "三年以上高并发支付系统经验" {
		t.Fatalf("locked wording was overwritten: %q", locked.Text)
	}
	if !locked.Locked || locked.Source.Kind != kindManual {
		t.Fatal("locked/manual source was not preserved")
	}
	if len(locked.Provenance) < 2 {
		t.Fatal("expected provenance chain to be retained")
	}
	if len(aligned.Conflicts) == 0 {
		t.Fatal("expected locked conflict to be reported")
	}
	updated := findSection(aligned, "skill-2")
	if updated == nil || updated.Text != "能够设计可观测性体系" {
		t.Fatalf("non-manual clause was not aligned: %#v", updated)
	}
}

func TestMergePreservesManualWordingAndBothSources(t *testing.T) {
	base := newGeneratedVersion(testInput(), "基础", "zh-CN", "")
	incoming := newGeneratedVersion(testInput(), "传入", "zh-CN", "")
	manualSections := cloneSections(base.Sections)
	for _, section := range manualSections {
		if section.ID == "skill-1" {
			section.Text = "可独立负责支付链路稳定性治理"
			section.Locked = true
		}
	}
	base = applySubmitted(base, manualSections, "人工基础版")
	incomingSections := cloneSections(incoming.Sections)
	for _, section := range incomingSections {
		if section.ID == "skill-1" {
			section.Text = "另一个版本的技能措辞"
		}
	}
	incoming = applySubmitted(incoming, incomingSections, "传入修改版")

	merged := mergeVersions(base, incoming, map[string]string{"skill-1": "incoming"}, "")
	section := findSection(merged, "skill-1")
	if section == nil {
		t.Fatal("missing merged clause")
	}
	if section.Text != "可独立负责支付链路稳定性治理" {
		t.Fatalf("locked clause was overwritten: %q", section.Text)
	}
	if !section.Locked || section.Source.Kind != kindManual {
		t.Fatal("merged clause lost manual lock or source")
	}
	if len(section.Provenance) < 3 {
		t.Fatalf("expected merged provenance chain, got %d", len(section.Provenance))
	}
	if len(merged.Conflicts) == 0 {
		t.Fatal("expected merge conflict record")
	}
}

func TestLocalizeKeepsLockedWording(t *testing.T) {
	version := newGeneratedVersion(testInput(), "中文版", "zh-CN", "")
	sections := cloneSections(version.Sections)
	for _, section := range sections {
		if section.ID == "skill-1" {
			section.Text = "只接受人工审阅的措辞"
			section.Locked = true
		}
	}
	version = applySubmitted(version, sections, "锁定版")
	localized := localizeVersion(version, "en-US", "")
	locked := findSection(localized, "skill-1")
	if locked.Text != "只接受人工审阅的措辞" || !locked.Locked {
		t.Fatal("locked wording changed during localization")
	}
	if len(localized.Conflicts) == 0 {
		t.Fatal("expected localization conflict for locked clause")
	}
	var sawLocalizedProvenance bool
	for _, entry := range locked.Provenance {
		if entry.Kind == kindLocalize {
			sawLocalizedProvenance = true
		}
	}
	if !sawLocalizedProvenance {
		t.Fatal("expected localization provenance")
	}
	other := findSection(localized, "skill-2")
	if other == nil || other.Text == "熟悉 Go、MySQL 和消息队列" {
		t.Fatal("non-locked clause was not localized")
	}
	if other.Source.Kind != kindLocalize || len(other.Provenance) < 2 {
		t.Fatal("localized clause did not preserve source history")
	}
	for _, section := range localized.Sections {
		if !utf8.ValidString(section.Text) {
			t.Fatalf("localization produced invalid UTF-8: %q", section.Text)
		}
	}
}

func cloneSections(sections []*Section) []*Section {
	result := make([]*Section, 0, len(sections))
	for _, section := range sections {
		result = append(result, cloneSection(section))
	}
	return result
}

func putVersion(t *testing.T, baseURL, jobID string, version *Version, expected int, name string) *http.Response {
	t.Helper()
	return putRawVersion(t, baseURL, jobID, version.ID, expected, name, version.Sections)
}

func putRawVersion(t *testing.T, baseURL, jobID, versionID string, expected int, name string, sections []*Section) *http.Response {
	t.Helper()
	payload := map[string]any{
		"name":             name,
		"expectedRevision": expected,
		"sections":         sections,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal save payload: %v", err)
	}
	request, err := http.NewRequest(http.MethodPut, baseURL+"/api/jobs/"+jobID+"/versions/"+versionID, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create save request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("save request: %v", err)
	}
	return response
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return string(body)
}

func decodeResponse(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

package quality

import (
	"strings"
	"testing"
	"time"

	"csvquality/internal/csvx"
	"csvquality/internal/model"
)

const testCSV = `name,email,age,level
Alice,alice@example.com,30,A
Bob,bob@example,200,B
Carol,,abc,D
Alice,alice@example.com,30,A
Dave,dave@example.com,27,C
Eve,eve@example.com,33,B
`

func newTestDataset(t *testing.T, csvText string) *model.Dataset {
	t.Helper()
	table, err := csvx.Parse(strings.NewReader(csvText))
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	now := time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)
	rev := &model.Revision{ID: "rev_test", Filename: "test.csv", UploadedAt: now, Header: append([]string{}, table.Header...), RowCount: len(table.Records)}
	for i, rec := range table.Records {
		line := i + 2
		if i < len(table.Lines) && table.Lines[i] > 0 {
			line = table.Lines[i]
		}
		rev.Rows = append(rev.Rows, model.Row{RowID: rowIDForTest(i + 1), LineNo: line, Cells: append([]string{}, rec...)})
	}
	fields := BuildFields(table, now)
	mapping := BuildInitialMapping(table, fields, 1, now)
	mapping.RevisionID = rev.ID
	rules := ProvisionRules(fields, now)
	ds := &model.Dataset{
		ID: "ds_test", Name: "test", CreatedAt: now, UpdatedAt: now,
		RevisionID: rev.ID, Revision: rev, Fields: fields, Mapping: mapping,
		Rules: rules, Issues: map[string]*model.Issue{}, RunStates: map[string]*model.RuleRunState{},
	}
	return ds
}

func rowIDForTest(n int) string {
	s := ""
	for v := n; v > 0; v /= 10 {
		s = string(rune('0'+v%10)) + s
	}
	for len(s) < 6 {
		s = "0" + s
	}
	return "r" + s
}

func kindCount(ds *model.Dataset, kind string) int {
	n := 0
	for _, iss := range ds.Issues {
		if iss.Kind == kind && iss.State != model.IssueResolved {
			n++
		}
	}
	return n
}

func TestCheckersDetectPlantedIssues(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	rec := Run(ds, ds.CreatedAt, "import", false)
	if rec.Reran != len(ds.Rules) {
		t.Fatalf("first run should execute all %d rules, got reran=%d", len(ds.Rules), rec.Reran)
	}
	if got := kindCount(ds, model.KindMissing); got < 1 {
		t.Errorf("expected missing issue for empty email, got %d", got)
	}
	if got := kindCount(ds, model.KindDuplicate); got != 2 {
		t.Errorf("expected 2 duplicate issues (one pair), got %d", got)
	}
	if got := kindCount(ds, model.KindFormat); got < 2 {
		t.Errorf("expected email+age format issues, got %d", got)
	}
	// Every issue must be locatable.
	for key, iss := range ds.Issues {
		if iss.Key != key {
			t.Errorf("map key %s != issue key %s", key, iss.Key)
		}
		if iss.LineNo < 2 || iss.RowIndex < 0 {
			t.Errorf("issue %s not locatable: line=%d row=%d", key, iss.LineNo, iss.RowIndex)
		}
	}
}

func TestSecondRunReusesAllAndPreservesIgnore(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	now := ds.CreatedAt
	Run(ds, now, "import", false)

	var target *model.Issue
	for _, iss := range ds.Issues {
		if iss.Kind == model.KindMissing {
			target = iss
			break
		}
	}
	if target == nil {
		t.Fatal("no missing issue to ignore")
	}
	if _, err := IgnoreIssue(ds, target.Key, "测试忽略理由", "tester", "single", now); err != nil {
		t.Fatalf("ignore: %v", err)
	}
	rec := Run(ds, now.Add(time.Minute), "manual", false)
	if rec.Reran != 0 || rec.Reused != len(ds.Rules) {
		t.Fatalf("clean rerun should reuse all rules, got reran=%d reused=%d", rec.Reran, rec.Reused)
	}
	got := ds.Issues[target.Key]
	if got == nil || got.State != model.IssueIgnored || got.Ignored == nil || got.Ignored.Reason != "测试忽略理由" {
		t.Fatalf("ignore state/reason not preserved on reuse: %+v", got)
	}
}

func TestRuleVersionBumpRerunsOnlyThatRuleAndKeepsIgnore(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	now := ds.CreatedAt
	Run(ds, now, "import", false)

	var target *model.Issue
	for _, iss := range ds.Issues {
		if iss.Kind == model.KindMissing {
			target = iss
			break
		}
	}
	if _, err := IgnoreIssue(ds, target.Key, "跨版本保留的理由", "tester", "single", now); err != nil {
		t.Fatal(err)
	}
	missingRule := ds.Rules[0]
	if missingRule.ID != "rule_missing" {
		t.Fatalf("expected first rule to be rule_missing, got %s", missingRule.ID)
	}
	missingRule.Version++
	rec := Run(ds, now.Add(time.Minute), "rule", false)
	if rec.Reran != 1 || rec.Reused != len(ds.Rules)-1 {
		t.Fatalf("version bump should rerun exactly 1 rule, got reran=%d reused=%d", rec.Reran, rec.Reused)
	}
	if rec.Rules[0].Status != "ran" || !strings.Contains(rec.Rules[0].Reason, "版本") {
		t.Fatalf("unexpected first entry: %+v", rec.Rules[0])
	}
	got := ds.Issues[target.Key]
	if got == nil || got.State != model.IssueIgnored || got.Ignored.Reason != "跨版本保留的理由" {
		t.Fatalf("ignore reason lost after rule version rerun: %+v", got)
	}
	if got.RuleVersion != missingRule.Version {
		t.Errorf("issue should record new rule version, got %d want %d", got.RuleVersion, missingRule.Version)
	}
}

func TestTypeMigrationRerunsOnlyTypeDependentRules(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	now := ds.CreatedAt
	Run(ds, now, "import", false)

	ageField := findFieldByNameTest(ds, "age")
	if ageField == nil || ageField.Type != model.TypeInteger {
		t.Fatalf("age should be inferred integer, got %+v", ageField)
	}
	ageField.Type = model.TypeNumber
	rec := Run(ds, now.Add(time.Minute), "field", false)
	ranIDs := map[string]bool{}
	for _, e := range rec.Rules {
		if e.Status == "ran" {
			ranIDs[e.RuleID] = true
		}
	}
	formatAge := RuleIDForField(model.KindFormat, ageField.ID)
	outlierAge := RuleIDForField(model.KindOutlier, ageField.ID)
	if !ranIDs[formatAge] || !ranIDs[outlierAge] {
		t.Errorf("age-bound rules should rerun after type migration: %v", ranIDs)
	}
	if ranIDs["rule_missing"] || ranIDs["rule_duplicate"] {
		t.Errorf("cross-field raw-string rules must not rerun on type migration: %v", ranIDs)
	}
	if rec.Reran != 2 {
		t.Fatalf("expected exactly 2 reran rules, got %d (%v)", rec.Reran, ranIDs)
	}
}

func TestRenameReimportReusesStableFieldsAndIgnores(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	now := ds.CreatedAt
	Run(ds, now, "import", false)

	var targetKey string
	for _, iss := range ds.Issues {
		if iss.FieldName == "email" && iss.Kind == model.KindFormat {
			targetKey = iss.Key
			break
		}
	}
	if targetKey == "" {
		t.Fatal("expected email format issue")
	}
	if _, err := IgnoreIssue(ds, targetKey, "重命名后仍保留", "tester", "single", now); err != nil {
		t.Fatal(err)
	}

	// New CSV revision: email column renamed, rows/order/values unchanged.
	renamed := strings.Replace(testCSV, "name,email,age,level", "name,email_renamed,age,level", 1)
	table, err := csvx.Parse(strings.NewReader(renamed))
	if err != nil {
		t.Fatal(err)
	}
	prevMapping := ds.Mapping
	rev := &model.Revision{ID: "rev_test_2", Filename: "renamed.csv", UploadedAt: now.Add(time.Hour), Header: table.Header, RowCount: len(table.Records)}
	for i, rec := range table.Records {
		rev.Rows = append(rev.Rows, model.Row{RowID: rowIDForTest(i + 1), LineNo: i + 2, Cells: rec})
	}
	entries := AutoMapping(table, ds.Fields, prevMapping)
	ds.Revision = rev
	ds.RevisionID = rev.ID
	ds.Mapping = &model.Mapping{Version: prevMapping.Version + 1, RevisionID: rev.ID, CommittedAt: now.Add(time.Hour), Entries: entries}

	emailEntry := entries[1]
	emailField := findFieldByNameTest(ds, "email")
	if emailEntry.FieldID != emailField.ID {
		t.Fatalf("renamed column should rebind to stable email field %s, got %s", emailField.ID, emailEntry.FieldID)
	}
	rec := Run(ds, now.Add(time.Hour), "reimport", false)
	if rec.Reran != 0 || rec.Reused != len(ds.Rules) {
		t.Fatalf("rename-only reimport should reuse every rule, got reran=%d reused=%d", rec.Reran, rec.Reused)
	}
	got := ds.Issues[targetKey]
	if got == nil || got.State != model.IssueIgnored || got.Ignored.Reason != "重命名后仍保留" {
		t.Fatalf("ignore did not survive column rename: %+v", got)
	}
	if got.ColumnName != "email_renamed" {
		t.Errorf("issue snapshot should reflect new column name, got %q", got.ColumnName)
	}
}

func TestForceRunRerunsAll(t *testing.T) {
	ds := newTestDataset(t, testCSV)
	now := ds.CreatedAt
	Run(ds, now, "import", false)
	rec := Run(ds, now.Add(time.Minute), "manual", true)
	if rec.Reran != len(ds.Rules) {
		t.Fatalf("force run should rerun all %d rules, got %d", len(ds.Rules), rec.Reran)
	}
}

func findFieldByNameTest(ds *model.Dataset, name string) *model.Field {
	for _, f := range ds.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

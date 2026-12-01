package notes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReimportPreservesManualWorkAndAuditsReversal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	service, err := NewService(NewStore(path))
	if err != nil {
		t.Fatal(err)
	}

	firstText := `第一章 基础
概念：监督学习
摘要：模型从带标签数据中学习。
示例：邮件分类。
待复习问题：什么是标签？
复习清单：区分标签和特征`
	view, firstResult, err := service.Import(ImportRequest{Title: "第一次课", Text: firstText})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Concepts) != 1 || len(firstResult.NewConceptIDs) != 1 {
		t.Fatalf("unexpected first import: %#v", view)
	}
	conceptID := view.Concepts[0].ID
	checklistID := view.Concepts[0].Checklist[0].ID

	if _, err := service.UpdateSummary(conceptID, "人工摘要：只保留我理解的版本。"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetHighlight(conceptID, true, "期中重点"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetChecklistDone(conceptID, checklistID, true); err != nil {
		t.Fatal(err)
	}
	view, material, err := service.AddMaterial("教材 1", "教材", "", "第 12 页", "第一章")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetMaterialLink(conceptID, material.ID, true); err != nil {
		t.Fatal(err)
	}

	secondText := `第二章 进阶
概念：监督学习
摘要：新课堂给出的另一版定义。
示例：银行欺诈检测。
待复习问题：训练误差和泛化误差有什么区别？
复习清单：解释泛化`
	view, secondResult, err := service.Import(ImportRequest{Title: "第二次课", Text: secondText})
	if err != nil {
		t.Fatal(err)
	}
	if secondResult.ConflictCount != 2 {
		t.Fatalf("expected summary and chapter conflicts, got %d", secondResult.ConflictCount)
	}
	if len(view.Concepts) != 1 {
		t.Fatalf("concept should be aligned, got %d concepts", len(view.Concepts))
	}

	concept := view.Concepts[0]
	if concept.Version != 2 || len(concept.Versions) != 2 {
		t.Fatalf("expected aligned version 2, got v%d with %d versions", concept.Version, len(concept.Versions))
	}
	if concept.Summary != "人工摘要：只保留我理解的版本。" || concept.SummaryOrigin != "manual" {
		t.Fatalf("manual summary was overwritten: %#v", concept)
	}
	if !concept.Highlighted {
		t.Fatal("highlight was silently removed")
	}
	if len(concept.Sources) != 2 {
		t.Fatalf("expected both class-note sources, got %d", len(concept.Sources))
	}
	if concept.Sources[0].Title != "第一次课" || concept.Sources[1].Title != "第二次课" {
		t.Fatalf("old source was overwritten: %#v", concept.Sources)
	}
	if len(concept.MaterialLinks) != 1 || !concept.MaterialLinks[0].Active {
		t.Fatal("material link was silently removed")
	}
	if !concept.Checklist[0].Done {
		t.Fatal("completed checklist item lost its state after import")
	}
	if len(concept.Conflicts) != 2 {
		t.Fatalf("expected two side-by-side conflicts, got %d", len(concept.Conflicts))
	}
	if concept.Conflicts[0].ExistingValue != "人工摘要：只保留我理解的版本。" ||
		concept.Conflicts[0].IncomingValue != "新课堂给出的另一版定义。" {
		t.Fatalf("conflict does not retain both values: %#v", concept.Conflicts[0])
	}
	if concept.Conflicts[1].Field != "chapter" ||
		concept.Conflicts[1].ExistingValue != "第一章 基础" ||
		concept.Conflicts[1].IncomingValue != "第二章 进阶" {
		t.Fatalf("chapter conflict missing: %#v", concept.Conflicts[1])
	}

	view, err = service.SetHighlight(conceptID, false, "复习后调整")
	if err != nil {
		t.Fatal(err)
	}
	concept = view.Concepts[0]
	if concept.Highlighted {
		t.Fatal("highlight should be reversible")
	}
	if len(concept.HighlightAudit) != 2 {
		t.Fatalf("expected mark and unmark audit entries, got %#v", concept.HighlightAudit)
	}
	if concept.HighlightAudit[0].Action != "marked" || concept.HighlightAudit[1].Action != "unmarked" {
		t.Fatalf("unexpected audit order: %#v", concept.HighlightAudit)
	}
	if concept.HighlightAudit[1].Reason != "复习后调整" {
		t.Fatalf("unmark reason not audited: %#v", concept.HighlightAudit[1])
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var persisted State
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if len(persisted.Concepts) != 1 ||
		len(persisted.Concepts[0].Sources) != 2 ||
		len(persisted.Concepts[0].HighlightAudit) != 2 {
		t.Fatalf("state was not persisted correctly: %#v", persisted.Concepts)
	}
}

func TestUnlinkKeepsSourceHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	service, err := NewService(NewStore(path))
	if err != nil {
		t.Fatal(err)
	}
	view, _, err := service.Import(ImportRequest{Title: "课", Text: "概念：A\n摘要：内容"})
	if err != nil {
		t.Fatal(err)
	}
	conceptID := view.Concepts[0].ID
	_, material, err := service.AddMaterial("课件", "课件", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetMaterialLink(conceptID, material.ID, true); err != nil {
		t.Fatal(err)
	}
	view, err = service.SetMaterialLink(conceptID, material.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	links := view.Concepts[0].MaterialLinks
	if len(links) != 1 || links[0].Active || links[0].UnlinkedAt == nil {
		t.Fatalf("unlink history was not retained: %#v", links)
	}
}

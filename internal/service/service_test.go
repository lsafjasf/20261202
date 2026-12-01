package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/domain"
	"feedbackrewrite/internal/rewrite"
	"feedbackrewrite/internal/store"
)

func newTestService(t *testing.T) (*Service, *domain.Catalog) {
	t.Helper()
	cat, err := catalog.Load(filepath.Join("..", "..", "data", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	st, err := store.OpenFile(filepath.Join(t.TempDir(), "feedback.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(cat, rewrite.NewMock(), st), &cat
}

func sampleRaw(t *testing.T, cat *domain.Catalog) string {
	t.Helper()
	for _, sample := range cat.Samples {
		if sample.ID == "sample-payment" {
			return sample.RawText
		}
	}
	t.Fatal("sample-payment not found in catalog")
	return ""
}

func findBranchByRecipient(fb *domain.Feedback, recipientID string) *domain.Branch {
	for i := range fb.Branches {
		if fb.Branches[i].RecipientID == recipientID {
			return &fb.Branches[i]
		}
	}
	return nil
}

func TestFullLoopGenerateReviewConfirm(t *testing.T) {
	t.Parallel()
	svc, cat := newTestService(t)
	ctx := context.Background()

	fb, err := svc.Create(ctx, CreateInput{Manager: "赵磊", Title: "支付上线反馈", RawText: sampleRaw(t, cat)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(fb.Facts) != 4 {
		t.Fatalf("expected 4 extracted facts, got %d", len(fb.Facts))
	}
	if len(fb.Branches) != 1 || fb.Branches[0].Status != domain.BranchDraft {
		t.Fatalf("expected one default draft branch, got %+v", fb.Branches)
	}
	defaultBranch := fb.Branches[0]
	if len(defaultBranch.Constraints) != 4 {
		t.Fatalf("default branch should track all facts, got %d", len(defaultBranch.Constraints))
	}

	confirmStyleBranch := func(branchID, style string) {
		t.Helper()
		updated, err := svc.Generate(ctx, fb.ID, branchID, GenerateInput{Style: style})
		if err != nil {
			t.Fatalf("generate %s: %v", style, err)
		}
		var target *domain.Branch
		for i := range updated.Branches {
			if updated.Branches[i].ID == branchID {
				target = &updated.Branches[i]
			}
		}
		if target == nil || target.Pending == nil || target.Status != domain.BranchPending {
			t.Fatalf("style %s: expected pending proposal", style)
		}
		if len(target.Pending.Sentences) < 5 {
			t.Fatalf("style %s: too few sentences", style)
		}
		confirmed, err := svc.Confirm(fb.ID, branchID, ConfirmInput{Manager: "赵磊", Note: "已核对"})
		if err != nil {
			t.Fatalf("confirm %s: %v", style, err)
		}
		for i := range confirmed.Branches {
			if confirmed.Branches[i].ID != branchID {
				continue
			}
			b := confirmed.Branches[i]
			if b.CurrentVersion != 1 || len(b.Versions) != 1 {
				t.Fatalf("branch %s confirm should create v1, got current=%d versions=%d",
					style, b.CurrentVersion, len(b.Versions))
			}
			if b.Pending != nil {
				t.Fatalf("confirm %s should clear pending", style)
			}
			if b.Versions[0].Style != style {
				t.Fatalf("saved version style = %s", b.Versions[0].Style)
			}
			return
		}
		t.Fatalf("branch %s disappeared", branchID)
	}

	// 默认分支承载“事实清晰”。
	confirmStyleBranch(defaultBranch.ID, domain.StyleFactClear)
	// 另外两个分支分别承载“支持改进”和“简洁直接”（不同模板版本）。
	growthFB, err := svc.AddBranch(fb.ID, AddBranchInput{RecipientID: "employee", TemplateID: "tpl_growth"})
	if err != nil {
		t.Fatalf("add growth branch: %v", err)
	}
	confirmStyleBranch(growthFB.Branches[len(growthFB.Branches)-1].ID, domain.StyleImprovement)

	briefFB, err := svc.AddBranch(fb.ID, AddBranchInput{RecipientID: "employee", TemplateID: "tpl_brief"})
	if err != nil {
		t.Fatalf("add brief branch: %v", err)
	}
	confirmStyleBranch(briefFB.Branches[len(briefFB.Branches)-1].ID, domain.StyleConcise)

	// 同一分支再次生成并确认产生 v2，旧版本保留。
	if _, err := svc.Generate(ctx, fb.ID, defaultBranch.ID, GenerateInput{Style: domain.StyleFactClear}); err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	confirmed, err := svc.Confirm(fb.ID, defaultBranch.ID, ConfirmInput{Manager: "赵磊"})
	if err != nil {
		t.Fatalf("confirm v2: %v", err)
	}
	var b domain.Branch
	for i := range confirmed.Branches {
		if confirmed.Branches[i].ID == defaultBranch.ID {
			b = confirmed.Branches[i]
		}
	}
	if b.CurrentVersion != 2 || len(b.Versions) != 2 {
		t.Fatalf("expected v2 with both versions retained, got current=%d count=%d", b.CurrentVersion, len(b.Versions))
	}
	if len(confirmed.Events) < 10 {
		t.Errorf("audit events should accumulate, got %d", len(confirmed.Events))
	}
}

func TestSelectiveInvalidationByFactAndSalutation(t *testing.T) {
	t.Parallel()
	svc, cat := newTestService(t)
	ctx := context.Background()
	fb, err := svc.Create(ctx, CreateInput{Manager: "赵磊", RawText: sampleRaw(t, cat)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	employee := fb.Branches[0]

	// HR 分支只追踪投诉事实 F2，使用成长模板 + 支持改进风格。
	hrFacts := []string{"F2"}
	hrFB, err := svc.AddBranch(fb.ID, AddBranchInput{
		RecipientID: "hr", TemplateID: "tpl_growth", FactIDs: &hrFacts,
	})
	if err != nil {
		t.Fatalf("add hr branch: %v", err)
	}
	hr := findBranchByRecipient(&hrFB, "hr")
	if hr == nil || hr.Salutation != "李老师" {
		t.Fatalf("hr branch default salutation wrong: %+v", hr)
	}
	if len(hr.Constraints) != 1 || hr.Constraints[0].FactID != "F2" {
		t.Fatalf("hr constraints should only be F2: %+v", hr.Constraints)
	}
	// 协作同事分支只追踪交付事实 F1，简讯模板 + 简洁风格。
	peerFacts := []string{"F1"}
	peerFB, err := svc.AddBranch(fb.ID, AddBranchInput{
		RecipientID: "peer", RecipientName: "陈昊", Salutation: "陈昊",
		TemplateID: "tpl_brief", FactIDs: &peerFacts,
	})
	if err != nil {
		t.Fatalf("add peer branch: %v", err)
	}
	peer := findBranchByRecipient(&peerFB, "peer")

	mustGenerateConfirm := func(branchID, style string) {
		t.Helper()
		if _, err := svc.Generate(ctx, fb.ID, branchID, GenerateInput{Style: style}); err != nil {
			t.Fatalf("generate %s: %v", branchID, err)
		}
		if _, err := svc.Confirm(fb.ID, branchID, ConfirmInput{Manager: "赵磊"}); err != nil {
			t.Fatalf("confirm %s: %v", branchID, err)
		}
	}
	mustGenerateConfirm(employee.ID, domain.StyleFactClear)
	mustGenerateConfirm(hr.ID, domain.StyleImprovement)
	mustGenerateConfirm(peer.ID, domain.StyleConcise)

	// 变更 F1（交付日期）内容与锚点。
	current, err := svc.Get(fb.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	factInputs := make([]FactInput, 0, len(current.Facts))
	for _, f := range current.Facts {
		in := FactInput{ID: f.ID, Content: f.Content, Anchors: f.Anchors}
		if f.ID == "F1" {
			in.Content = "支付模块上线时间变更为 12月5日。"
			in.Anchors = []string{"12月5日", "支付模块"}
		}
		factInputs = append(factInputs, in)
	}
	updated, err := svc.ReplaceFacts(fb.ID, ReplaceFactsInput{Facts: factInputs})
	if err != nil {
		t.Fatalf("replace facts: %v", err)
	}
	byID := map[string]*domain.Branch{}
	for i := range updated.Branches {
		byID[updated.Branches[i].ID] = &updated.Branches[i]
	}
	if byID[employee.ID].Status != domain.BranchStale {
		t.Errorf("employee branch should be stale after F1 change, got %s", byID[employee.ID].Status)
	}
	if len(byID[employee.ID].AffectedSentenceIDs) == 0 {
		t.Error("employee branch should list affected sentences")
	}
	if byID[peer.ID].Status != domain.BranchStale {
		t.Errorf("peer (F1-only) branch should be stale, got %s", byID[peer.ID].Status)
	}
	if byID[hr.ID].Status != domain.BranchCurrent {
		t.Errorf("HR (F2-only) branch must stay current, got %s with reasons %v",
			byID[hr.ID].Status, byID[hr.ID].StaleReasons)
	}
	for _, s := range byID[hr.ID].Versions[0].Sentences {
		if s.Affected {
			t.Errorf("HR sentence %s unexpectedly affected: %v", s.ID, s.AffectedReasons)
		}
	}

	impact, err := svc.Impact(fb.ID)
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	staleSet := map[string]bool{}
	for _, id := range impact.StaleBranchIDs {
		staleSet[id] = true
	}
	if !staleSet[employee.ID] || !staleSet[peer.ID] || staleSet[hr.ID] {
		t.Errorf("impact stale set wrong: %v; unaffected=%v", impact.StaleBranchIDs, impact.UnaffectedBranchIDs)
	}

	// 修改 HR 分支称谓：其 v1 开场句使用旧称谓“李老师”，应被标记并使分支失效。
	renamed, err := svc.UpdateBranch(fb.ID, hr.ID, UpdateBranchInput{Salutation: "李婷"})
	if err != nil {
		t.Fatalf("update salutation: %v", err)
	}
	hrAfter := findBranchByRecipient(&renamed, "hr")
	if hrAfter.Status != domain.BranchStale {
		t.Errorf("HR branch should become stale after salutation change, got %s", hrAfter.Status)
	}
	var addressMarked bool
	for _, s := range hrAfter.Versions[0].Sentences {
		for _, reason := range s.AffectedReasons {
			if contains(reason, "称谓") {
				addressMarked = true
			}
		}
	}
	if !addressMarked {
		t.Error("expected a sentence marked with salutation change reason")
	}

	// HR 分支按新事实/称谓重新生成并确认后，标记清除、恢复有效。
	if _, err := svc.Generate(ctx, fb.ID, hr.ID, GenerateInput{Style: domain.StyleImprovement}); err != nil {
		t.Fatalf("hr regenerate: %v", err)
	}
	reconfirmed, err := svc.Confirm(fb.ID, hr.ID, ConfirmInput{Manager: "赵磊"})
	if err != nil {
		t.Fatalf("hr reconfirm: %v", err)
	}
	hrClean := findBranchByRecipient(&reconfirmed, "hr")
	if hrClean.Status != domain.BranchCurrent || hrClean.CurrentVersion != 2 {
		t.Errorf("HR should be current at v2 after regeneration, got status=%s v=%d",
			hrClean.Status, hrClean.CurrentVersion)
	}
}

func TestConfirmRejectsMissingFactAndEditRecomputes(t *testing.T) {
	t.Parallel()
	svc, cat := newTestService(t)
	ctx := context.Background()
	fb, err := svc.Create(ctx, CreateInput{Manager: "赵磊", RawText: sampleRaw(t, cat)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	branchID := fb.Branches[0].ID
	if _, err := svc.Generate(ctx, fb.ID, branchID, GenerateInput{Style: domain.StyleFactClear}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	generated, _ := svc.Get(fb.ID)
	pending := generated.Branches[0].Pending

	// 找到关联 F1 的事实句，把它改成不含任何 F1 锚点的文本。
	var targetID string
	for _, s := range pending.Sentences {
		if s.Section == domain.SectionFact {
			for _, fid := range s.FactIDs {
				if fid == "F1" {
					targetID = s.ID
				}
			}
		}
	}
	if targetID == "" {
		t.Fatal("no F1 sentence found")
	}
	edited, err := svc.EditProposal(fb.ID, branchID, EditProposalInput{
		Sentences: []SentenceEdit{{ID: targetID, Text: "支付模块的事情后续再说。"}},
	})
	if err != nil {
		t.Fatalf("edit proposal: %v", err)
	}
	if !edited.Branches[0].Pending.Edited {
		t.Error("pending should be marked edited")
	}

	_, err = svc.Confirm(fb.ID, branchID, ConfirmInput{Manager: "赵磊"})
	var violation *ConstraintViolation
	if !errors.As(err, &violation) {
		t.Fatalf("expected ConstraintViolation, got %v", err)
	}
	if len(violation.Missing) == 0 || violation.Missing[0].FactID != "F1" {
		t.Fatalf("expected F1 missing report, got %+v", violation.Missing)
	}

	// 放弃被改坏的提案，重新生成后可以正常确认。
	if _, err := svc.Discard(fb.ID, branchID); err != nil {
		t.Fatalf("discard: %v", err)
	}
	if _, err := svc.Generate(ctx, fb.ID, branchID, GenerateInput{Style: domain.StyleFactClear}); err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	confirmed, err := svc.Confirm(fb.ID, branchID, ConfirmInput{Manager: "赵磊"})
	if err != nil {
		t.Fatalf("confirm after regenerate: %v", err)
	}
	if confirmed.Branches[0].CurrentVersion != 1 {
		t.Errorf("discarded proposal must not create a version; got current=%d", confirmed.Branches[0].CurrentVersion)
	}
}

func TestCompareBranchesAndValidation(t *testing.T) {
	t.Parallel()
	svc, cat := newTestService(t)
	ctx := context.Background()
	fb, err := svc.Create(ctx, CreateInput{Manager: "赵磊", RawText: sampleRaw(t, cat)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defaultBranch := fb.Branches[0]
	hrFacts := []string{"F2"}
	hrFB, err := svc.AddBranch(fb.ID, AddBranchInput{RecipientID: "hr", TemplateID: "tpl_growth", FactIDs: &hrFacts})
	if err != nil {
		t.Fatalf("add branch: %v", err)
	}
	hr := findBranchByRecipient(&hrFB, "hr")
	for _, item := range []struct{ id, style string }{
		{defaultBranch.ID, domain.StyleFactClear},
		{hr.ID, domain.StyleImprovement},
	} {
		if _, err := svc.Generate(ctx, fb.ID, item.id, GenerateInput{Style: item.style}); err != nil {
			t.Fatalf("generate: %v", err)
		}
		if _, err := svc.Confirm(fb.ID, item.id, ConfirmInput{Manager: "赵磊"}); err != nil {
			t.Fatalf("confirm: %v", err)
		}
	}

	result, err := svc.Compare(fb.ID, &CompareRef{BranchID: defaultBranch.ID, Version: 1},
		&CompareRef{BranchID: hr.ID, Version: 1})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if len(result.Pairs) == 0 {
		t.Fatal("compare should produce pairs")
	}
	if result.Left.BranchID != defaultBranch.ID || result.Right.BranchID != hr.ID {
		t.Errorf("compare sides wrong: %s vs %s", result.Left.BranchID, result.Right.BranchID)
	}
	total := result.Stats.Equal + result.Stats.Modified + result.Stats.OnlyLeft + result.Stats.OnlyRight
	if total != len(result.Pairs) {
		t.Errorf("stats total %d != pairs %d", total, len(result.Pairs))
	}

	// 默认比较（nil refs）选择前两个分支。
	def, err := svc.Compare(fb.ID, nil, nil)
	if err != nil {
		t.Fatalf("default compare: %v", err)
	}
	if def.Left.BranchID == "" || def.Right.BranchID == "" {
		t.Error("default compare should resolve two branches")
	}

	// 校验与未找到路径。
	if _, err := svc.Create(ctx, CreateInput{Manager: "赵磊", RawText: "  "}); err == nil {
		t.Error("empty raw text should fail validation")
	}
	if _, err := svc.Generate(ctx, fb.ID, defaultBranch.ID, GenerateInput{Style: "bad"}); err == nil {
		t.Error("invalid style should fail")
	}
	if _, err := svc.Confirm(fb.ID, defaultBranch.ID, ConfirmInput{Manager: "赵磊"}); !errors.Is(err, ErrProposalNotFound) {
		t.Errorf("confirm without pending should be ErrProposalNotFound, got %v", err)
	}
	if _, err := svc.Compare("FB-NOPE", nil, nil); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("compare missing feedback should be store.ErrNotFound, got %v", err)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || indexOf(s, substr) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

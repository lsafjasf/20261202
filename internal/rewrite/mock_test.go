package rewrite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"feedbackrewrite/internal/catalog"
	"feedbackrewrite/internal/domain"
)

const sampleRaw = "林晓负责的支付模块原定 11月30日上线，结果到 12月2日才提测，比计划晚了 2 天。\n" +
	"上线前还出现了 3 次支付回调失败，客户投诉了 2 次，当时团队都很着急。\n" +
	"不过他在 12月5日主动加班 2小时补齐了回滚文档，后续复盘也很认真。\n" +
	"希望他以后提前 3天同步风险，代码评审时多关注异常分支。"

func testCatalogTemplate() domain.Template {
	return domain.Template{
		ID: "tpl_standard", Version: "v3", Name: "标准反馈模板",
		Opening: "今天想和你同步一下近期的工作反馈。",
		Closing: "感谢你的投入，我们一起把改进点落地。",
		Impact:  true,
	}
}

func TestExtractFactsFindsAnchors(t *testing.T) {
	t.Parallel()
	m := NewMock()
	facts := m.ExtractFacts(sampleRaw)
	if len(facts) != 4 {
		t.Fatalf("expected 4 facts (one per sentence), got %d: %+v", len(facts), facts)
	}
	joined := ""
	for _, f := range facts {
		joined += strings.Join(f.Anchors, "|") + "\n"
	}
	want := []string{"11月30日", "12月2日", "2天", "支付模块", "3次", "支付回调失败",
		"客户投诉", "2次", "12月5日", "2小时", "回滚文档", "3天", "风险", "代码评审", "异常分支"}
	for _, anchor := range want {
		if !containsAnchor(joined, anchor) {
			t.Errorf("extracted anchors missing %q; all anchors: %s", anchor, joined)
		}
	}
	for i, f := range facts {
		if f.ID != "F"+itoa(i+1) {
			t.Errorf("fact %d id = %q", i, f.ID)
		}
		if f.SourceSentence == "" {
			t.Errorf("fact %d missing source sentence", i)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestGenerateAllStylesPreserveFactsAndNotes(t *testing.T) {
	t.Parallel()
	m := NewMock()
	facts := m.ExtractFacts(sampleRaw)
	constraints := make([]domain.FactConstraint, 0, len(facts))
	for _, f := range facts {
		constraints = append(constraints, domain.FactConstraint{FactID: f.ID, Required: true})
	}

	for _, style := range []string{domain.StyleFactClear, domain.StyleImprovement, domain.StyleConcise} {
		style := style
		t.Run(style, func(t *testing.T) {
			t.Parallel()
			result, err := m.Generate(context.Background(), GenerateRequest{
				Style:          style,
				RecipientLabel: "员工本人",
				Salutation:     "林晓",
				Template:       testCatalogTemplate(),
				Facts:          facts,
				Constraints:    constraints,
			})
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			if len(result.Sentences) < 5 {
				t.Fatalf("expected greeting/facts/closing sentences, got %d", len(result.Sentences))
			}
			if len(result.Notes) < 3 {
				t.Fatalf("expected overall modification notes, got %d", len(result.Notes))
			}
			greeting := result.Sentences[0]
			if !greeting.AddressUsed || !strings.Contains(greeting.Text, "林晓") {
				t.Errorf("greeting should use salutation: %+v", greeting)
			}
			for _, s := range result.Sentences {
				if strings.HasSuffix(s.Text, "。。") || strings.Contains(s.Text, "。。") {
					t.Errorf("sentence %s has duplicated period: %q", s.ID, s.Text)
				}
			}
			for _, s := range result.Sentences {
				if s.ChangeNote == "" {
					t.Errorf("sentence %s missing change note", s.ID)
				}
				if s.Index != 0 && s.ID != "s"+itoa(s.Index) {
					t.Errorf("sentence id/index mismatch: %+v", s)
				}
			}
			for _, report := range result.FactReports {
				if report.Required && !report.Preserved {
					t.Errorf("style %s fact %s not preserved; missing=%v matched=%v",
						style, report.FactID, report.MissingAnchors, report.MatchedAnchors)
				}
			}
			full := ""
			for _, s := range result.Sentences {
				full += s.Text
			}
			for _, anchor := range []string{"11月30日", "12月2日", "3次", "支付回调失败", "客户投诉", "12月5日", "2小时", "3天", "异常分支"} {
				if !containsAnchor(full, anchor) {
					t.Errorf("style %s rewrite dropped anchor %q; full=%s", style, anchor, full)
				}
			}
		})
	}
}

func TestGenerateBranchScopeOnlyTracksSelectedFacts(t *testing.T) {
	t.Parallel()
	m := NewMock()
	facts := m.ExtractFacts(sampleRaw)
	// 协作同事分支只追踪交付时间事实 F1。
	result, err := m.Generate(context.Background(), GenerateRequest{
		Style:          domain.StyleConcise,
		RecipientLabel: "协作同事",
		Salutation:     "陈昊",
		Template:       testCatalogTemplate(),
		Facts:          facts,
		Constraints:    []domain.FactConstraint{{FactID: "F1", Required: true}},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	full := ""
	for _, s := range result.Sentences {
		full += s.Text + "\n"
	}
	if !containsAnchor(full, "11月30日") {
		t.Errorf("scoped branch must keep F1 anchor: %s", full)
	}
	if containsAnchor(full, "支付回调失败") || containsAnchor(full, "客户投诉") || containsAnchor(full, "回滚文档") {
		t.Errorf("scoped branch must not include out-of-scope facts: %s", full)
	}
	for _, report := range result.FactReports {
		if report.FactID != "F1" {
			t.Errorf("reports should only contain constrained F1, got %s", report.FactID)
		}
	}
}

func TestAnnotateMarksAffectedSentencesSelectively(t *testing.T) {
	t.Parallel()
	fb := &domain.Feedback{
		ID: "FB-1",
		Facts: []domain.Fact{
			{ID: "F1", Content: "支付模块原定 11月30日上线。", Anchors: []string{"11月30日", "支付模块"}},
			{ID: "F2", Content: "客户投诉 2 次。", Anchors: []string{"2次", "客户投诉"}},
		},
		Branches: []domain.Branch{
			{
				ID: "BR-A", RecipientLabel: "员工本人", RecipientName: "林晓", Salutation: "林晓",
				TemplateID: "tpl_standard", TemplateVersion: "v3", TemplateName: "标准反馈模板",
				CurrentVersion: 1, Status: domain.BranchCurrent,
				Versions: []domain.Version{{
					Number: 1, Salutation: "林晓",
					FactSnapshots: []domain.FactSnapshot{
						{FactID: "F1", Content: "支付模块原定 11月30日上线。", Anchors: []string{"11月30日", "支付模块"}},
					},
					Sentences: []domain.Sentence{
						{ID: "s1", Index: 1, Text: "林晓，今天同步反馈。", AddressUsed: true},
						{ID: "s2", Index: 2, Text: "支付模块于 11月30日上线。", FactIDs: []string{"F1"}},
						{ID: "s3", Index: 3, Text: "感谢投入。"},
					},
				}},
			},
			{
				ID: "BR-B", RecipientLabel: "HRBP", RecipientName: "李婷", Salutation: "李老师",
				TemplateID: "tpl_growth", TemplateVersion: "v2", TemplateName: "成长支持模板",
				CurrentVersion: 1, Status: domain.BranchCurrent,
				Versions: []domain.Version{{
					Number: 1, Salutation: "李老师",
					FactSnapshots: []domain.FactSnapshot{
						{FactID: "F2", Content: "客户投诉 2 次。", Anchors: []string{"2次", "客户投诉"}},
					},
					Sentences: []domain.Sentence{
						{ID: "s1", Index: 1, Text: "李老师，您好。", AddressUsed: true},
						{ID: "s2", Index: 2, Text: "期间客户投诉 2 次。", FactIDs: []string{"F2"}},
					},
				}},
			},
		},
	}

	// 事实 F1 的日期变更；BR-A 的称谓同时被修改。
	fb.Facts[0].Content = "支付模块原定 12月5日上线。"
	fb.Facts[0].Anchors = []string{"12月5日", "支付模块"}
	fb.Branches[0].Salutation = "林工"

	Annotate(fb)

	a := &fb.Branches[0]
	if a.Status != domain.BranchStale {
		t.Errorf("BR-A should be stale, got %s", a.Status)
	}
	versionA := a.Versions[0]
	if !versionA.Sentences[0].Affected {
		t.Errorf("greeting with old salutation should be marked: %+v", versionA.Sentences[0])
	}
	if len(versionA.Sentences[0].AffectedReasons) == 0 {
		t.Error("greeting should carry salutation change reason")
	}
	if !versionA.Sentences[1].Affected {
		t.Errorf("F1 sentence should be marked affected: %+v", versionA.Sentences[1])
	}
	if len(a.AffectedSentenceIDs) != 2 {
		t.Errorf("BR-A expected 2 affected sentences, got %v", a.AffectedSentenceIDs)
	}
	if versionA.Sentences[2].Affected {
		t.Error("closing sentence without fact/address link should not be affected")
	}

	b := &fb.Branches[1]
	if b.Status != domain.BranchCurrent {
		t.Errorf("BR-B (unrelated fact) should stay current, got %s", b.Status)
	}
	for _, s := range b.Versions[0].Sentences {
		if s.Affected {
			t.Errorf("BR-B sentence %s should not be affected: %v", s.ID, s.AffectedReasons)
		}
	}

	report := BuildImpactReport(fb)
	if len(report.StaleBranchIDs) != 1 || report.StaleBranchIDs[0] != "BR-A" {
		t.Errorf("impact stale branches = %v, want [BR-A]", report.StaleBranchIDs)
	}
	if len(report.UnaffectedBranchIDs) != 1 || report.UnaffectedBranchIDs[0] != "BR-B" {
		t.Errorf("unaffected branches = %v, want [BR-B]", report.UnaffectedBranchIDs)
	}
}

func TestAlignSentencesGroupsByFact(t *testing.T) {
	t.Parallel()
	left := []domain.Sentence{
		{ID: "l1", Index: 1, Text: "林晓，今天同步反馈。", AddressUsed: true},
		{ID: "l2", Index: 2, Text: "支付模块于 11月30日上线，比计划延迟 2天。", FactIDs: []string{"F1"}},
		{ID: "l3", Index: 3, Text: "感谢投入。"},
	}
	right := []domain.Sentence{
		{ID: "r1", Index: 1, Text: "林晓，同步一条反馈。", AddressUsed: true},
		{ID: "r2", Index: 2, Text: "支付模块 11月30日上线。", FactIDs: []string{"F1"}},
		{ID: "r3", Index: 3, Text: "建议提前 3天同步风险。", FactIDs: []string{"F4"}},
		{ID: "r4", Index: 4, Text: "有问题随时对齐。"},
	}
	pairs := AlignSentences(left, right)
	if len(pairs) < 3 {
		t.Fatalf("expected aligned pairs, got %d", len(pairs))
	}
	var factPairFound bool
	for _, p := range pairs {
		if p.Left != nil && p.Right != nil &&
			len(p.Left.FactIDs) > 0 && p.Left.FactIDs[0] == "F1" && p.Right.FactIDs[0] == "F1" {
			factPairFound = true
			if p.Kind == domain.PairOnlyLeft || p.Kind == domain.PairOnlyRight {
				t.Errorf("fact-linked sentences must pair: %+v", p)
			}
		}
	}
	if !factPairFound {
		t.Error("F1 sentences were not aligned together")
	}
}

func TestContainsAnchorNormalizesSpaces(t *testing.T) {
	t.Parallel()
	if !containsAnchor("上线时间是 11 月 30 日。", "11月30日") {
		t.Error("normalized anchor should match spaced text")
	}
	if containsAnchor("没有日期", "11月30日") {
		t.Error("anchor should not match absent text")
	}
}

func TestAlignFactSentencesMatchSameSection(t *testing.T) {
	t.Parallel()
	left := []domain.Sentence{
		{ID: "l1", Index: 1, Section: domain.SectionGreeting, Text: "林晓，今天同步反馈。", AddressUsed: true},
		{ID: "l2", Index: 2, Section: domain.SectionFact, Text: "客户投诉了 2 次，团队压力较大。", FactIDs: []string{"F2"}},
		{ID: "l3", Index: 3, Section: domain.SectionClosing, Text: "感谢投入。"},
	}
	right := []domain.Sentence{
		{ID: "r1", Index: 1, Section: domain.SectionGreeting, Text: "李老师，很高兴聊聊表现。", AddressUsed: true},
		{ID: "r2", Index: 2, Section: domain.SectionFact, Text: "期间客户投诉 2 次。", FactIDs: []string{"F2"}},
		{ID: "r3", Index: 3, Section: domain.SectionImpact, Text: "质量与客户侧影响已经出现。", FactIDs: []string{"F2"}},
		{ID: "r4", Index: 4, Section: domain.SectionSuggestion, Text: "下一步建议补充监控告警。", FactIDs: []string{"F2"}},
		{ID: "r5", Index: 5, Section: domain.SectionClosing, Text: "我们一起定下成长目标。"},
	}
	pairs := AlignSentences(left, right)
	var factPair *domain.SentencePair
	for i := range pairs {
		p := &pairs[i]
		if p.Left != nil && p.Right != nil && p.Left.ID == "l2" {
			factPair = p
		}
	}
	if factPair == nil {
		t.Fatalf("l2 should be aligned to a right sentence, pairs: %+v", pairs)
	}
	if factPair.Right.ID != "r2" {
		t.Errorf("fact sentence should align to same-section fact sentence r2, got %s", factPair.Right.ID)
	}
}

func TestGenerateForAllCatalogSamplesAndStyles(t *testing.T) {
	t.Parallel()
	cat, err := catalog.Load(filepath.Join("..", "..", "data", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	m := NewMock()
	tpl := cat.Templates[0]
	for _, sample := range cat.Samples {
		sample := sample
		t.Run(sample.ID, func(t *testing.T) {
			t.Parallel()
			facts := m.ExtractFacts(sample.RawText)
			if len(facts) == 0 {
				t.Fatal("expected facts extracted")
			}
			constraints := make([]domain.FactConstraint, 0, len(facts))
			for _, fact := range facts {
				constraints = append(constraints, domain.FactConstraint{FactID: fact.ID, Required: true})
			}
			for _, style := range []string{domain.StyleFactClear, domain.StyleImprovement, domain.StyleConcise} {
				result, err := m.Generate(context.Background(), GenerateRequest{
					Style: style, RecipientLabel: "员工本人", Salutation: "王芳",
					Template: tpl, Facts: facts, Constraints: constraints,
				})
				if err != nil {
					t.Fatalf("%s/%s generate: %v", sample.ID, style, err)
				}
				for _, report := range result.FactReports {
					if report.Required && !report.Preserved {
						t.Errorf("%s/%s fact %s missing anchors %v", sample.ID, style, report.FactID, report.MissingAnchors)
					}
				}
			}
		})
	}
}

package notes

import (
	"strings"
	"testing"
)

func TestMockAnalyzeStructuredNotes(t *testing.T) {
	text := `第一章 机器学习基础
概念：监督学习
摘要：从带标签样本学习映射。
示例：邮件分类；房价预测
待复习问题：训练集和测试集有什么区别？；什么是泛化？
复习清单：能区分训练集与测试集

概念：过拟合
摘要：模型记住训练噪声。
示例：决策树过深。
待复习问题：过拟合有什么信号？`

	draft := (MockModel{}).Analyze(text)
	if len(draft.Concepts) != 2 {
		t.Fatalf("expected 2 concepts, got %d", len(draft.Concepts))
	}
	first := draft.Concepts[0]
	if first.Title != "监督学习" {
		t.Fatalf("unexpected title: %q", first.Title)
	}
	if first.Chapter != "第一章 机器学习基础" {
		t.Fatalf("unexpected chapter: %q", first.Chapter)
	}
	if !strings.Contains(first.Summary, "带标签样本") {
		t.Fatalf("summary was not captured: %q", first.Summary)
	}
	if len(first.Examples) != 2 {
		t.Fatalf("expected 2 examples, got %d: %#v", len(first.Examples), first.Examples)
	}
	if len(first.ReviewQuestions) != 2 {
		t.Fatalf("expected 2 questions, got %d: %#v", len(first.ReviewQuestions), first.ReviewQuestions)
	}
	if len(first.Checklist) < 2 {
		t.Fatalf("expected generated checklist, got %#v", first.Checklist)
	}
	if len(draft.Concepts[1].Examples) == 0 || len(draft.Concepts[1].ReviewQuestions) == 0 {
		t.Fatal("mock should fill missing generated output")
	}
}

func TestMockAnalyzeFallback(t *testing.T) {
	text := "今天讨论了梯度下降。它沿着损失函数梯度方向更新参数。学习率太大会导致震荡。"
	draft := (MockModel{}).Analyze(text)
	if len(draft.Concepts) != 1 {
		t.Fatalf("expected fallback concept, got %d", len(draft.Concepts))
	}
	concept := draft.Concepts[0]
	if concept.Title == "" || concept.Summary == "" {
		t.Fatal("fallback concept must have title and summary")
	}
	if len(concept.Examples) == 0 || len(concept.ReviewQuestions) == 0 || len(concept.Checklist) == 0 {
		t.Fatal("fallback concept must include examples, questions and checklist")
	}
}

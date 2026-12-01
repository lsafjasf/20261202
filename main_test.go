package main

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore(filepath.Join(t.TempDir(), "state.json"))
	return s
}

func TestValidateQuestionPayload(t *testing.T) {
	tests := []struct {
		name    string
		typ     QuestionType
		options []string
		answer  []int
		wantErr bool
	}{
		{"单选唯一答案", QTypeSingle, []string{"a", "b", "c"}, []int{1}, false},
		{"单选多答案报错", QTypeSingle, []string{"a", "b"}, []int{0, 1}, true},
		{"多选至少两个", QTypeMultiple, []string{"a", "b", "c"}, []int{0}, true},
		{"多选合法", QTypeMultiple, []string{"a", "b", "c"}, []int{0, 2}, false},
		{"答案重复不唯一", QTypeMultiple, []string{"a", "b", "c"}, []int{0, 0}, true},
		{"下标越界", QTypeSingle, []string{"a", "b"}, []int{2}, true},
		{"判断固定两项", QTypeJudge, []string{"正确", "错误"}, []int{0}, false},
		{"判断三项报错", QTypeJudge, []string{"正确", "错误", "未知"}, []int{0}, true},
		{"空答案", QTypeSingle, []string{"a", "b"}, []int{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateQuestionPayload(tt.typ, "题干内容", tt.options, tt.answer)
			if (err != nil) != tt.wantErr {
				t.Fatalf("got err=%v, wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestQuestionHashStableAndDistinct(t *testing.T) {
	h1 := questionHash("c1", "ch1", QTypeSingle, "题干", []string{"A", "B"})
	h2 := questionHash("c1", "ch1", QTypeSingle, "题干", []string{"A", "B"})
	if h1 != h2 {
		t.Fatal("相同题目哈希应稳定")
	}
	h3 := questionHash("c1", "ch1", QTypeSingle, "题干", []string{"A", "C"})
	if h1 == h3 {
		t.Fatal("不同选项哈希应不同")
	}
	h4 := questionHash("c2", "ch1", QTypeSingle, "题干", []string{"A", "B"})
	if h1 == h4 {
		t.Fatal("不同课程的题目哈希应不同")
	}
}

func TestGeneratorBuildsCandidates(t *testing.T) {
	g := NewGenerator()
	ch := &Chapter{
		ID:      "chap1",
		Title:   "测试章节",
		Version: 1,
		Content: "TCP 是面向连接的可靠传输协议，通信前需要通过三次握手建立连接。" +
			"UDP 是无连接的轻量传输协议，不保证可靠交付但时延较低。" +
			"流量控制与拥塞控制是 TCP 保证网络稳定性的两项关键机制。",
	}
	cands := g.BuildCandidates(ch, []QuestionType{QTypeSingle, QTypeMultiple, QTypeJudge}, 6)
	if len(cands) == 0 {
		t.Fatal("应至少生成一个候选题目")
	}
	for _, c := range cands {
		if err := validateQuestionPayload(c.Type, c.Stem, c.Options, c.Answer); err != nil {
			t.Fatalf("候选题目未通过校验: %v", err)
		}
		if c.Evidence == "" {
			t.Fatal("候选题目必须保留原文依据")
		}
	}
	// 同版本同输入必须可复现。
	again := g.BuildCandidates(ch, []QuestionType{QTypeSingle, QTypeMultiple, QTypeJudge}, 6)
	if len(again) != len(cands) {
		t.Fatal("生成结果数量应稳定")
	}
	for i := range cands {
		if cands[i].Stem != again[i].Stem {
			t.Fatalf("第 %d 题题干不一致，mock 生成应可复现", i)
		}
	}
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// validateQuestionPayload 校验题型、选项与答案：答案必须非空、下标合法且唯一。
func validateQuestionPayload(t QuestionType, stem string, options []string, answer []int) error {
	if !validQuestionType(t) {
		return fmt.Errorf("不支持的题型: %q", t)
	}
	if strings.TrimSpace(stem) == "" {
		return errors.New("题干不能为空")
	}
	if len(answer) == 0 {
		return errors.New("答案不能为空")
	}
	seen := map[int]bool{}
	for _, idx := range answer {
		if idx < 0 || idx >= len(options) {
			return fmt.Errorf("答案下标 %d 越界（共 %d 个选项）", idx, len(options))
		}
		if seen[idx] {
			return fmt.Errorf("答案不唯一：下标 %d 重复出现", idx)
		}
		seen[idx] = true
		if strings.TrimSpace(options[idx]) == "" {
			return fmt.Errorf("选项 %d 内容为空", idx)
		}
	}
	switch t {
	case QTypeSingle, QTypeJudge:
		if len(answer) != 1 {
			return fmt.Errorf("%s 题必须且只能有一个正确答案", t)
		}
	case QTypeMultiple:
		if len(answer) < 2 {
			return errors.New("多选题至少需要两个正确答案")
		}
	}
	if t == QTypeJudge && len(options) != 2 {
		return errors.New("判断题选项固定为 正确/错误 两项")
	}
	if t != QTypeJudge && len(options) < 2 {
		return errors.New("选择题至少需要两个选项")
	}
	return nil
}

// questionHash 计算课程内题目去重指纹：题干与选项归一化后参与哈希。
func questionHash(courseID, chapterID string, t QuestionType, stem string, options []string) string {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.TrimSpace(s)), "") }
	opts := make([]string, len(options))
	for i, o := range options {
		opts[i] = norm(o)
	}
	raw := strings.Join([]string{
		courseID,
		chapterID,
		string(t),
		norm(stem),
		strings.Join(opts, "|"),
	}, "\x00")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16])
}

// uniqueSortedCopy 对答案下标去重排序，便于比较与落盘。
func uniqueSortedCopy(in []int) []int {
	set := map[int]bool{}
	for _, v := range in {
		set[v] = true
	}
	out := make([]int, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

package main

import (
	"fmt"
	"strings"
	"time"
)

// gradeAnswer 是本地 mock 评分模型：按规则要点匹配关键词打分，
// 定位答案中的错误表述，并为未覆盖要点生成提示与复习段落。
func gradeAnswer(q Question, rule ScoringRule, answer, submissionID string, rejudged bool) Feedback {
	fb := Feedback{
		ID:           newID("fb"),
		SubmissionID: submissionID,
		RuleVersion:  rule.Version,
		Rejudged:     rejudged,
		CreatedAt:    time.Now(),
	}
	lower := strings.ToLower(answer)

	weightOf := map[string]int{}
	for _, p := range rule.Points {
		weightOf[p.KeyPointID] = p.Weight
		fb.MaxScore += p.Weight
	}

	for _, kp := range q.KeyPoints {
		weight, inRule := weightOf[kp.ID]
		covered := false
		for _, kw := range kp.Keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				covered = true
				break
			}
		}
		if covered {
			if inRule {
				fb.Score += weight
			}
			continue
		}
		fb.Errors = append(fb.Errors, ErrorItem{
			Location: "答案整体",
			Message:  fmt.Sprintf("缺少要点：%s", kp.Text),
		})
		fb.Hints = append(fb.Hints, kp.Hint)
		fb.ReviewSections = append(fb.ReviewSections, kp.Section)
	}

	// 定位答案中出现的常见错误表述。
	runes := []rune(answer)
	for _, wp := range q.WrongPhrases {
		idx := strings.Index(lower, strings.ToLower(wp))
		if idx < 0 {
			continue
		}
		charPos := len([]rune(answer[:idx]))
		end := charPos + len([]rune(wp))
		if end > len(runes) {
			end = len(runes)
		}
		fb.Errors = append(fb.Errors, ErrorItem{
			Location: fmt.Sprintf("第 %d-%d 字「%s」", charPos+1, end, string(runes[charPos:end])),
			Message:  "此处表述有误，请对照复习段落修正",
		})
	}
	return fb
}

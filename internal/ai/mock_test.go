package ai

import (
	"testing"

	"feedback2card/internal/models"
)

func TestAnalyzeMarksPendingAndInfersPriority(t *testing.T) {
	fb := models.Feedback{
		ID:              "fb-1",
		Content:         "结算时支付失败，订单提交不上去",
		SubmissionCount: 4,
		AffectedUserIDs: []string{"u1", "u2"},
		Evidence: []models.Evidence{
			{Channel: "app_store", Excerpt: "评论", Count: 4},
		},
	}

	draft := Analyze(fb)
	if draft.Priority != "P0" {
		t.Fatalf("交易阻塞且多次上报应为 P0, got %s", draft.Priority)
	}
	if !draft.PendingFields["owner"] {
		t.Fatalf("mock 无法决定负责人，owner 必须标记待确认")
	}
	if draft.PendingFields["evidence"] {
		t.Fatalf("存在合并证据时 evidence 不应待确认")
	}
	if len(draft.Evidence) != 1 || draft.ProblemDescription == "" || draft.ExpectedOutcome == "" {
		t.Fatalf("草稿字段不完整: %+v", draft)
	}

	anonymous := fb
	anonymous.AffectedUserIDs = nil
	if !Analyze(anonymous).PendingFields["affected_users"] {
		t.Fatalf("缺少用户标识时 affected_users 应标记待确认")
	}
}

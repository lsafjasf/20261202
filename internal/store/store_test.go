package store

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}

func TestIngestDedupAndCrossChannelMerge(t *testing.T) {
	st := newTestStore(t)

	first, err := st.IngestFeedback("登录页面点击验证码没有反应", "wechat", "u1", "微信留言")
	if err != nil || first.Deduped {
		t.Fatalf("首次提交应为新反馈, got deduped=%v err=%v", first.Deduped, err)
	}

	same, err := st.IngestFeedback("登录页面点击验证码没有反应", "wechat", "u1", "微信留言")
	if err != nil || !same.Deduped || same.Merged {
		t.Fatalf("同渠道重复提交应去重且不合并, got deduped=%v merged=%v", same.Deduped, same.Merged)
	}
	if same.Feedback.SubmissionCount != 2 || len(same.Feedback.Evidence) != 1 {
		t.Fatalf("同渠道重复应累加次数而不新增证据, got %+v", same.Feedback)
	}

	cross, err := st.IngestFeedback("登录页面点击验证码没有反应", "weibo", "u2", "微博私信")
	if err != nil || !cross.Deduped || !cross.Merged {
		t.Fatalf("跨渠道重复应合并证据, got deduped=%v merged=%v", cross.Deduped, cross.Merged)
	}
	if len(cross.Feedback.Evidence) != 2 || len(cross.Feedback.AffectedUserIDs) != 2 {
		t.Fatalf("跨渠道证据与受影响用户应合并, got evidence=%d users=%v",
			len(cross.Feedback.Evidence), cross.Feedback.AffectedUserIDs)
	}

	other, err := st.IngestFeedback("完全不同的另一条反馈内容", "wechat", "u3", "其他")
	if err != nil || other.Deduped {
		t.Fatalf("不同内容应生成新反馈")
	}
	if got := len(st.ListFeedbacks()); got != 5 {
		t.Fatalf("3 条种子反馈外加 2 条新反馈，总数应为 5, got %d", got)
	}
}

func TestCardVersioningOnPriorityOrOwnerChange(t *testing.T) {
	st := newTestStore(t)
	ingested, err := st.IngestFeedback("支付时一直转圈最后支付失败", "app_store", "u9", "评论")
	if err != nil {
		t.Fatal(err)
	}

	base := CardInput{
		ProblemDescription: "支付链路失败",
		AffectedUsers:      "u9",
		Evidence:           []string{"[app_store] 评论（1 次上报）"},
		ExpectedOutcome:    "支付成功",
		Priority:           "P2",
		Owner:              "",
		PendingFields:      map[string]bool{"owner": true},
		InPool:             true,
	}

	card, err := st.CreateCard(ingested.Feedback.ID, base)
	if err != nil {
		t.Fatalf("create card: %v", err)
	}
	if len(card.History) != 1 || card.History[0].Reason != "created" {
		t.Fatalf("建卡应写入 v1 created, got %+v", card.History)
	}

	edited := base
	edited.ProblemDescription = "支付链路失败（补充复现路径）"
	card, err = st.UpdateCard(card.ID, edited)
	if err != nil {
		t.Fatalf("update card: %v", err)
	}
	if len(card.History) != 1 {
		t.Fatalf("非优先级/负责人变更不应新增版本, got %d", len(card.History))
	}

	priorityChanged := base
	priorityChanged.Priority = "P0"
	priorityChanged.Reason = "交易阻塞升级"
	card, err = st.UpdateCard(card.ID, priorityChanged)
	if err != nil {
		t.Fatalf("priority update: %v", err)
	}
	if len(card.History) != 2 {
		t.Fatalf("优先级变化应保留旧版本, got %d", len(card.History))
	}
	old := card.History[1]
	if old.Snapshot.Priority != "P2" || card.Priority != "P0" {
		t.Fatalf("旧版本应保留 P2，当前为 P0, got old=%s new=%s", old.Snapshot.Priority, card.Priority)
	}
	if old.EvidenceBasis == "" {
		t.Fatalf("历史版本必须保留证据依据")
	}

	ownerChanged := priorityChanged
	ownerChanged.Owner = "李雷"
	card, err = st.UpdateCard(card.ID, ownerChanged)
	if err != nil {
		t.Fatalf("owner update: %v", err)
	}
	if len(card.History) != 3 || card.History[2].Snapshot.Owner != "" {
		t.Fatalf("负责人变化应保留负责人为空的旧版本, got %+v", card.History)
	}

	reloaded, err := Open(st.path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reloaded.GetCard(card.ID)
	if err != nil {
		t.Fatalf("get card after reopen: %v", err)
	}
	if len(got.History) != 3 {
		t.Fatalf("重启后历史版本应持久化, got %d", len(got.History))
	}
}

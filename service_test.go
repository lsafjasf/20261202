package main

import (
	"errors"
	"testing"
)

func seedCourseWithQuestions(t *testing.T) (*Service, *Course, *Chapter) {
	t.Helper()
	store := newTestStore(t)
	svc := NewService(store, NewGenerator())
	c, err := store.CreateCourse("测试课程")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := store.AddChapter(c.ID, "第一章",
		"TCP 是面向连接的可靠传输协议，通信前需要通过三次握手建立连接。"+
			"UDP 是无连接的轻量传输协议，不保证可靠交付但时延较低。"+
			"流量控制与拥塞控制是 TCP 保证网络稳定性的两项关键机制。")
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Generate(GenerateRequest{
		CourseID:  c.ID,
		ChapterID: ch.ID,
		Types:     []QuestionType{QTypeSingle, QTypeMultiple, QTypeJudge},
		Count:     5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) == 0 {
		t.Fatal("应生成题目")
	}
	return svc, c, ch
}

func TestGenerateDedupAcrossCalls(t *testing.T) {
	svc, c, ch := seedCourseWithQuestions(t)
	first := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID})

	// 相同章节版本再次生成，全部候选都应因哈希去重被跳过。
	res, err := svc.Generate(GenerateRequest{
		CourseID:  c.ID,
		ChapterID: ch.ID,
		Types:     []QuestionType{QTypeSingle, QTypeMultiple, QTypeJudge},
		Count:     5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 0 {
		t.Fatalf("重复生成不应创建新题，实际创建 %d 道", len(res.Created))
	}
	second := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID})
	if len(first) != len(second) {
		t.Fatalf("题目数量不应变化: %d vs %d", len(first), len(second))
	}
}

func TestChapterUpdateInvalidatesQuestionsAndPapers(t *testing.T) {
	svc, c, ch := seedCourseWithQuestions(t)
	questions := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID})
	ids := make([]string, 0, len(questions))
	for _, q := range questions {
		ids = append(ids, q.ID)
	}
	paper, err := svc.store.CreatePaper(c.ID, "单元测验", ids)
	if err != nil {
		t.Fatal(err)
	}
	if paper.Stale {
		t.Fatal("新试卷不应是过期状态")
	}

	// 更新章节：版本 +1，旧题失效，试卷过期。
	upd, err := svc.store.UpdateChapter(c.ID, ch.ID, ch.Title, ch.Content+"补充：HTTP 属于应用层协议。")
	if err != nil {
		t.Fatal(err)
	}
	if upd.Chapter.Version != 2 {
		t.Fatalf("章节版本应为 2，实际 %d", upd.Chapter.Version)
	}
	if len(upd.InvalidatedQuestions) != len(ids) {
		t.Fatalf("应失效 %d 道题，实际 %d", len(ids), len(upd.InvalidatedQuestions))
	}
	if len(upd.StalePapers) != 1 || upd.StalePapers[0] != paper.ID {
		t.Fatalf("受影响试卷标记错误: %v", upd.StalePapers)
	}

	for _, q := range svc.store.ListQuestions(QuestionFilter{CourseID: c.ID, IncludeInvalid: true}) {
		if q.Valid || q.InvalidReason == "" {
			t.Fatalf("题目 %s 应被标记失效并附带原因", q.ID)
		}
	}
	got, err := svc.store.GetPaper(paper.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stale || len(got.StaleReasons) == 0 {
		t.Fatal("试卷应带过期原因")
	}
}

func TestRegenerateOnlyAffectsTargetChapter(t *testing.T) {
	svc, c, ch1 := seedCourseWithQuestions(t)
	ch2, err := svc.store.AddChapter(c.ID, "第二章",
		"网络层的核心设备是路由器，它依据 IP 地址进行分组转发。"+
			"数据链路层通过 MAC 地址在局域网内完成帧的寻址与交付。")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Generate(GenerateRequest{
		CourseID: c.ID, ChapterID: ch2.ID,
		Types: []QuestionType{QTypeSingle, QTypeJudge}, Count: 3,
	}); err != nil {
		t.Fatal(err)
	}

	// 先让 ch1 升版并失效题目，再只重算 ch1。
	if _, err := svc.store.UpdateChapter(c.ID, ch1.ID, ch1.Title,
		ch1.Content+"补充：三次握手的报文分别是 SYN、SYN-ACK 与 ACK。"); err != nil {
		t.Fatal(err)
	}
	beforeCh2 := svc.store.ListQuestions(QuestionFilter{ChapterID: ch2.ID})

	res, err := svc.Regenerate(GenerateRequest{
		CourseID: c.ID, ChapterID: ch1.ID,
		Types: []QuestionType{QTypeSingle, QTypeMultiple, QTypeJudge}, Count: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) == 0 {
		t.Fatal("重算后应产生新题")
	}
	afterCh2 := svc.store.ListQuestions(QuestionFilter{ChapterID: ch2.ID})
	if len(beforeCh2) != len(afterCh2) {
		t.Fatal("未更新章节的题目不应被重算")
	}
	for _, q := range afterCh2 {
		if !q.Valid || q.ChapterVersion != 1 {
			t.Fatal("第二章题目应保持 v1 且有效")
		}
	}

	all := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID, IncludeInvalid: true})
	var invalidKept int
	for _, q := range all {
		if q.ChapterID == ch1.ID && !q.Valid {
			invalidKept++
		}
		if q.Valid && q.ChapterID == ch1.ID && q.ChapterVersion != 2 {
			t.Fatal("重算的新题必须绑定章节 v2")
		}
	}
	if invalidKept == 0 {
		t.Fatal("失效旧题应保留留痕，不能被静默删除")
	}
}

func TestUpdateQuestionRejectsDuplicateAndBadAnswer(t *testing.T) {
	svc, c, _ := seedCourseWithQuestions(t)
	questions := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID})
	target, other := questions[0], questions[1]
	originalHash := target.Hash
	originalStem := target.Stem

	// 改成与另一题完全相同的题干与选项，应触发去重冲突。
	edit := QuestionEdit{
		Type: other.Type, Stem: other.Stem, Options: other.Options,
		Answer: other.Answer, Explanation: other.Explanation,
	}
	_, err := svc.store.UpdateQuestion(target.ID, edit)
	if !errors.Is(err, errConflict) {
		t.Fatalf("重复题目应返回 conflict，实际 %v", err)
	}

	// 非法答案（下标越界）应被拒绝，原题保持不变。
	bad := QuestionEdit{
		Type: QTypeSingle, Stem: "新的题干", Options: []string{"A", "B"},
		Answer: []int{5}, Explanation: "x",
	}
	if _, err := svc.store.UpdateQuestion(target.ID, bad); err == nil {
		t.Fatal("越界答案必须校验失败")
	}
	got, _ := svc.store.GetQuestion(target.ID)
	if got.Stem != originalStem {
		t.Fatal("校验失败时不应改动原题目")
	}

	// 合法修改应成功并更新哈希。
	ok := QuestionEdit{
		Type: QTypeSingle, Stem: "教师修订后的全新题干", Options: []string{"甲", "乙", "丙"},
		Answer: []int{2}, Explanation: "教师补充的解析",
	}
	updated, err := svc.store.UpdateQuestion(target.ID, ok)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Hash == originalHash {
		t.Fatal("修改后哈希应变化")
	}
}

func TestDeleteQuestionMarksPaperStale(t *testing.T) {
	svc, c, _ := seedCourseWithQuestions(t)
	questions := svc.store.ListQuestions(QuestionFilter{CourseID: c.ID})
	paper, err := svc.store.CreatePaper(c.ID, "删除测试卷", []string{questions[0].ID, questions[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.store.DeleteQuestion(questions[0].ID); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.store.GetPaperDetail(paper.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Paper.Stale || len(detail.Missing) != 1 || detail.Missing[0] != questions[0].ID {
		t.Fatal("删题后试卷应过期并记录缺失题目")
	}
}

func TestStatePersistenceRoundTrip(t *testing.T) {
	svc, c, _ := seedCourseWithQuestions(t)
	path := svc.store.path
	reloaded := NewStore(path)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.GetCourse(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != c.Title {
		t.Fatal("重新加载后课程数据不一致")
	}
	if len(reloaded.ListQuestions(QuestionFilter{CourseID: c.ID})) == 0 {
		t.Fatal("重新加载后题目丢失")
	}
}

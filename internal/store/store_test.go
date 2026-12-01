package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"formhelp/internal/model"
)

func TestStateAtomicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.HasState() {
		t.Fatal("空目录不应已有状态")
	}
	initial := &model.State{
		FormTitle: "测试表单",
		Fields:    []*model.Field{{ID: "f1", Label: "字段一", Type: model.TypeText}},
		Events:    []model.Event{},
	}
	if err := st.Replace(initial); err != nil {
		t.Fatal(err)
	}
	if !st.HasState() {
		t.Fatal("Replace 后应存在状态文件")
	}
	if _, err := os.Stat(filepath.Join(dir, StateFile)); err != nil {
		t.Fatalf("state.json 未写入: %v", err)
	}

	err = st.Mutate(func(s *model.State) error {
		AddEvent(s, "test", "f1", "一条测试事件", map[string]any{"k": "v"})
		f := s.Fields[0]
		f.Label = "字段一改"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// 重新打开，验证落盘内容。
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	snap := st2.Snapshot()
	if snap.FormTitle != "测试表单" || len(snap.Fields) != 1 || snap.Fields[0].Label != "字段一改" {
		t.Fatalf("状态回读错误: %+v", snap.Fields)
	}
	if len(snap.Events) != 1 || snap.Events[0].Type != "test" {
		t.Fatalf("事件未持久化: %+v", snap.Events)
	}

	// 不应残留临时文件。
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" || len(e.Name()) > 7 && e.Name()[:7] == ".state-" {
			t.Fatalf("存在残留临时文件: %s", e.Name())
		}
	}
}

func TestModelCallsJSONL(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Replace(&model.State{FormTitle: "calls", Fields: []*model.Field{}, Events: []model.Event{}}); err != nil {
		t.Fatal(err)
	}
	call := model.ModelCall{ID: "m1", At: time.Now(), Model: "mock", FieldID: "f1", Prompt: "p", Output: "o", Tokens: 3}
	if err := st.AppendModelCall(call); err != nil {
		t.Fatal(err)
	}
	got := st.ModelCalls()
	if len(got) != 1 || got[0].ID != "m1" {
		t.Fatalf("内存调用记录错误: %+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, CallsFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || !strings.Contains(string(raw), `"m1"`) {
		t.Fatalf("JSONL 日志内容异常: %s", raw)
	}
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.ModelCalls()) != 1 {
		t.Fatal("重新打开后应从 JSONL 恢复调用记录")
	}
	if err := st2.ResetModelCalls(); err != nil {
		t.Fatal(err)
	}
	if len(st2.ModelCalls()) != 0 {
		t.Fatal("重置后内存记录应清空")
	}
}

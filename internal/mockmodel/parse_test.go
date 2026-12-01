package mockmodel

import "testing"

func TestSplitItems(t *testing.T) {
	raw := "1. 第一个条目\n- 第二个条目；第三部分。第四部分"
	items := SplitItems(raw)
	want := []string{"第一个条目", "第二个条目", "第三部分", "第四部分"}
	if len(items) != len(want) {
		t.Fatalf("got %v, want %v", items, want)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("item %d = %q, want %q", i, items[i], want[i])
		}
	}
}

func TestStableKeyAcrossPunctuation(t *testing.T) {
	a := Parse("用户可以在订单列表页导出 CSV 报表")[0]
	b := Parse("用户可以在订单列表页导出 CSV 报表！")[0]
	if a.Key != b.Key {
		t.Fatalf("标点变化不应改变稳定标识: %s vs %s", a.Key, b.Key)
	}
}

func TestSignatureSubsetOnSplit(t *testing.T) {
	parent := Parse("管理员可以禁用账号，操作需要二次确认")[0]
	child := Parse("管理员可以禁用账号")[0]
	pset := map[string]bool{}
	for _, g := range parent.Signature {
		pset[g] = true
	}
	for _, g := range child.Signature {
		if !pset[g] {
			t.Fatalf("拆分后的子条目签名应被父条目包含，越界 gram: %q", g)
		}
	}
}

func TestGenerateTasksThreeTypes(t *testing.T) {
	items := Parse("1. 登录页面支持手机号验证码登录，有效期待定")
	seq := 0
	tasks := GenerateTasks(items, "登录页面支持手机号验证码登录，有效期待定", &seq)
	if len(tasks) != 3 {
		t.Fatalf("每个条目应生成 3 个任务，实际 %d", len(tasks))
	}
	types := map[string]bool{}
	for _, task := range tasks {
		types[task.Type] = true
		if len(task.MissingInfo) == 0 {
			t.Fatalf("含待定内容应标注缺失信息: %s", task.ID)
		}
		if len(task.Criteria) == 0 {
			t.Fatalf("任务应带验收条件: %s", task.ID)
		}
	}
	for _, typ := range []string{"dev", "test", "accept"} {
		if !types[typ] {
			t.Fatalf("缺少任务类型 %s", typ)
		}
	}
}

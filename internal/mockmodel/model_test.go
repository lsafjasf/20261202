package mockmodel

import "testing"

func TestParseNaturalLanguageActions(t *testing.T) {
	model := New()
	parsed := model.Parse([]string{
		"完成接口设计，预计 2.5 小时，截止 2026-12-15",
		"联调支付链路，依赖 #1，目前被第三方阻塞，90 分钟",
		"写复盘文档 45 分钟",
	})

	if len(parsed) != 3 {
		t.Fatalf("应解析出 3 条行动项，实际: %d", len(parsed))
	}
	if parsed[0].DurationMin != 150 || parsed[0].Due != "2026-12-15" {
		t.Fatalf("首项时长与截止时间解析错误: %+v", parsed[0])
	}
	if !parsed[1].Blocked || len(parsed[1].DependsOn) != 1 || parsed[1].DependsOn[0] != 1 {
		t.Fatalf("阻塞与依赖解析错误: %+v", parsed[1])
	}
	if parsed[1].DurationMin != 90 {
		t.Fatalf("分钟时长解析错误: %+v", parsed[1])
	}
	if parsed[2].DurationMin != 45 {
		t.Fatalf("默认/显式分钟时长解析错误: %+v", parsed[2])
	}
	if len(model.Logs()) != 1 {
		t.Fatal("mock 调用应记录一条日志")
	}
}

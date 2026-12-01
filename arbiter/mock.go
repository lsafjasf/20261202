package main

import (
	"fmt"
	"strings"
)

// 本地 mock 模型清单。版本与计价均为模拟数据，仅用于演示成本留痕。
var modelCatalog = map[Role]struct {
	Model   string
	Version string
	InRate  float64 // 每千输入 token 美元
	OutRate float64 // 每千输出 token 美元
}{
	RolePrimary: {"helios-llm", "2.4.1", 0.002, 0.008},
	RoleBackup:  {"atlas-llm", "1.7.3", 0.0015, 0.006},
}

// mockClaim 是场景脚本中的单条事实主张。
type mockClaim struct {
	Subject   string
	Predicate string
	Object    string
}

// mockTurn 描述某个模型在某一轮应当输出的内容。
type mockTurn struct {
	Summary string
	Claims  []mockClaim
	Story   string
}

// scenario 定义一个仲裁请求在两个模型上的完整脚本。
type scenario struct {
	Name    string
	Prompt  string
	Primary []mockTurn
	Backup  []mockTurn
}

// scenarios 是内置的本地 mock 场景库。
var scenarios = map[string]scenario{
	"temperature": {
		Name:   "设备温度核查",
		Prompt: "请核查机柜 A 温度传感器 TS-01 的最新读数、阈值与告警状态，并说明数据来源。",
		Primary: []mockTurn{
			{
				Summary: "传感器 TS-01 当前读数高于告警阈值，处于告警状态。",
				Story:   "运维巡检显示，机柜 A 的 TS-01 传感器读数偏高，已触发高温告警。",
				Claims: []mockClaim{
					{"TS-01", "当前温度", "38.2 摄氏度"},
					{"TS-01", "告警阈值", "35.0 摄氏度"},
					{"TS-01", "告警状态", "告警中"},
					{"TS-01", "数据来源", "DCIM 采集网关"},
				},
			},
			{
				Summary: "重答后确认读数 36.6 摄氏度，仍略高于阈值，维持告警。",
				Story:   "重新核对采集网关原始报文后，修正了 TS-01 的读数，告警结论不变。",
				Claims: []mockClaim{
					{"TS-01", "当前温度", "36.6 摄氏度"},
					{"TS-01", "告警阈值", "35.0 摄氏度"},
					{"TS-01", "告警状态", "告警中"},
					{"TS-01", "数据来源", "DCIM 采集网关"},
				},
			},
		},
		Backup: []mockTurn{
			{
				Summary: "传感器 TS-01 读数 36.6 摄氏度，超过阈值后处于告警状态。",
				Story:   "备用链路返回的读数为 36.6 摄氏度，结合阈值判断当前应处于告警状态。",
				Claims: []mockClaim{
					{"TS-01", "当前温度", "36.6 摄氏度"},
					{"TS-01", "告警阈值", "35.0 摄氏度"},
					{"TS-01", "告警状态", "告警中"},
					{"TS-01", "数据来源", "DCIM 采集网关"},
				},
			},
		},
	},
	"revenue": {
		Name:   "季度营收口径核对",
		Prompt: "汇总云产品线第三季度营收、同比增速与是否达成季度目标，注明统计口径。",
		Primary: []mockTurn{
			{
				Summary: "云产品线 Q3 营收同比增长，已达成季度目标。",
				Story:   "财务快报口径下，云产品线第三季度营收保持双位数增长，目标顺利达成。",
				Claims: []mockClaim{
					{"云产品线", "Q3 营收", "1.28 亿元"},
					{"云产品线", "同比增速", "18.5%"},
					{"云产品线", "季度目标", "已达成"},
					{"云产品线", "统计口径", "财务快报"},
				},
			},
		},
		Backup: []mockTurn{
			{
				Summary: "云产品线 Q3 营收同比增长，但未达成季度目标。",
				Story:   "按管理报表口径，云产品线营收虽有增长，但距离内部目标仍有缺口。",
				Claims: []mockClaim{
					{"云产品线", "Q3 营收", "1.21 亿元"},
					{"云产品线", "同比增速", "12.0%"},
					{"云产品线", "季度目标", "未达成"},
					{"云产品线", "统计口径", "管理报表"},
				},
			},
		},
	},
	"missing": {
		Name:   "安全通告信息补全",
		Prompt: "整理漏洞 CVE-2026-1147 的风险等级、受影响版本与缓解措施。",
		Primary: []mockTurn{
			{
				Summary: "该漏洞为高危，存在受影响版本，升级可缓解。",
				Story:   "通告显示该漏洞可被远程利用，建议尽快升级到修复版本。",
				Claims: []mockClaim{
					{"CVE-2026-1147", "风险等级", "高危"},
					{"CVE-2026-1147", "受影响版本", "2.3 至 2.8"},
					{"CVE-2026-1147", "缓解措施", "升级至 2.9"},
				},
			},
		},
		Backup: []mockTurn{
			{
				Summary: "该漏洞为高危，并给出临时规避手段；版本信息缺失。",
				Story:   "备用模型确认风险等级，并补充了临时规避建议，但未覆盖受影响版本。",
				Claims: []mockClaim{
					{"CVE-2026-1147", "风险等级", "高危"},
					{"CVE-2026-1147", "缓解措施", "限制管理端口访问"},
					{"CVE-2026-1147", "公告编号", "SVA-2026-1147"},
				},
			},
		},
	},
}

// renderRawText 把一轮脚本渲染成模型“原文”，结构化区块同时供解析器抽取。
func renderRawText(turn mockTurn, info struct {
	Model   string
	Version string
	InRate  float64
	OutRate float64
}, round int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "【%s %s 第 %d 轮响应】\n", info.Model, info.Version, round)
	fmt.Fprintf(&b, "摘要：%s\n\n", turn.Summary)
	b.WriteString("事实清单：\n")
	for _, cl := range turn.Claims {
		fmt.Fprintf(&b, "- %s | %s | %s\n", cl.Subject, cl.Predicate, cl.Object)
	}
	b.WriteString("\n陈述：\n")
	b.WriteString(turn.Story)
	b.WriteString("\n")
	return b.String()
}

// pickScenario 根据名称选择场景，未知名称回退到 temperature。
func pickScenario(name string) scenario {
	if sc, ok := scenarios[name]; ok {
		return sc
	}
	return scenarios["temperature"]
}

// turnFor 取某模型指定轮次（1 起）的脚本；超出脚本长度时重复最后一轮。
func turnFor(turns []mockTurn, round int) mockTurn {
	idx := round - 1
	if idx >= len(turns) {
		idx = len(turns) - 1
	}
	return turns[idx]
}

package main

import "time"

func seedData() StoreData {
	return StoreData{
		Submissions: []Submission{
			{
				ID:        "sub_lin_1",
				Person:    "林悦",
				Timezone:  "Asia/Shanghai",
				Date:      "2026-12-02",
				Yesterday: []string{"完成站会摘要页面的交互稿，和研发确认编辑与复制流程"},
				Today:     []string{"输出摘要页高保真稿", "跟进空状态和移动端适配"},
				Blockers: []BlockerInput{{
					Title: "设计稿验收等待产品确认", Owner: "林悦", Status: "open", Note: "需要确认信息层级",
				}},
				ReportedAt: parseTime("2026-12-01T15:40:00Z"),
				CreatedAt:  parseTime("2026-12-01T15:40:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_chen_prev",
				Person:    "陈曦",
				Timezone:  "America/Los_Angeles",
				Date:      "2026-12-01",
				Yesterday: []string{"梳理站会摘要的数据结构与接口约束"},
				Today:     []string{"完成摘要生成接口和 JSON 持久化", "补重复汇报的去重逻辑"},
				Blockers: []BlockerInput{{
					Title: "接口时区字段口径待统一", Owner: "陈曦", Status: "open", Note: "本地日期与 IANA 时区混用",
				}},
				ReportedAt: parseTime("2026-12-01T14:00:00Z"),
				CreatedAt:  parseTime("2026-12-01T14:00:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_maya_1",
				Person:    "Maya",
				Timezone:  "Asia/Singapore",
				Date:      "2026-12-02",
				Yesterday: []string{"汇总三时区团队昨日进展，标记重复汇报 6 条"},
				Today:     []string{"复核跨时区提交的时间排序"},
				Blockers: []BlockerInput{{
					Title: "欧洲与美西的日报时间边界不一致", Owner: "Maya", Status: "open", Note: "等待确认当地工作日边界",
				}},
				ReportedAt: parseTime("2026-12-01T15:45:00Z"),
				CreatedAt:  parseTime("2026-12-01T15:45:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_chen_1",
				Person:    "陈曦",
				Timezone:  "America/Los_Angeles",
				Date:      "2026-12-02",
				Yesterday: []string{"完成摘要生成接口和 JSON 持久化", "补重复汇报的去重逻辑"},
				Today:     []string{"接入本地 mock 模型", "优化阻塞项处理时间线", "复核跨时区提交的时间排序"},
				Blockers: []BlockerInput{{
					Title: "接口时区字段口径待统一", Owner: "陈曦", Status: "resolved", Note: "已统一为 IANA 时区",
				}},
				ReportedAt: parseTime("2026-12-01T15:55:00Z"),
				CreatedAt:  parseTime("2026-12-01T15:55:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_lin_2",
				Person:    "林悦",
				Timezone:  "Asia/Shanghai",
				Date:      "2026-12-02",
				Yesterday: []string{"完成站会摘要页面的交互稿，和研发确认编辑与复制流程", "同步了草稿保存的文案"},
				Today:     []string{"输出摘要页高保真稿", "整理主题标签与负责人展示规范"},
				Blockers: []BlockerInput{{
					Title: "设计稿验收等待产品确认", Owner: "陈曦", Status: "in_progress", Note: "陈曦接手接口侧确认",
				}},
				ReportedAt: parseTime("2026-12-01T16:02:00Z"),
				CreatedAt:  parseTime("2026-12-01T16:02:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_chen_2",
				Person:    "陈曦",
				Timezone:  "America/Los_Angeles",
				Date:      "2026-12-02",
				Yesterday: []string{"完成摘要生成接口和 JSON 持久化", "补重复汇报的去重逻辑", "修复保存草稿的幂等性"},
				Today:     []string{"接入本地 mock 模型", "优化阻塞项处理时间线", "联调编辑与复制流程"},
				Blockers: []BlockerInput{{
					Title: "接口时区字段口径待统一", Owner: "陈曦", Status: "resolved", Note: "接口已通过联调，保留历史处理记录",
				}},
				ReportedAt: parseTime("2026-12-01T16:08:00Z"),
				CreatedAt:  parseTime("2026-12-01T16:08:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_zhou_1",
				Person:    "周然",
				Timezone:  "Europe/Berlin",
				Date:      "2026-12-02",
				Yesterday: []string{"完成摘要卡片和负责人标签样式", "检查窄屏布局"},
				Today:     []string{"补充草稿列表和恢复入口"},
				Blockers: []BlockerInput{{
					Title: "窄屏下时间线换行拥挤", Owner: "周然", Status: "open", Note: "需要重排时间线卡片",
				}},
				ReportedAt: parseTime("2026-12-01T16:14:00Z"),
				CreatedAt:  parseTime("2026-12-01T16:14:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_maya_2",
				Person:    "Maya",
				Timezone:  "Asia/Singapore",
				Date:      "2026-12-02",
				Yesterday: []string{"汇总三时区团队昨日进展，标记重复汇报 6 条", "整理重复汇报的判定样例"},
				Today:     []string{"复核跨时区提交的时间排序", "确认延期事项的合并规则"},
				Blockers: []BlockerInput{{
					Title: "欧洲与美西的日报时间边界不一致", Owner: "陈曦", Status: "in_progress", Note: "陈曦统一时间为 IANA 时区",
				}},
				ReportedAt: parseTime("2026-12-01T16:20:00Z"),
				CreatedAt:  parseTime("2026-12-01T16:20:00Z"),
				Source:     "manual",
			},
			{
				ID:        "sub_zhou_2",
				Person:    "周然",
				Timezone:  "Europe/Berlin",
				Date:      "2026-12-02",
				Yesterday: []string{"完成摘要卡片和负责人标签样式", "补充移动端空状态"},
				Today:     []string{"补充草稿列表和恢复入口", "修复摘要卡片间距"},
				Blockers: []BlockerInput{{
					Title: "窄屏下时间线换行拥挤", Owner: "林悦", Status: "in_progress", Note: "林悦协助调整信息层级",
				}},
				ReportedAt: parseTime("2026-12-01T16:26:00Z"),
				CreatedAt:  parseTime("2026-12-01T16:26:00Z"),
				Source:     "manual",
			},
		},
	}
}

func parseTime(value string) time.Time {
	t, _ := time.Parse(time.RFC3339, value)
	return t
}

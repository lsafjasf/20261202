package main

import "duplicate-todos/internal/store"

func seedTasks() []store.Task {
	return []store.Task{
		{
			ID: "t-001", Title: "续费支付网关服务合同",
			Context: "当前支付网关授权即将到期，需要和供应商确认续费价格并完成合同签署，避免线上支付中断。",
			Project: "电商平台", Assignees: []string{"张伟"}, DueDate: "2026-12-15",
			Status: "active", CreatedAt: "2026-11-20T02:00:00Z", UpdatedAt: "2026-11-20T02:00:00Z",
		},
		{
			ID: "t-002", Title: "支付网关合同续费对接",
			Context: "支付网关服务授权下个月到期，需联系供应商确认续费报价、走合同签署流程，保证线上支付不中断。",
			Project: "财务系统", Assignees: []string{"张伟"}, DueDate: "2026-12-15",
			Status: "active", CreatedAt: "2026-11-21T02:00:00Z", UpdatedAt: "2026-11-21T02:00:00Z",
		},
		{
			ID: "t-003", Title: "更新官网博客发布流程文档",
			Context: "把新的内容审核与排版规范补充到博客发布流程文档，并通知内容团队按新流程执行。",
			Project: "市场增长", Assignees: []string{"李娜"}, DueDate: "2026-12-10",
			Status: "active", CreatedAt: "2026-11-22T02:00:00Z", UpdatedAt: "2026-11-22T02:00:00Z",
		},
		{
			ID: "t-004", Title: "博客发布流程文档更新",
			Context: "更新官网博客发布流程文档，加入最新的内容审核与排版规范，同步给内容团队按新流程执行。",
			Project: "市场增长", Assignees: []string{"李娜"}, DueDate: "2026-12-10",
			Status: "active", CreatedAt: "2026-11-23T02:00:00Z", UpdatedAt: "2026-11-23T02:00:00Z",
		},
		{
			ID: "t-005", Title: "Fix login page mobile layout bug",
			Context: "The login button overflows on small screens. Adjust the responsive CSS and verify on iPhone viewport.",
			Project: "Web App", Assignees: []string{"Chen"}, DueDate: "2026-12-08",
			Status: "active", CreatedAt: "2026-11-24T02:00:00Z", UpdatedAt: "2026-11-24T02:00:00Z",
		},
		{
			ID: "t-006", Title: "Login page layout bug on mobile devices",
			Context: "On mobile viewports the login button is cut off. We need a responsive CSS fix and testing on iPhone screen sizes.",
			Project: "Web App", Assignees: []string{"Chen"}, DueDate: "2026-12-08",
			Status: "active", CreatedAt: "2026-11-25T02:00:00Z", UpdatedAt: "2026-11-25T02:00:00Z",
		},
		{
			ID: "t-007", Title: "准备季度安全审计材料",
			Context: "整理访问控制清单、漏洞扫描报告和整改记录，提交给外部审计团队。",
			Project: "基础架构", Assignees: []string{"王强"}, DueDate: "2026-12-20",
			Status: "active", CreatedAt: "2026-11-26T02:00:00Z", UpdatedAt: "2026-11-26T02:00:00Z",
		},
		{
			ID: "t-008", Title: "季度安全审计材料整理与提交",
			Context: "整理访问控制清单、漏洞扫描报告和整改记录，作为季度安全审计材料提交给外部审计团队；本侧负责人和截止时间与基础架构侧不同。",
			Project: "合规中台", Assignees: []string{"赵敏"}, DueDate: "2026-12-28",
			Status: "active", CreatedAt: "2026-11-27T02:00:00Z", UpdatedAt: "2026-11-27T02:00:00Z",
		},
		{
			ID: "t-009", Title: "安排团队年度团建活动",
			Context: "调研两个团建场地并统计参与人数，月底前确定方案。",
			Project: "行政支持", Assignees: []string{"孙洁"}, DueDate: "2026-12-30",
			Status: "active", CreatedAt: "2026-11-28T02:00:00Z", UpdatedAt: "2026-11-28T02:00:00Z",
		},
		{
			ID: "t-010", Title: "升级 CI 构建节点到新版运行时",
			Context: "在灰度节点验证新版运行时的构建兼容性，确认无误后滚动升级全部构建节点。",
			Project: "效能平台", Assignees: []string{"周凯"}, DueDate: "2026-12-18",
			Status: "active", CreatedAt: "2026-11-29T02:00:00Z", UpdatedAt: "2026-11-29T02:00:00Z",
		},
	}
}

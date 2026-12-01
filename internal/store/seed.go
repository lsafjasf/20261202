package store

import "newsletter/internal/model"

// SeedArticles 返回首次启动时写入的已发布文章素材。
func SeedArticles() []model.Article {
	return []model.Article{
		{ID: "a1", Title: "Go 1.24 泛型类型别名正式落地", Topic: "后端技术", Summary: "类型别名可携带类型参数，库作者能够更平滑地重构公开 API。", URL: "https://example.com/a1", Published: "2026-11-28"},
		{ID: "a2", Title: "用 net/http 优雅实现 SSE 推送", Topic: "后端技术", Summary: "基于标准库 Flusher 构建服务端事件流，无需第三方依赖。", URL: "https://example.com/a2", Published: "2026-11-29"},
		{ID: "a3", Title: "结构化日志在微服务中的取舍", Topic: "后端技术", Summary: "对比文本日志与 slog 结构化日志在排障与成本上的差异。", URL: "https://example.com/a3", Published: "2026-11-30"},
		{ID: "a4", Title: "容器镜像瘦身实战：从 800MB 到 40MB", Topic: "运维与基础设施", Summary: "多阶段构建、distroless 基础镜像与层缓存的组合拳。", URL: "https://example.com/a4", Published: "2026-11-27"},
		{ID: "a5", Title: "Kubernetes 网关 API 迁移指南", Topic: "运维与基础设施", Summary: "从 Ingress 迁移到 Gateway API 的步骤、坑与收益。", URL: "https://example.com/a5", Published: "2026-11-28"},
		{ID: "a6", Title: "可观测性三件套的成本优化", Topic: "运维与基础设施", Summary: "通过采样与基数控制把指标、日志、追踪账单砍掉一半。", URL: "https://example.com/a6", Published: "2026-11-30"},
		{ID: "a7", Title: "原生 JavaScript 重新流行的三个原因", Topic: "前端体验", Summary: "浏览器能力增强、构建疲劳与性能预算让无框架方案回归。", URL: "https://example.com/a7", Published: "2026-11-26"},
		{ID: "a8", Title: "视图过渡 API 让单页应用更顺滑", Topic: "前端体验", Summary: "一行 CSS 开启跨页面过渡，配合 View Transition 编排动画。", URL: "https://example.com/a8", Published: "2026-11-29"},
		{ID: "a9", Title: "邮件客户端兼容性调查报告 2026", Topic: "前端体验", Summary: "覆盖主流客户端对 CSS、暗色模式与交互组件的支持情况。", URL: "https://example.com/a9", Published: "2026-12-01"},
		{ID: "a10", Title: "团队周报自动化的工作流设计", Topic: "团队与流程", Summary: "用模板、定时收集与自动归档把周报耗时压到十分钟。", URL: "https://example.com/a10", Published: "2026-11-27"},
		{ID: "a11", Title: "代码评审中的沟通陷阱", Topic: "团队与流程", Summary: "把评判改写成提问，评审接受率与修复速度同步提升。", URL: "https://example.com/a11", Published: "2026-12-01"},
	}
}

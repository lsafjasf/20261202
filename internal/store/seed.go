package store

// SeedCandidates 返回内置候选人简历数据。
func SeedCandidates() []Candidate {
	return []Candidate{
		{
			ID:    "c-chen-lin",
			Name:  "陈琳",
			Title: "高级前端工程师",
			Resume: "6 年前端经验，主导过大型 React 单页应用与组件库建设，" +
				"熟悉 TypeScript、前端性能优化与可访问性，有 Node.js BFF 经验，云部署接触较少。",
			Skills: []string{"React", "TypeScript", "JavaScript", "CSS", "Node.js", "性能优化", "可访问性"},
			Cases: []Case{
				{
					ID:          "case-chen-1",
					Title:       "电商中台 React 组件库",
					Description: "从零搭建 60+ 组件的内部组件库，单元测试覆盖率 85%，被 8 条业务线复用。",
					Source:      "简历-项目经历",
					Tags:        []string{"React", "TypeScript", "组件库", "单元测试"},
				},
				{
					ID:          "case-chen-2",
					Title:       "营销活动页性能优化",
					Description: "通过代码分割、图片懒加载与缓存策略将首屏 LCP 从 3.8s 降至 1.6s。",
					Source:      "简历-项目经历",
					Tags:        []string{"性能优化", "JavaScript", "Lighthouse"},
				},
				{
					ID:          "case-chen-3",
					Title:       "BFF 网关服务",
					Description: "用 Node.js 实现 BFF 聚合层，统一 12 个后端接口并补充缓存与鉴权。",
					Source:      "简历-项目经历",
					Tags:        []string{"Node.js", "BFF", "REST API"},
				},
			},
		},
		{
			ID:    "c-wang-ze",
			Name:  "王泽",
			Title: "后端工程师",
			Resume: "5 年后端经验，熟悉 Go 微服务与 PostgreSQL，参与过订单系统拆分，" +
				"了解 Kubernetes 与 AWS，前端经验有限。",
			Skills: []string{"Go", "PostgreSQL", "Kubernetes", "AWS", "微服务", "Redis"},
			Cases: []Case{
				{
					ID:          "case-wang-1",
					Title:       "订单系统微服务拆分",
					Description: "将单体订单系统拆分为 6 个 Go 微服务，接口 P99 延迟下降 40%。",
					Source:      "简历-项目经历",
					Tags:        []string{"Go", "微服务", "PostgreSQL"},
				},
				{
					ID:          "case-wang-2",
					Title:       "Kubernetes 发布流水线",
					Description: "基于 K8s 与 GitHub Actions 构建蓝绿发布流水线，发布频率提升至每日多次。",
					Source:      "简历-项目经历",
					Tags:        []string{"Kubernetes", "AWS", "CI/CD"},
				},
			},
		},
	}
}

// SeedJobs 返回内置岗位说明数据。
func SeedJobs() []Job {
	return []Job{
		{
			ID:          "j-frontend",
			Title:       "资深前端工程师",
			Description: "负责核心 Web 产品的前端架构、组件体系与性能优化，需与后端协作交付。",
			Version:     1,
			Requirements: []SkillRequirement{
				{Name: "React", Weight: 30, MustHave: true},
				{Name: "TypeScript", Weight: 25, MustHave: true},
				{Name: "性能优化", Weight: 20, MustHave: false},
				{Name: "Node.js", Weight: 15, MustHave: false},
				{Name: "AWS", Weight: 10, MustHave: false},
			},
			History: []JobSnapshot{},
		},
		{
			ID:          "j-backend",
			Title:       "后端架构师",
			Description: "负责交易域微服务架构、数据存储与云原生部署，需要带领 5 人小组。",
			Version:     1,
			Requirements: []SkillRequirement{
				{Name: "Go", Weight: 30, MustHave: true},
				{Name: "PostgreSQL", Weight: 20, MustHave: true},
				{Name: "Kubernetes", Weight: 20, MustHave: false},
				{Name: "AWS", Weight: 15, MustHave: false},
				{Name: "React", Weight: 15, MustHave: false},
			},
			History: []JobSnapshot{},
		},
	}
}

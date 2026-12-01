package main

import "time"

func seedData() StoreData {
	now := time.Now().UTC()
	v1Source := SourceInput{
		Requirement: "为交付平台设计任务依赖关系图，支持依赖类型的展示与人工校正。",
		TaskList: `[需求] 梳理任务依赖需求 | 产品 | 明确依赖类型与验收口径
[设计] 设计依赖模型与层级规则 | 架构 | 设计节点层级和关系数据结构
[开发] 实现任务关系原型 | 前端 | 完成基础画布与拖拽能力
[测试] 验证手工调整流程 | QA | 覆盖删边、补边与保存校验`,
		Documents: "需求摘要.md\n依赖模型草图.png",
	}
	v2Source := SourceInput{
		Requirement: "为研发协作平台增加任务依赖提取能力。用户提交需求、任务清单和说明文档后，自动生成带阶层与依赖类型的任务关系图，并支持人工校正和版本追踪。",
		TaskList: `[需求] 梳理需求与验收口径 | 产品 | 明确抽取范围、循环拦截与版本验收标准
[设计] 规划任务图谱信息架构 | 设计 | 输出节点、分层与四类依赖规范
[设计] 定义依赖提取接口 | 架构 | 梳理本地模型调用、保存校验与历史快照
[开发] 实现本地模型提取服务 | 后端 | 解析任务清单并生成带类型的依赖
[开发] 构建依赖图编辑画布 | 前端 | 支持拖拽、删边、补边和循环高亮
[测试] 执行循环依赖场景测试 | QA | 覆盖循环、任务替换与历史回溯
[发布] 灰度发布依赖工作台 | 运维 | 监控保存失败与版本回滚`,
		Documents: "PRD-依赖图谱-v2.md\n依赖提取接口说明.md\n验收测试清单.xlsx",
	}

	extractor := NewMockExtractor()
	v1Graph, _, _ := extractor.Extract(v1Source)
	v2Graph, _, _ := extractor.Extract(v2Source)
	v1 := Revision{
		ID:        "rev-history-01",
		Version:   1,
		Label:     "v1",
		CreatedAt: now.Add(-46 * time.Hour),
		Summary:   "建立首个依赖基线，覆盖需求、设计、开发与测试链路",
		Source:    v1Source,
		Graph:     v1Graph,
	}
	v2 := Revision{
		ID:        "rev-history-02",
		Version:   2,
		Label:     "v2",
		ParentID:  v1.ID,
		CreatedAt: now.Add(-3 * time.Hour),
		Summary:   "拆分前后端任务，补充评审与发布依赖",
		Source:    v2Source,
		Graph:     v2Graph,
	}
	draft := CloneGraph(v2Graph)
	return StoreData{
		Project: Project{
			ID:          "project-orbit",
			Name:        "星轨研发协作平台",
			Description: "任务依赖提取与版本治理工作台",
		},
		CurrentRevision: v2.ID,
		Draft:           &draft,
		Inputs:          v2Source,
		Revisions:       []Revision{v1, v2},
		ExtractionRuns: []ExtractionRun{{
			ID:        "run-seed-02",
			Model:     extractor.Name,
			CreatedAt: now.Add(-3 * time.Hour),
			Duration:  418,
			Source:    v2Source,
		}},
		UpdatedAt: now,
	}
}

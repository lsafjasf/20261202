package main

import (
	"fmt"
	"strings"
	"time"
)

type mockModel struct{}

func (mockModel) reason(prompt string) string {
	if strings.Contains(prompt, "库存") {
		return "检测到 SKU-18 在东区仓低于安全库存，建议调拨 24 件并保留人工复核。"
	}
	return "本地 mock 模型已完成分析与建议生成。"
}

type mockTools struct{}

func (mockTools) readInventory() (string, string) {
	return "200 OK", "SKU-18 可用 8 件，安全库存 20 件；东区仓近 7 日销量增长 32%。"
}

func (mockTools) adjustInventory(token string) (string, string, string) {
	if token == "" {
		return "PERMISSION_DENIED", "", "缺少写入授权。"
	}
	return "409 Conflict", "", "库存保留行被并发占用，调拨事务已回滚。"
}

func (mockTools) retryInventory() (string, string) {
	return "200 OK", "调拨 24 件已提交，预留单 RSV-6721。"
}

func (mockTools) notifySlack() (string, string) {
	return "202 Accepted", "已通知仓配频道，人工复核将在 15 分钟内开始。"
}

func runMockScenario(s *store) (*taskView, error) {
	now := time.Now().Truncate(time.Second)
	start := now.Add(-2 * time.Second)
	suffix := fmt.Sprintf("%d", now.Unix())
	taskID := "task-mock-" + suffix
	callID := func(index int) string {
		return fmt.Sprintf("mock-%s-c%02d", suffix, index)
	}
	at := func(ms int) string {
		return start.Add(time.Duration(ms) * time.Millisecond).Format(time.RFC3339Nano)
	}

	model := mockModel{}
	tools := mockTools{}
	analysis := model.reason("检查库存并生成调拨建议")
	readStatus, readSummary := tools.readInventory()
	firstStatus, firstSummary, firstError := tools.adjustInventory("mock-write-token")
	retryStatus, retrySummary := tools.retryInventory()
	notifyStatus, notifySummary := tools.notifySlack()

	calls := []call{
		{
			ID: callID(1), Label: "读取库存快照", Tool: "inventory.read", Category: "record",
			Status: "success", StartedAt: at(0), DurationMS: 62,
			Permission:   permission{Scope: "read", Mode: "auto", GrantedBy: "系统策略", Resource: "inventory:WH-EAST", Risk: "low"},
			Params:       map[string]any{"sku": "SKU-18", "warehouse": "WH-EAST", "includeHistory": true},
			ReturnStatus: readStatus, ReturnSummary: readSummary, SideEffects: []string{"record:read"},
		},
		{
			ID: callID(2), ParentID: callID(1), Label: "本地模型评估", Tool: "model.reason", Category: "model",
			Status: "success", StartedAt: at(80), DurationMS: 450,
			Permission:   permission{Scope: "internal", Mode: "auto", GrantedBy: "系统策略", Resource: "local/qwen-mock", Risk: "low"},
			Params:       map[string]any{"model": "local/qwen-mock", "temperature": 0, "prompt": "检查库存并生成调拨建议"},
			ReturnStatus: "200 OK", ReturnSummary: analysis, SideEffects: []string{"model:inference"},
		},
		{
			ID: callID(3), ParentID: callID(2), Label: "写入库存调拨", Tool: "inventory.adjust", Category: "record",
			Status: "failed", StartedAt: at(550), DurationMS: 1160,
			Permission:   permission{Scope: "write", Mode: "approved", GrantedBy: "Mock 审批器", Resource: "inventory:SKU-18", Risk: "high"},
			Params:       map[string]any{"sku": "SKU-18", "quantity": 24, "from": "WH-WEST", "to": "WH-EAST", "authorization": "Bearer mock-local-token"},
			ReturnStatus: firstStatus, ReturnSummary: firstSummary, Error: firstError,
			SideEffects: []string{"record:update", "audit:append"},
			Impacts: []impact{
				{Kind: "record", ID: "inventory:SKU-18", Label: "SKU-18 库存记录", State: "unchanged", Detail: "事务回滚，未生成调拨预留单。"},
				{Kind: "record", ID: "audit:mock-rsv", Label: "调拨审计事件", State: "partial", Detail: "记录了失败尝试，但没有成功的库存变更。"},
			},
		},
		{
			ID: callID(4), ParentID: callID(3), Label: "重试库存调拨", Tool: "inventory.adjust", Category: "record",
			Status: "success", StartedAt: at(1730), DurationMS: 290,
			Permission:   permission{Scope: "write", Mode: "approved", GrantedBy: "Mock 审批器", Resource: "inventory:SKU-18", Risk: "high"},
			Params:       map[string]any{"sku": "SKU-18", "quantity": 24, "idempotencyKey": "mock-rsv-6721", "authorization": "Bearer mock-local-token"},
			ReturnStatus: retryStatus, ReturnSummary: retrySummary,
			SideEffects: []string{"record:update", "audit:append"},
			Relation:    &relation{Type: "retry", OriginCallID: callID(3), Reason: "库存保留冲突，按本地策略重试"},
			Impacts: []impact{
				{Kind: "record", ID: "inventory:SKU-18", Label: "SKU-18 库存记录", State: "created", Detail: "调拨预留单 RSV-6721 已创建。"},
			},
		},
		{
			ID: callID(5), ParentID: callID(4), Label: "通知仓配复核", Tool: "notify.slack", Category: "external",
			Status: "success", StartedAt: at(2040), DurationMS: 188,
			Permission:   permission{Scope: "external", Mode: "approved", GrantedBy: "Mock 审批器", Resource: "slack:warehouse-ops", Risk: "medium"},
			Params:       map[string]any{"channel": "#warehouse-ops", "text": "SKU-18 调拨预留 RSV-6721，请复核", "webhookToken": "slack_mock_local"},
			ReturnStatus: notifyStatus, ReturnSummary: notifySummary,
			SideEffects: []string{"external:message", "notification:send"},
			Relation:    &relation{Type: "compensation", OriginCallID: callID(3), Reason: "将重试后的库存变更同步给人工复核"},
			Impacts: []impact{
				{Kind: "external", ID: "slack:warehouse-ops", Label: "仓配复核频道", State: "created", Detail: "通知已送达，包含调拨预留单号。"},
			},
		},
	}

	raw := task{
		ID: taskID, Title: "Mock · 库存预警调拨", Goal: "用本地 mock 模型与工具完成一次库存检查、调拨、重试与通知。",
		Status: "degraded", Agent: "Local Mock Agent", Model: "local/qwen-mock", Trigger: "手动运行 · 本地 mock",
		StartedAt: start.Format(time.RFC3339), EndedAt: now.Format(time.RFC3339), Calls: calls,
	}
	if err := s.addTask(raw); err != nil {
		return nil, err
	}
	return buildTaskView(raw), nil
}

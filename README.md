# 账号能力控制台

按套餐版本控制账号可用模型、上下文长度、工具和并发额度，并通过本地 Mock 演示完整的额度准入、降级、续费、超量拒绝与权益回退流程。

## 技术栈

- 后端：Go 1.24，仅使用标准库 `net/http`、`encoding/json` 等。
- 前端：原生 HTML、CSS、JavaScript，无框架、无构建步骤、无外部 CDN。
- 持久化：`data/state.json` 原子写入（临时文件 + rename）；套餐/模型目录在 `data/catalog.json`。
- 模型与账单：本地确定性 Mock，不调用外部模型或支付服务。

## 运行

```bash
go run .
# 打开 http://localhost:8080
```

可选环境变量：

```bash
ADDR=127.0.0.1:9000 \
DATA_DIR=/tmp/account-capability-data \
go run .
```

首次启动会自动创建 `data/state.json` 并生成一份包含 Pro 当前权益、历史降级/续费、一次超额拒绝和一个运行中任务的演示数据。删除该文件后重新启动即可恢复种子状态。

```bash
go test ./...
go test -race ./...
```

## 页面能力

1. **能力概览**：显示当前套餐、权益版本、剩余 Token、可用模型、上下文上限、工具权限和并发占用；套餐选项同时展示降级与升级的能力差异。
2. **请求实验室**：选择模型、上下文、工具和预计 Token，按“现在”或指定时间发起准入校验。拒绝结果包含固定原因码、命中权益版本、额度证据和 Trace ID。
3. **并发任务**：启动带运行时长的后台任务，任务在启动时固化完整 `EntitlementSnapshot`；运行期间降级、续费或回退都不会改写该快照。
4. **权益版本**：按事件时间线展示套餐、额度、工具、并发和来源快照。可回退到任意历史版本快照，也可直接解析某个时间点的生效版本。
5. **权限审计**：展示所有套餐变更、续费、回退和准入拒绝记录。每条记录保留变更前/后快照、原因、动作、关联事件/请求和 Trace ID。

## 权益语义

### 按请求时间解析版本

每个权益变更都以 `effective_at` 写入事件历史。准入时系统对事件按 `effective_at + sequence` 排序，选择请求时间之前最近生效的事件，而不是简单取最后写入的一条。

因此以下场景可以并存：

- 上午续费开启新账期；
- 下午安排未来生效的降级；
- 一段时间内发生超额请求；
- 请求时间落在任一边界前后时，会自动命中对应版本。

### 变更与运行任务隔离

- 权益变更默认立即生效，只影响生效时间之后的新请求。
- 后台任务保存 `startup_snapshot`、`resolved_event_id` 和 `resolved_version`，完成时仍按启动时权益计算。
- 降级后即使运行中的任务数高于新套餐并发额度，也不会中断这些任务；它们仍会完成，只是新任务会按新版本拒绝。

### 准入校验顺序

请求按固定优先级校验，确保拒绝原因确定且可复现：

1. `no_entitlement_version`：请求时间早于首个权益事件。
2. `billing_period_ended`：请求时间不在该版本账期内。
3. `model_not_found` / `model_not_entitled`：模型不存在或不在套餐白名单。
4. `context_limit_exceeded`：上下文超过套餐或模型上下文上限。
5. `tool_not_entitled`：工具不在套餐白名单。
6. `concurrency_limit_exceeded`：运行中任务达到并发上限。
7. `token_quota_exceeded`：请求预计消耗超过当前版本剩余 Token。

被拒绝请求不会写入用量，但会写入请求记录和一条不可变权限记录。超额拒绝的 HTTP 状态为 `429`，响应体同时包含 `reason.code`、`reason.message` 和 `reason.details`。

### 回退快照

回退不会删除或覆盖旧事件，而是创建一个新的 `rollback` 权益事件：

- 恢复目标事件中的模型、工具、上下文、并发和包含 Token 额度；
- 账期继承当前账期，避免回退造成历史账期重新生效；
- 权限记录同时保存当时的 `before`、`after` 和 `restored_snapshot`；
- 新请求使用回退后的额度，已经运行的任务继续使用各自启动快照。

## API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/capabilities` | 当前能力、额度、账单、任务、历史与审计 |
| `GET` | `/api/entitlements/resolve?at=<RFC3339>` | 解析指定时间的生效权益版本 |
| `POST` | `/api/entitlements/change` | 降级、升级、续费或回退 |
| `POST` | `/api/entitlements/rollback` | 回退快捷接口 |
| `POST` | `/api/entitlements/renew` | 续费快捷接口 |
| `POST` | `/api/requests` | 模型请求准入与 Mock 执行 |
| `GET` | `/api/requests` | 最近请求记录 |
| `POST` | `/api/tasks` | 启动任务并锁定权益快照 |
| `GET` | `/api/tasks` | 任务状态 |
| `GET` | `/api/audit` | 权限变更记录 |

请求准入示例：

```bash
curl -s http://localhost:8080/api/requests \
  -H 'Content-Type: application/json' \
  -d '{
    "model_id": "mock-pro",
    "prompt": "总结客户访谈",
    "context_tokens": 9000,
    "estimated_tokens": 30000,
    "tools": ["web_search"]
  }'
```

降级示例：

```bash
curl -s http://localhost:8080/api/entitlements/change \
  -H 'Content-Type: application/json' \
  -d '{
    "kind": "downgrade",
    "plan_id": "starter",
    "reason": "月末预算缩减",
    "actor": "账号所有者"
  }'
```

回退示例：

```bash
curl -s http://localhost:8080/api/entitlements/change \
  -H 'Content-Type: application/json' \
  -d '{
    "kind": "rollback",
    "target_event_id": "ent-0003",
    "reason": "撤销误操作"
  }'
```

按时间解析：

```bash
curl -s 'http://localhost:8080/api/entitlements/resolve?at=2026-09-15T08:00:00Z'
```

## 数据布局

```text
data/catalog.json            套餐、模型、工具与 Mock 账单配置
data/state.json              运行期账号、权益事件、用量、任务、审计（自动生成）
internal/domain/             领域模型与快照结构
internal/catalog/            套餐目录加载与校验
internal/store/              JSON 原子持久化
internal/mockmodel/          本地确定性模型响应与 Token 估算
internal/service/            版本解析、准入、变更、回退、种子数据
internal/httpapi/            JSON API、状态码和错误映射
web/                         原生单页控制台
```

## 种子套餐

| 套餐 | 模型 | 上下文 | 工具 | 并发 | 包含 Token |
| --- | --- | --- | --- | --- | --- |
| Starter | Mock Lite | 16K | 联网检索 | 2 | 40K |
| Pro | Mock Lite / Mock Pro | 64K | 检索、代码、文件 | 5 | 200K |
| Scale | 全部 Mock 模型 | 256K | 全部工具 | 16 | 1.2M |

种子状态默认 Pro，历史中保留一次从 Scale 降级到 Starter、随后续费恢复 Pro 的事件，便于演示按时间回放与回退。

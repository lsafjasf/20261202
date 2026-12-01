# 接力台 · 任务委派建议面板

一个可直接运行的任务委派工作台。系统从超载任务列表出发，根据成员职责、技能覆盖、近 14 天任务数和当前余量生成可解释的接手人建议；管理者可以接受建议、改派、取消任务，并在委派记录中撤销操作。

## 功能

- 超载任务列表：按优先级与截止时间排序，展示负责人负载和超载原因。
- 可解释推荐：本地 Mock 规则模型给出匹配分、职责匹配、技能覆盖、近期任务数和余量理由。
- 三种操作：接受首选建议、改派给其他候选人、取消任务，均记录操作者。
- 委派记录：保留原始操作、任务版本、原接手人、撤销动作和撤销操作者。
- 冲突防护：同一任务由多名管理者并发提交时使用任务版本校验，仅允许一个成功。
- 状态重评估：职责或负载更新会推进状态修订号，旧建议提交时返回 409 和最新推荐。
- 冲突演练：页面右上角可模拟其他管理者抢先接受、候选负载增加或职责变化。
- JSON 持久化：原子写入 `data/state.json`，首次启动自动载入内置演示数据。

## 运行

要求 Go 1.24 或更高版本，不依赖第三方 Go 包。

```bash
go run ./cmd/server
```

打开 <http://localhost:8080>。默认数据文件为 `data/state.json`。

自定义端口或数据路径：

```bash
go run ./cmd/server -addr :8081 -data ./data/local.json
```

重置演示数据时停止服务并删除对应的 JSON 文件，下次启动会重新生成。

## 核心规则

- `Task.Version`：任务每次委派、取消或撤销后递增。并发操作必须提交读取到的版本。
- `State.Revision`：任何成员职责、负载或任务委派变化后递增。提交旧修订号会触发 `STATE_CHANGED`。
- 冲突响应为 HTTP 409，并携带 `suggestion`，其中包含按最新状态重新计算的接手人。
- 撤销需要任务仍停留在原记录的 `TaskVersionAfter`，防止覆盖后续操作。
- 撤销不会删除原记录：原记录标记为 `undone`，同时新增一条引用 `undoOf` 的撤销记录。

主要接口：

```text
GET  /api/bootstrap
GET  /api/tasks/{id}/suggestions
POST /api/tasks/{id}/delegate
POST /api/delegations/{id}/undo
POST /api/members/{id}/role
POST /api/members/{id}/load
GET  /api/health
```

## 测试

```bash
go test ./...
```

测试覆盖推荐解释与排序、八路并发委派只成功一次、职责变化触发重评估、撤销恢复及 JSON 重新加载后的审计留痕。

## 代码结构

```text
cmd/server/                 启动入口
internal/delegation/        领域模型、推荐算法、委派/撤销、JSON 持久化
internal/api/               HTTP 路由与冲突响应
internal/webui/             原生 HTML/CSS/JavaScript 页面
```

浏览器端不依赖框架或外部资源；推荐模型为本地确定性 Mock，便于离线演示和复现。

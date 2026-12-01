# Traceboard · 智能体工具调用追踪

一个零依赖的本地追踪台，使用 Go 1.24 标准库、JSON 文件持久化和原生 HTML/JavaScript。模型与工具均为本地 mock，不会访问外部服务。

## 运行

```bash
go run .
```

默认监听 `http://localhost:8080`。可通过环境变量调整：

```bash
TRACEBOARD_ADDR=127.0.0.1:9000 TRACEBOARD_DATA=./data/tasks.json go run .
```

- `TRACEBOARD_ADDR`：监听地址，默认 `:8080`
- `TRACEBOARD_DATA`：JSON 数据文件，默认 `data/tasks.json`；文件不存在时从内置种子创建

## 功能

- 按任务汇总可展开的调用链，每个节点展示参数摘要、权限、耗时、返回状态与副作用关键词
- 重试、降级、补偿节点通过 `relation` 关联原节点，并支持一键定位
- 敏感参数在 API 输出前完成脱敏，覆盖 token、secret、授权头、邮箱、手机号、银行卡等字段
- 失败详情展示受影响的文件、记录和外部动作，可复制对象标识并回到对应失败节点
- 按关键词、任务状态、工具和异常状态筛选；新任务可本地运行 mock 场景并写回 JSON

## 数据与 Mock

`data/tasks.json` 保存任务和扁平调用记录。调用通过 `parentId` 组成树，通过 `relation` 表达：

```json
{
  "type": "retry | fallback | compensation",
  "originCallId": "原调用 ID",
  "reason": "关联原因"
}
```

页面右上角的“运行 Mock 任务”会调用本地 mock 模型与工具，生成一条包含失败、重试和补偿的新追踪，并以原子写方式更新 JSON。

## API

- `GET /api/tasks`：脱敏后的任务、调用树和统计
- `GET /api/tasks/{id}`：单个任务详情
- `POST /api/mock/run`：运行本地 mock 场景并持久化
- `GET /api/health`：健康检查

## 测试

```bash
go test ./...
```

测试覆盖组合敏感字段脱敏、调用树关系、失败影响汇总、HTTP API 和 mock 持久化。

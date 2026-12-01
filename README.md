# 任务模板提炼工具

基于 Go 1.24 标准库与原生 HTML/JavaScript 的单页应用，无第三方框架，状态以 JSON 文件持久化，提炼能力由本地确定性 mock 规则实现。

## 启动

```bash
go run ./cmd/server
# 打开 http://localhost:8080
```

可选环境变量：`ADDR`（监听地址，默认 `:8080`）、`STATE_FILE`（状态文件，默认 `data/state.json`）、`WEB_DIR`（前端目录，默认 `web`）。首次启动自动写入三条演示用已完成任务。

## 功能

- 选择已完成任务后，mock 提炼器输出模板草稿：可复用步骤、输入字段、检查点，并将任务专属步骤单列到“不可复用”清单。
- 草稿支持删除/修改步骤、检查点、字段后保存；保存时强制保留来源任务与字段映射。
- 保存前可检查相似模板：基于步骤名与字段的相似度（阈值 0.45），并逐项比较步骤差异（共有 / 检查点变化 / 仅单侧存在）。
- 相似模板可合并：保留两个来源任务、字段映射、不可复用步骤与差异步骤（`DiffKind` + `OriginTemplateID`），原模板标记为 `merged`。
- 合并模板可拆分：按原始模板恢复各自步骤与检查点，合并模板归档（`archived`）但审计记录保留。

## 结构

- `cmd/server`：HTTP 入口与静态文件服务。
- `internal/model`：任务、模板、合并/拆分领域结构。
- `internal/store`：带读写锁与原子写入的 JSON 存储，含种子数据。
- `internal/extract`：mock 提炼、相似度、步骤差异、合并与拆分逻辑。
- `internal/api`：REST 处理层。
- `web`：原生 HTML/CSS/JS 单页前端。

## 接口

- `GET /api/tasks`、`GET /api/tasks/{id}`
- `POST /api/extract`（body：`{"taskId": "..."}`，仅已完成任务可用）
- `GET /api/templates`、`GET /api/templates/{id}`、`PUT /api/templates/{id}`
- `POST /api/templates/{id}/similar`（body 为模板草稿，路径 id 用于排除自身）
- `POST /api/merge`（body：`{"templateAId":"...","templateBId":"..."}`）
- `POST /api/split/{id}`

## 验证

```bash
go test ./...
```

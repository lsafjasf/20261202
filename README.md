# 周报草稿生成器

选择已完成任务、会议与风险记录，由本地 mock 模型生成「本周成果 / 问题与风险 / 下周计划」
三段周报草稿；支持段落编辑、段落锁定、Markdown 导出、标记已发送，并为每条草稿保留
来源快照用于逐项追溯。

## 技术约束

- Go 1.24 标准库（`net/http` 增强路由、`embed` 内嵌前端），无第三方依赖
- JSON 文件存储，写入采用临时文件 + 原子重命名，进程重启数据不丢
- 前端为原生 HTML / CSS / JavaScript，无框架、无构建步骤
- 生成模型为本地确定性 mock（`internal/generator`），不访问任何外部服务

## 运行

```bash
go run ./cmd/server -addr :8080 -data ./data
```

打开 http://localhost:8080 即可使用。首次启动会在数据目录写入演示用任务、会议和
风险记录（其中包含一条跨月周期与可回退的已完成任务，便于演示重算场景）。

## 目录结构

```
cmd/server/            程序入口
internal/model/        领域模型与状态常量
internal/store/        JSON 文件存储、并发锁、原子写入、种子数据
internal/generator/    本地 mock 生成器与锁定段落重算
internal/service/      报告工作流：触发判定、编辑、锁定、发送、导出
internal/server/       HTTP 路由与内嵌静态前端（static/）
```

## 核心规则

- **跨月重算**：报告周期起止日期不在同一自然月时提示重算，重算后提示消除。
- **状态回退重算**：选中任务的当前状态相对草稿生成时的快照发生降级（如已完成 →
  进行中）时提示重算；任务历史同时记录每次状态迁移及是否为回退。
- **只重算未锁定段落**：重算时锁定段落原样保留，未锁定段落按最新来源重新生成，
  重算范围写入报告的重算日志。
- **已发送不可变**：发送时生成带版本号的快照并锁定全部段落；之后编辑、解锁、
  重算均被拒绝，已发送版本可随时查看、导出并逐条追溯来源。
- **来源追溯**：每个草稿条目携带来源类型、ID、生成时标题与状态快照；Markdown
  导出在每条内容后附带来源标签。

## 测试

```bash
go test ./...
```

覆盖 mock 生成确定性、锁定段落保护、跨月与回退触发、发送快照不可变性、
JSON 持久化重载以及 HTTP 全链路状态码。

## 主要 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/tasks` `/api/meetings` `/api/risks` | 来源记录列表 |
| POST | `/api/tasks` | 新建任务（初始为待办） |
| PUT | `/api/tasks/{id}/status` | 变更任务状态，返回是否回退 |
| POST | `/api/reports` | 选择来源并生成草稿 |
| GET | `/api/reports` `/api/reports/{id}` | 报告列表 / 详情（含待处理重算触发） |
| POST | `/api/reports/{id}/recalculate` | 重算未锁定段落 |
| PUT | `/api/reports/{id}/sections/{key}/items/{item}` | 编辑草稿条目 |
| PUT | `/api/reports/{id}/sections/{key}/lock` | 锁定 / 解锁段落 |
| POST | `/api/reports/{id}/send` | 标记已发送并生成不可变版本 |
| GET | `/api/reports/{id}/export?version=N` | 导出 Markdown（可指定已发送版本） |

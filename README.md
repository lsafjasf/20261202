# 内部请求分流台

围绕「提交 → 模型建议 → 分流确认 → 补充/改派/回退」使用流程实现的内部请求分流服务。

- Go 1.24 标准库 `net/http`（方法路由），无第三方依赖
- 数据保存在单个 JSON 文件，临时文件 + rename 原子写入
- 页面为原生 HTML/CSS/JavaScript，无构建步骤、无框架
- 分类模型为本地 mock（关键词加权评分），接口化可替换

## 运行

```bash
go run ./cmd/server -addr :8080 -data data/triage.json -web web
```

打开 http://localhost:8080 ，先在右上角填写「当前处理人」再操作。

## 使用流程

1. 提交问题：本地 mock 模型根据内容给出受理队列、所需材料、负责人建议、置信度与判断依据。
2. 处理人锁定请求（多人同时分流时互斥，锁 90 秒自动过期），确认建议后原子占用队列容量。
3. 请求可按关键词（含补充材料）、状态、队列搜索。
4. 处理人可确认受理、手动改派、补充信息；补充信息会重新跑模型，分类变化时自动迁移队列。
5. 分类可回退到上一次分流前的队列，原负责人与全部补充材料始终保留。

## 并发与一致性设计

- 所有读写在单个 `sync.Mutex` 临界区内完成；队列占用在同一临界区实时统计，
  容量校验与入队/改派/回退是原子操作，不会出现超额占用。
- JSON 持久化采用「写临时文件 + rename」，避免读到半截数据；每次变更立即落盘。
- 锁带 TTL，持锁人崩溃后不会永久阻塞队列。
- 补充材料触发重分类时：目标队列满则阻断迁移并记录 `reclassify_blocked`，
  材料与原负责人不丢；迁移成功则记录 `reclassify` 改派历史。
- 回退只恢复队列归属与状态，不动负责人和材料；回退同样经过目标队列容量原子校验。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/teams` | 队列列表与实时占用 |
| PUT | `/api/teams/{id}/capacity` | 调整队列容量 |
| GET | `/api/requests?q=&status=&team=` | 搜索/过滤请求 |
| POST | `/api/requests` | 提交问题并获取模型建议 |
| GET | `/api/requests/{id}` | 请求详情 |
| POST/DELETE | `/api/requests/{id}/lock` | 获取/释放处理锁 |
| POST | `/api/requests/{id}/confirm` | 确认建议入队 / 确认受理 |
| POST | `/api/requests/{id}/reassign` | 手动改派 |
| POST | `/api/requests/{id}/supplement` | 补充材料并重新分类 |
| POST | `/api/requests/{id}/rollback` | 回退最近一次分流 |

变更接口通过 `X-Operator` 请求头（或 body 中 `operator` 字段）标识处理人。
错误码：409 锁冲突、422 队列容量不足、400 参数/状态非法、404 记录不存在。

## 测试

```bash
go test ./... -race -count=1
```

覆盖并发原子占座、锁冲突、补充重分类保留负责人/材料、回退不丢数据、
容量阻断迁移、持久化重载与完整 HTTP 端到端流程。

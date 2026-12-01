# 会议议程生成器（Meeting Agenda Studio）

面向会议议程生成页面的全栈示例：前端为原生 HTML / CSS / JavaScript（无框架、无构建），后端为 **Go 1.24 标准库**（`net/http` + `encoding/json` + `embed`），议程状态以 **JSON 文件**写入 `data/agendas/*.json`，“模型”为**本地确定性 Mock**（`internal/mockmodel`，带模拟延迟与调用记录），不访问网络。

## 主流程

1. 在左侧选择**会议目标**（进度同步 / 方案决策 / 资料评审 / 头脑风暴）、填写**参会人**、添加**待讨论资料**（文档 / 表格 / 演示 / 链接，含页数规模）与开始时间。
2. 点击「生成议程」，本地 Mock 模型返回：
   - 按开始时间顺延的**时间安排**（每个议题的 `startLabel–endLabel`）；
   - 每个议题的**讨论目标**（`goal`，按资料类型与会议目标生成）；
   - **总时长**与目标时长对比、超时量、提示信息。
3. 组织者可在右侧：
   - **增删议题**（底部表单添加；每行删除，删除后 5 秒内可撤销）；
   - **调整时长**（分钟数输入，摘要与时间区间即时重算）；
   - **上移 / 下移**调整顺序；
   - **锁定议题**（🔒）：参会人 / 资料 / 目标变化触发自动重算时，锁定项的 ID、位置、标题、目标、手动时长均不被覆盖或移动；
   - **复制议程**为纯文本（含时间、讨论目标、锁定与超时标记，剪贴板 API 带降级方案）；
   - **保存议程**到后端 JSON 状态文件，并可在「已保存议程」中载入 / 删除。
4. **保存失败容错**：服务端可通过页面「故障演练」开关（或请求头 `X-Fault-Save: 1`）注入保存失败，返回 500 且不写文件；前端不清空、不重建当前编排，显示错误横幅与「重新提交保存」，关闭故障后重试即成功（同一议程 ID  upsert，版本号递增）。

## 重算与锁定 / 超时规则

- 自动时长为确定性启发式：资料块时长 = 类型基准（文档 8 / 表格 10 / 演示 10 / 链接 6）+ `ceil(页数/5)*2` + 目标附加分钟 + 参会人增量（超过阈值每人 +1 分钟）；开场 / 收尾 / 目标专属块（如头脑风暴的发散环节）同理。
- 修改参会人、资料（增删 / 类型 / 页数）或会议目标后，前端防抖 550ms 调用 `POST /api/agendas/recalculate`，并把**当前完整编排**（含锁定状态与手动时长）回传。
- 服务端合并策略：
  - 锁定项：保持原顺序位置、ID、内容与有效时长不变；重新计算其来源的建议时长 `suggestedDurationMin`，`overtimeMin = max(0, 有效时长 - 建议时长)`，行内显示「超时 +N 分钟」；
  - 未锁定的模型来源项：采用新的建议时长；
  - 组织者自定义议题：保留手动时长；
  - 新增资料 / 新目标块：按规范位置插入（资料块排在最后一个资料项之后、收尾之前）；
  - 来源被移除的未锁定派生项随之移除；**锁定项即使来源移除也保留**并标记 `sourceMissing` 与警告；
  - 总时长相对会议目标 `plannedMin` 计算 `overtimeMin`，摘要条显示总超时并渲染进度条与警告列表。
- 前端在每次本地编辑后也会用同一套公式即时刷新摘要与行内标识，保证无延迟反馈；以服务端重算结果为准。

## 快速开始

```bash
# 需要 Go 1.24+（当前环境使用 go1.27 验证）
go run .
# 打开 http://localhost:8080
```

也可以构建后运行：

```bash
go build -o /tmp/agenda-server .
/tmp/agenda-server
```

环境变量：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `ADDR` | `:8080` | HTTP 监听地址 |
| `DATA_DIR` | `data` | JSON 状态根目录（议程写入 `$DATA_DIR/agendas/*.json`） |
| `MOCK_LATENCY_MS` | `200` | 本地 Mock 模型的模拟延迟 |

静态前端通过 `//go:embed web` 打进二进制，单文件部署即可；开发时直接修改 `web/` 后重新 `go run .`。

## HTTP API

所有接口返回 JSON；错误体统一为 `{"error":{"code":"...","message":"..."}}`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/meta` | 会议目标预设、资料类型、Mock 模型名 |
| `POST` | `/api/agendas/generate` | 由目标 / 参会人 / 资料生成全新议程 |
| `POST` | `/api/agendas/recalculate` | 携带当前编排重算（锁定保护 + 超时） |
| `POST` | `/api/agendas` | 保存（upsert）议程到 JSON 文件 |
| `GET` | `/api/agendas` | 已保存议程摘要列表 |
| `GET` | `/api/agendas/{id}` | 读取单份议程 |
| `DELETE` | `/api/agendas/{id}` | 删除议程 JSON |
| `GET`/`POST` | `/api/dev/faults` | 读取 / 设置保存故障注入开关 `{"saveFault":true}` |
| `GET` | `/api/dev/model-calls` | 最近 50 次本地 Mock 调用记录 |

生成请求示例：

```bash
curl -s -X POST http://localhost:8080/api/agendas/generate \
  -H 'Content-Type: application/json' \
  -d '{
    "goalId": "decision",
    "startAt": "2026-12-02T10:00",
    "attendees": [{"id":"a1","name":"张三"},{"id":"a2","name":"李四"}],
    "materials": [{"id":"m1","title":"方案对比","kind":"doc","pages":12}]
  }' | jq .
```

重算请求在生成请求基础上增加 `id` 与当前 `items`（每项含 `id/sourceKey/title/goal/durationMin/locked`）。保存失败演练：

```bash
curl -s -X POST http://localhost:8080/api/dev/faults -H 'Content-Type: application/json' -d '{"saveFault":true}'
# 此时 POST /api/agendas 返回 500 SAVE_FAILED，且 data/agendas 下文件不变
curl -s -X POST http://localhost:8080/api/dev/faults -H 'Content-Type: application/json' -d '{"saveFault":false}'
# 再次提交同一载荷即可成功（version 递增）
```

## 目录结构

```
main.go                     # 入口：embed web、装配依赖、启动 HTTP
go.mod                      # module meeting-agenda，go 1.24，零第三方依赖
internal/agenda/            # 领域类型、目标预设、规划/重算引擎、单元测试
internal/mockmodel/         # 本地 Mock 模型客户端（延迟 + 调用记录）
internal/store/             # JSON 文件存储（原子写、ID 校验、列表/删除）
internal/api/               # HTTP 路由、处理器、中间件、API 全流程测试
web/index.html              # 页面结构（原生 HTML）
web/styles.css              # 全部样式（响应式）
web/app.js                  # 状态、渲染、防抖重算、锁定/超时、复制、保存重试
scripts/smoke.sh            # 端到端 curl 冒烟脚本
data/agendas/               # 运行期 JSON 状态（*.json，已 gitignore）
```

## 测试与验证

```bash
go test ./...          # 规划锁定/超时/目标切换/来源移除、存储往返、HTTP 全流程+故障重试
go vet ./...
node --check web/app.js
bash scripts/smoke.sh  # 构建并启动临时服务，curl 验证主流程与故障重试
```

前端交互还曾用 jsdom 驱动真实 `web/app.js` + 真实 HTTP 服务完成 37 项断言（生成、锁定、加人重算、超时标识、复制、增删撤销、保存、故障保留、重试 upsert）。

## 设计说明

- 不引入任何前端框架或 npm 构建；`web/app.js` 为经典脚本，可直接由任意静态服务器或 Go embed 提供。
- 持久化采用「临时文件 + `rename`」原子提交，保存失败不会损坏上一份 JSON；议程 ID 限定字符集，防止路径穿越。
- Mock 模型是确定性的规则规划器：相同输入得到相同结果，便于演示与测试；调用记录可通过 `/api/dev/model-calls` 查看，日志中也有每次调用的条目。

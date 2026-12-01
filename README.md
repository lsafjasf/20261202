# 指标异常解释工具（Anomaly Explainer）

面向值班分析员的指标异常解释工作台：在趋势图上点选异常时间点后，系统列出
**相关维度下钻、相似历史区间、候选可能原因与逐条证据**（由本地 Mock 模型生成）；
分析员可以**确认 / 排除原因**、填写判断依据、**保存分析备注**并**完成异常结论**。
当**数据回刷**或**相关事件撤回**时，系统自动重新验证原因并重开结论：
**人工确认/排除与备注永远不会被静默覆盖**，被新证据改变的人工项会保留结论并标记
「证据已变化」，同时写入审计时间线。

## 技术约束

- 后端：Go 1.24（`go.mod` 声明 `go 1.24`），**仅使用标准库**（`net/http`、
  `encoding/json`、`sync`、`crypto/sha256`、`embed` 等），零第三方依赖。
- 存储：全部状态持久化到 `data/state.json`（互斥锁 + 临时文件 + rename 原子写）；
  Mock 模型每次调用追加到 `data/model-calls.jsonl`。
- 前端：**原生 HTML + CSS + JavaScript** 单页（无框架、无构建、无 CDN），
  通过 `go:embed` 打包进二进制；图表为手写 SVG。
- 模型：`internal/mock` 为确定性规则 Mock（波形余弦相似度、维度/事件证据组装、
  回刷与撤回后的重新验证），记录 Prompt / 输出 / token / 延迟，可替换为真实模型。

## 快速开始

```sh
go run .                 # 默认监听 :8080，数据目录 ./data
# 打开 http://localhost:8080
```

首次启动若 `data/state.json` 不存在，会自动载入内置演示工作区（1 个指标、
2 个异常时间点、4 个维度分组、6 个相关事件、4 个历史区间）并运行首版 Mock 分析。

可选配置：

```sh
ADDR=:9090 DATA_DIR=/tmp/ae-data go run .     # 环境变量
go run . -addr :9090 -data /tmp/ae-data       # 命令行参数（优先级更高）
PORT=9090 go run .                            # 未设置 ADDR 时使用 PORT
go build -o anomalyexplainer . && ./anomalyexplainer
```

验证：

```sh
go vet ./...
go test ./...            # 引擎语义、存储原子性、HTTP 端到端全流程（含 -race）
```

## 演示脚本（推荐验收路径）

1. 打开页面，默认选中晚高峰主异常 `an_20261201_evening`（2026-12-01 20:00
   支付成功率跌至 91.1%，基线 98.6%）；也可点击图中红色菱形或左侧异常列表切换。
2. 查看「相关维度」（渠道 / 支付方式 / 区域 / 网关节点的偏离条）、
   「相似历史区间」（双 11 容量告警 0.88、微信渠道抖动 0.87、管道延迟 0.82、
   网关发布 0.76）与 4 条候选原因及其证据。
3. 在「网关发布变更引入超时」卡片填写依据后点**确认原因**；对「微信支付渠道侧
   故障」点**排除原因**；在「分析备注」保存备注；在底部「异常结论」填写摘要并
   点**完成结论**（页面出现绿色已结论横幅）。
4. 点右栏**执行数据回刷（演示场景）**：回刷补回 19:00–22:00 延迟事件，
   20:00 读数修正为 95.6%，维度与证据数值更新，Mock 重新验证（数据质量原因
   置信度 0.45→0.78 且判定「证据增强」）。
   - 异常结论自动变为**已重开（数据回刷）**，顶部琥珀色横幅提示；
   - 第 3 步的确认/排除结论与依据原样保留，对应卡片出现
     **「证据已变化」** 标记与逐条数值变化记录；
   - 回刷结果面板、审计时间线、Mock 调用记录同步更新；重复回刷幂等。
5. 在右栏「相关事件」对「微信支付渠道超时故障通告（INC-20261201-11）」点
   **撤回事件**，填写原因后确认：该事件证据标记**失效（删除线 + 撤回说明）**，
   原因置信度下调并判定「证据矛盾」；结论再次重开（相关事件撤回），人工确认项
   依旧保留并标记证据变化。
6. 点顶栏**重置演示数据**可随时回到初始种子（清空回刷/撤回/人工结论）。

## HTTP API（JSON）

所有写操作在服务端串行化（存储互斥锁），成功后原子替换 `state.json`；
校验失败返回 `400 {error}`，实体不存在返回 `404`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查、模型标识、当前数据版本 |
| `GET` | `/api/state` | 完整状态（指标/异常/原因/证据/事件/回刷/审计） |
| `GET` | `/api/anomalies/{id}` | 单个异常的完整解释工作区 |
| `POST` | `/api/anomalies/{id}/causes/{causeId}/decision` | 人工判断 `{decision: confirmed\|excluded\|pending, note, analyst}` |
| `POST` | `/api/anomalies/{id}/notes` | 保存分析备注 `{text, analyst}`（必填，≤2000 字） |
| `POST` | `/api/anomalies/{id}/conclude` | 完成结论 `{summary, analyst}` → `concluded` |
| `POST` | `/api/anomalies/{id}/reopen` | 分析员手动重开 `{reason?}` → `reopened` |
| `POST` | `/api/data/backfill` | 执行内置回刷场景 `{scenario?, analyst?}`，重验受影响异常 |
| `POST` | `/api/events/{id}/withdraw` | 撤回相关事件 `{reason?, analyst?}`，失效其证据并重验 |
| `POST` | `/api/reset` | 重新载入内置演示工作区并重新分析 |
| `GET` | `/api/audit?limit=` | 审计时间线（倒序） |
| `GET` | `/api/model-calls?limit=` | Mock 模型调用记录（读 JSONL） |
| `GET` | `/`、`/app.js`、`/styles.css` | `go:embed` 原生前端资源 |

典型调用：

```sh
curl -s localhost:8080/api/state | jq '.anomalies[0].id'
curl -X POST localhost:8080/api/anomalies/an_20261201_evening/causes/cause-evt_deploy_paygw_v283/decision \
  -H 'Content-Type: application/json' \
  -d '{"decision":"confirmed","note":"时间线与节点维度吻合","analyst":"林岚"}'
curl -X POST localhost:8080/api/anomalies/an_20261201_evening/conclude \
  -H 'Content-Type: application/json' -d '{"summary":"发布 v2.8.3 超时为主因"}'
curl -X POST localhost:8080/api/data/backfill -H 'Content-Type: application/json' -d '{}'
curl -X POST localhost:8080/api/events/evt_incident_wxpay_2012/withdraw \
  -H 'Content-Type: application/json' -d '{"reason":"演练通告误发"}'
```

## 关键业务规则

- **点选即解释**：异常点来自指标时序中的注入下跌；Mock 用 8 段跌幅轮廓做
  余弦相似度 + 量级/时长加权，返回达标历史区间并给出可解释的相似理由。
- **证据可追溯**：每条原因含指标读数、维度切片、关联事件、日志/管道/历史等
  证据，证据带稳定 ID、来源、引用（事件 ID / `dim:键:切片` / 异常点时间）
  与 `sha256` 内容指纹。
- **人工结论不可静默覆盖**：`decision / decisionNote / decidedBy / decidedAt`
  只由判断接口写入；回刷与撤回的重新验证只更新 `confidence / verifyState /
  verifyNote / evidence / changes / evidenceChanged`。测试显式断言这些字段不变。
- **证据变化标记**：重新验证后若证据指纹变化，置 `evidenceChanged=true` 并追加
  `CauseChange`（旧值→新值、证据失效、置信度/判定变化）；页面在原因卡片与
  重开横幅中展示「证据已变化」。
- **结论重开**：异常状态机为 `analyzing → concluded → reopened`（reopened
  后可再次完成结论）。回刷/撤回发生时，只要异常已有人工工作（已完成结论，
  或存在确认/排除判断、分析备注），就转为 `reopened`、追加 `ReopenRecord`
  并写审计 `anomaly.reopened`；完全未处理的异常保持 `analyzing`，仅写
  `anomaly.reverified` 与证据变化。回刷按时间窗只影响重叠异常（午间异常不
  受晚高峰回刷影响）；事件撤回只影响链接该事件的原因/异常。
- **撤回语义**：事件置 `withdrawn`，其事件证据置 `invalid`（保留原文与撤回
  原因、划线展示），关联原因置信度下调至原来的 40%（下限 0.12）并判
  `contradicted`。重复回刷/撤回幂等，不重复计数、不重复升级版本。
- **审计与模型日志**：确认/排除/恢复、备注、结论、重开、回刷、撤回、重置
  全部追加带序号审计条目；Mock 每次调用落 `model-calls.jsonl` 并可在页面
  「Mock 模型调用记录」与 `/api/model-calls` 查看。

## 目录结构

```
main.go                  入口：配置（flag/环境变量）、存储打开、首次种子、HTTP 与优雅关闭
go.mod                   module anomalyexplainer（go 1.24，零依赖）
internal/model/types.go  领域类型与状态/枚举常量
internal/store/store.go  JSON 原子持久化、读写锁、审计序号、模型调用 JSONL
internal/seed/           演示数据：指标序列、异常与维度、事件、历史区间、回刷场景
internal/mock/           本地 Mock 模型：相似度、原因/证据组装、指纹、回刷/撤重回验
internal/api/            路由、JSON API、动作编排、静态资源与日志/恢复中间件
web/embed.go             go:embed index.html / styles.css / app.js
web/index.html           单页骨架（顶栏、图表、列表、详情、侧栏、撤回弹窗、Toast）
web/styles.css           原生 CSS（变量、网格布局、卡片/标签/图表/弹窗、响应式）
web/app.js               状态拉取、SVG 图表、全部渲染与交互（事件委托）
data/                    运行时生成：state.json / model-calls.jsonl（已 gitignore）
```

## 测试与验证

- `go test ./...`：Mock 分析确定性/相似度排序/指纹敏感性、撤回与回刷中人工
  结论保留与证据标记、存储原子写与失败不落地、HTTP 端到端（健康/静态资源/
  校验 400/404/回刷全流程/撤回重开/重置）。`go test -race ./...` 在
  Go 1.24.4 与 Go 1.27 下均通过。
- 已用无头 Chromium（Playwright 驱动）对完整路径做 34 项点击/渲染断言：
  图表与列表切换异常、确认/排除、备注、结论、回刷横幅与标记、撤回弹窗与
  证据失效、hash 路由、最终 API 状态，控制台无错误。

本项目为离线演示与流程骨架：相似度为轮廓规则、原因为模板化证据组装；接入真实
模型时只需在 `internal/mock` 保持同样的分析/重验入口并替换实现，持久化、
状态机与前端无需改动。

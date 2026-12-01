# 指标口径变更影响分析

分析员提交指标旧版与新版口径后，系统对**计算公式、统计范围、时间窗**做字段级前后对照，
由本地 mock 模型（确定性规则，不依赖外部服务）解释变化，并沿**图表、报表、自动化任务**
传播影响，列出受影响产物、负责人与需要补数的时间段。误报可逐条排除，确认后自动生成复核任务；
**已发布产物保留旧口径快照**，重新发布时才升级到新版本。

## 技术栈

- Go 1.24（仅标准库：`net/http`、`encoding/json`、`sync` 等）
- 单个 JSON 文件持久化（原子写：临时文件 + rename）
- 原生 HTML / CSS / JavaScript，无前端框架、无第三方依赖

## 目录结构

```
cmd/server/          程序入口
internal/model/      指标、变更单、资产、复核任务数据模型
internal/store/      JSON 文件存储（互斥锁 + 原子写）
internal/analyzer/   字段 diff、补数区间、mock 解释、影响传播
internal/service/    提交分析、误报排除、确认传播、重新发布编排
internal/server/     HTTP 路由与 JSON API
internal/seed/       演示种子数据（3 个指标、8 个下游产物）
web/                 原生前端页面
data/db.json         运行后生成的数据文件
```

## 启动

```bash
go run ./cmd/server
# 可选参数
go run ./cmd/server -addr :8080 -data data/db.json -web web
```

打开 http://localhost:8080 即可使用。首次启动自动写入种子数据。

## 业务流程

1. 在「选择指标」中点击任一指标，页面带出当前版本作为旧版口径。
2. 在右侧编辑新版口径（公式/范围/时间窗等）与生效日期，提交分析。
3. 查看 mock 模型解释、修改前后对照、受影响产物及补数时间段。
4. 对不准确的字段变化或受影响产物点击「标记误报」，补数区间与解释会实时重算。
5. 点击「确认变更并生成复核任务」：
   - 指标写入不可变新版本（v1 → v2 → v3 …）；
   - 未发布产物直接跟随新版本；
   - 已发布产物保留旧口径快照并标记「待重新发布」；
   - 自动生成复核任务，含负责人、补数时间段与核对清单。
6. 在「产物与口径快照」页对待重发产物执行重新发布，快照升级到当前版本。
7. 在「复核任务」页点击复核通过，变更单状态同步更新。

## 补数规则（本地 mock 模型）

| 变化类型 | 回溯窗口（截至生效日前一天） |
| --- | --- |
| 时间窗变化 | 12 个月 |
| 计算公式变化 | 6 个月 |
| 统计范围变化 | 6 个月 |

一次变更包含多类变化时取影响面最大的一类；被标记为误报的变化不参与补数计算。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/metrics` / `/api/metrics/{id}` | 指标与版本历史 |
| GET | `/api/assets` | 下游产物与口径快照 |
| POST | `/api/assets/{id}/republish` | 重新发布并升级快照 |
| POST | `/api/changes` | 提交新旧口径，返回 diff 与影响分析 |
| GET | `/api/changes` / `/api/changes/{id}` | 变更单列表与详情 |
| POST | `/api/changes/{id}/exclude` | 误报排除/恢复（`target=field|impact`） |
| POST | `/api/changes/{id}/confirm` | 确认变更、传播并生成复核任务 |
| GET | `/api/review-tasks` | 复核任务列表 |
| POST | `/api/review-tasks/{id}/complete` | 复核通过 |

## 测试

```bash
go test ./...
```

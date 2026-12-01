# 内容主题缺口分析工作台

面向内容运营的主题缺口分析流程：导入已有文章标题与计划主题后，系统把每个主题分为
**覆盖充分 / 内容偏少 / 完全缺失** 三类，并通过**本地 Mock 模型**生成简短分析与行动建议；
运营可调整充分阈值、排除/恢复资料（必填依据）、把主题标记为不适用；支持**跨部门主题合并**
（保留来源、可撤销重算）与**主题拆分**（逐篇记录纳入/归属依据、可撤销）。每次重算都会留存
**不可变报告快照**，合并、拆分、排除、恢复等全部动作进入**审计日志**，全过程可追溯。

## 技术约束

- 后端：Go 1.24（`go.mod` 声明 `go 1.24`），**仅使用标准库**，无任何第三方依赖。
- 前端：**原生 HTML + CSS + JavaScript**（单页应用，无框架、无构建步骤、无外部 CDN），
  通过 `go:embed` 打包进二进制。
- 状态：全部持久化为 `data/state.json`（原子写入：临时文件 + rename）；报告快照为
  `data/snapshots/rpt-XXXX-<时间>.json`；Mock 模型调用记录追加到 `data/model-calls.jsonl`。
- 模型：`internal/analyze` 中的 `MockAdvisor` 以结构化 Prompt 生成确定性的中文建议，
  并记录 token / 延迟 / Prompt / 输出；可无缝替换为真实模型客户端（实现 `Advisor` 接口）。

## 快速开始

```bash
go run .
# 打开 http://localhost:8080
```

首次启动若 `data/state.json` 不存在，会自动载入内置示例工作区（30 篇文章、13 个跨部门主题、
1 篇带排除依据的重复稿件）并生成首版报告。也可以：

```bash
go build -o gapanalysis . && ./gapanalysis
DATA_DIR=/path/to/data ADDR=:9090 go run .   # 自定义数据目录与监听地址
```

环境变量：`DATA_DIR`（默认 `./data`）、`ADDR`（默认 `:8080`）、`PORT`（未设置 `ADDR` 时使用）。

运行测试：

```bash
go test ./...
```

## 完整工作流

1. **导入资料**：在「导入资料」页每行一个粘贴文章标题（可填来源），或上传 `.txt` / `.json`
   文件；主题按 `部门 | 主题名 | 关键词1,关键词2` 每行一个导入（部门、关键词可省略，
   也支持 `部门:主题`）。标题/主题按归一化文本去重。
2. **自动分析**：引擎用关键词子串匹配（英文大小写不敏感，主题名 always 作为匹配词），
   按阈值分类：纳入文章数 `≥ 阈值` 为覆盖充分，`1..阈值-1` 为内容偏少，`0` 为完全缺失。
   Mock 模型为每个主题和总体生成建议，同时落一份报告快照。
3. **调整范围**：在报告页修改「充分阈值」（1–20）并重算；在「资料与审计」页排除文章
   （必须填写排除依据）或恢复纳入；在报告卡片上把主题标记为不适用（必填原因）或恢复。
   被排除文章不计入数量，但仍作为“候选排除证据”出现在报告中并保留原因。
4. **主题治理**：在「主题治理」勾选 ≥2 个生效主题（可跨部门）执行合并，合并记录快照保存
   每个来源主题的 ID / 名称 / 部门，合并主题的关键词默认为各来源关键词并集；可撤销合并，
   来源主题恢复生效、合并主题标记 `reverted` 保留。对单个主题可拆分为 ≥2 个子主题，
   系统按子主题关键词对每篇文章给出 `assigned / ambiguous / unassigned` 归属决策与理由，
   可撤销拆分恢复父主题。所有治理动作后自动重算并关联新报告。
5. **快照与追溯**：「缺口报告」页列出全部快照，可打开任意历史报告只读查看；
   「资料与审计」页提供审计时间线（动作、对象、摘要、依据）与 Mock 调用记录。

## 目录结构

```
main.go                  入口：配置、存储打开、首次种子、HTTP 服务与优雅关闭
go.mod                   module gapanalysis（go 1.24，零依赖）
internal/model/          领域类型与报告/快照结构
internal/store/          JSON 状态持久化、原子写、快照索引、模型调用日志
internal/analyze/        关键词匹配、三分类、报告构建、拆分归属、本地 Mock 模型
internal/seed/           内置示例数据（四部门、跨部门生命周期合并候选）
internal/api/            HTTP 路由、JSON API、请求解析与编排
web/embed.go             go:embed 前端资源
web/index.html           单页骨架
web/styles.css           全部样式（原生 CSS 变量，无框架）
web/app.js               全部交互与视图渲染（原生 JS）
data/                    运行时生成：state.json / snapshots/ / model-calls.jsonl（已 gitignore）
```

## HTTP API（JSON）

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 健康检查与模型标识 |
| `GET /api/bootstrap` | 一次性返回状态、最新完整报告、最近模型调用、部门列表 |
| `POST /api/articles/import` | 导入文章 `{source, text}` 或 `{titles:[...]}`，自动去重并重算 |
| `POST /api/articles/{id}/decision` | 排除/恢复文章 `{excluded, reason}`，排除必填依据并重算 |
| `POST /api/topics/import` | 导入主题 `{text}`（解析管道格式）或 `{topics:[...]}` 并重算 |
| `PUT /api/settings` | 更新 `{sufficientThreshold}`（1–20）并重算 |
| `POST /api/topics/{id}/not-applicable` | 标记不适用 `{reason}` 并重算 |
| `POST /api/topics/{id}/activate` | 恢复不适用主题并重算 |
| `POST /api/topics/merge` | 合并 `{sourceIds:[≥2], name?, department?, keywords?, reason?}` |
| `POST /api/merge-ops/{id}/undo` | 撤销合并、恢复来源、重算并关联撤销报告 |
| `POST /api/topics/{id}/split` | 拆分 `{children:[{name,keywords}], reason?}`，生成归属依据 |
| `POST /api/split-ops/{id}/undo` | 撤销拆分、恢复父主题并重算 |
| `POST /api/reports/recompute` | 手动重算，生成新快照 |
| `GET /api/reports` | 快照索引（按序号倒序） |
| `GET /api/reports/{id}` | 读取任意不可变快照全文 |
| `GET /api/audit?limit=` | 审计条目（倒序） |
| `GET /api/model-calls` | Mock 模型调用记录 |
| `POST /api/demo/load` | 重新载入内置示例并生成报告 |
| `POST /api/reset` | 清空状态、快照与调用日志 |

所有写操作在服务端串行化（存储互斥锁），校验失败返回 `400 {error}`，实体不存在返回 `404`。

## 追溯与快照设计

- **报告快照不可变**：每次重算分配递增 `rpt-XXXX`，写入独立 JSON 文件并在 `state.json`
  的 `reports` 索引登记；新增资料、调整、合并、拆分、撤销都会新增快照，绝不覆盖旧报告。
- **合并来源保留**：`MergeOp.sources` 是合并时刻 `{topicId,name,department}` 的快照；
  合并主题自身也带 `sources` 链；撤销后合并主题保留为 `reverted`，来源主题恢复 `active`。
- **拆分依据可查**：`SplitOp.assignments` 逐篇记录决策（`assigned/ambiguous/unassigned`）、
  命中关键词与中文理由；父主题与子主题通过 `parentId / splitInto / splitOpId` 互链。
- **纳入/排除依据**：每条报告证据含命中关键词与“标题命中关键词…”纳入依据；被排除文章带
  `excludeReason` 出现在 `excludedMatches`；排除/恢复/标记 N/A 均追加审计条目。
- **审计日志**：`state.audit` 为追加式序号记录（动作、实体、摘要、依据、详情），
  前端「资料与审计」页以时间线呈现。

## 验证

- `go build ./...`、`go vet ./...`、`go test ./...` 全部通过（含引擎分类/匹配、种子数据
  报告断言、拆分归属、快照并发序号、HTTP 端到端合并/撤销/拆分/重置）。
- 已用无头 Chromium 对五个页签、合并/拆分弹窗、历史快照切换做点击冒烟，页面无异常。

## 说明

本项目为离线演示与流程骨架：匹配采用关键词子串策略（对中文短标题足够直观），Mock 模型为
规则模板；接入真实模型时只需在 `internal/analyze` 增加 `Advisor` 实现并在 `api.Server`
注入，持久化与追溯流程无需改动。

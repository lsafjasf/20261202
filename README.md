# 表单帮助文案工作台（Form Help Copy Workbench）

把「表单帮助文案生成工具」直接做在一个**真实表单页面**里：宿主页面是一张带条件显示与跨字段依赖的
「企业开票与交付信息登记」表单，工具以同一页面的四个标签页呈现——**表单页 / 文案工具 / 规则与依赖 / 运行记录**。
运营/表单设计者提交字段名、用途与常见错误后，本地 Mock 模型生成简短说明与示例，并逐段标注可能引起歧义的位置；
可逐字段**采纳、改写、复制示例**。字段规则变更时，系统沿依赖链找出全部受影响文案并批量重算：
Mock 来源自动更新，**人工版本原样保留**，冲突建议进入队列**逐字段确认**。

## 技术约束

- 后端：**Go 1.24**（`go.mod` 声明 `go 1.24`），**仅使用标准库**，零第三方依赖。
- 前端：**原生 HTML + CSS + JavaScript**（单页应用，无框架、无构建步骤、无外部 CDN/字体），
  通过 `//go:embed all:web` 打包进二进制。
- 存储：全部状态持久化到 `data/state.json`（临时文件 + `rename` 原子写入）；
  每次 Mock 调用（Prompt / 输出 / tokens / 延迟）追加到 `data/model-calls.jsonl`；
  关键动作写入状态内审计事件（最多保留 500 条）。
- 模型：`internal/mockgen` 的 `Generator` 是**确定性本地 Mock**（规则模板 + 中文文案拼装 + 歧义标注），
  输入输出形状与真实模型客户端一致，可替换为真实 LLM。

## 快速开始

```bash
# 使用 Go 1.24+（本机另备 /home/hj/go124/go/bin/go 为 1.24.4）
go run .
# 打开 http://localhost:8080
```

首次启动若 `data/state.json` 不存在，会自动载入内置示例工作区（16 个字段、7 条依赖边、
3 个预置人工版本）并为全部字段生成首版文案。也可以：

```bash
go build -o formhelp . && ./formhelp
DATA_DIR=/path/to/data ADDR=:9090 go run .   # 自定义数据目录与监听地址
PORT=9090 go run .                            # 仅改端口（未设置 ADDR 时生效）
```

运行测试：

```bash
go test ./...
go vet ./...
```

## 页面与工作流

1. **表单页（宿主页面）**：按字段规则原生渲染控件，实时执行条件显示与跨字段校验
   （如 `发票类型=增值税专用发票` 时才显示税号/开户行/账号；`期望交付日期 ≥ 下单日期`）。
   每个字段下方直接展示已采纳的帮助说明与示例，歧义片段以彩色 `<mark>` 高亮，悬停可见原因与建议；
   「复制」按钮可复制示例。
2. **文案工具**：左侧字段列表显示状态徽章（未生成 / 建议待采纳 / 已采纳 rN / 人工版本 rN / 待确认冲突）
   与下游依赖数；右侧可编辑字段名、用途、常见错误、控件类型，「保存并重新生成」即调用 Mock；
   建议卡片包含简短说明、可直接填入的示例、歧义位置清单（点击条目联动高亮）与
   「采纳为字段说明 / 改写 / 复制示例 / 复制说明全文 / 重新生成」。
   「＋ 新增字段并生成」弹窗收集字段名、用途、常见错误、类型与最大长度，提交后立即生成。
3. **规则与依赖**：编辑必填、长度、正则与格式说明、数值范围、选项（值+文案）、
   条件显示（all/any + eq/neq/in/nonempty/empty/gte/lte）、跨字段比较、显式依赖；
   「保存规则并分析影响」后，依赖图（SVG，箭头为传播方向，点击节点切换字段）与影响面板
   列出每个受影响字段的层级、传播路径（如 `发票类型 → 统一社会信用代码 → 纳税人身份`）与边原因。
4. **批量重算与冲突确认**：点击「批量重算受影响文案」沿 BFS 依赖闭包逐字段重算：
   - 无生效文案：仅刷新建议；
   - 当前生效为 Mock 来源：新文案与旧版不同时自动更新到下一修订号，旧版归档进历史并记审计；
   - 当前生效为**人工版本**：绝不覆盖，生成带具体理由的 `Conflict`（数字约束与新旧规则比对、
     旧选项引用、必填措辞、依赖链传播路径），进入下方冲突队列。
   冲突卡片左右对比「保留的人工版本」与「基于新规则的建议」，每个字段独立提供
   **采纳新建议 / 保留人工版本 / 改写后确认**，没有批量覆盖入口。
5. **运行记录**：审计事件时间线（规则变更、生成、采纳、人工改写、自动更新、冲突产生/确认、重置）
   与 Mock 模型调用日志（可展开 Prompt 与输出）。顶栏「重置示例」可恢复初始工作区并清空模型日志。

## 依赖链与传播方向

依赖边 `A → B` 表示 **A 的规则变化会传播到 B 的文案**，来源有三类：

- 条件显示：`B.rules.visibleWhen.conditions[].field = A`；
- 跨字段校验：`B.rules.cross.field = A`；
- 显式依赖：`B.rules.dependsOn` 包含 `A`。

影响分析从变更字段沿出边 BFS，得到含深度与完整路径的闭包；内置示例中修改
`invoice_type`（如把「增值税专用发票」更名）会传播到 `tax_number`、`bank_name`、`bank_account`
（第 1 层）与 `taxpayer_type`（第 2 层，其显示条件引用 `tax_number` 非空）。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查与模型标识 |
| `GET` | `/api/state` | 完整工作区状态（字段/提案/生效文案/历史/冲突/事件） |
| `GET` | `/api/logs/model?order=desc` | Mock 模型调用记录 |
| `POST` | `/api/fields` | 新增字段（body 含 `generate:true` 时立即生成） |
| `PUT` | `/api/fields/{id}` | 更新字段名/用途/常见错误/类型 |
| `PUT` | `/api/fields/{id}/rules` | 保存规则，返回 `summary` 变更摘要与 `impact` 影响报告 |
| `POST` | `/api/fields/{id}/generate` | 单字段调用 Mock 重新生成 |
| `POST` | `/api/fields/{id}/adopt` | 逐字段采纳最新提案 |
| `PUT` | `/api/fields/{id}/copy` | 保存人工改写版本 `{help,example}` |
| `POST` | `/api/fields/{id}/conflict/resolve` | 冲突逐字段确认 `{decision: adopt|keep|edit, help, example}` |
| `POST` | `/api/impact` | 按当前已保存规则分析 `{fieldId}` 影响链 |
| `POST` | `/api/recompute` | 对 `{changedFieldId}` 执行批量重算，返回汇总与新状态 |
| `POST` | `/api/reset` | 重置为内置示例 |

所有写接口返回 `{ok:true, state:{...}}`（规则/重算接口额外返回 `impact`/`result`）；
校验失败返回 `400 {ok:false,error}`，字段不存在返回 `404`。请求体上限 1 MiB。

## 目录结构

```
main.go                 入口：环境变量、存储引导、embed 前端、HTTP 服务
internal/model/         领域类型（Field/Rules/Proposal/Mark/Conflict/State/Impact）
internal/store/         JSON 原子持久化、审计事件、model-calls.jsonl
internal/mockgen/       本地确定性 Mock 文案/示例/歧义标注生成器
internal/engine/        依赖图、影响传播、规则校验/差异、冲突检测、批量重算与状态流转
internal/seed/          内置示例表单（16 字段、条件链与跨字段链、预置人工文案）
internal/api/           HTTP 路由与 JSON 处理器、请求日志中间件
web/                    index.html + styles.css + app.js（原生单页）
```

## 测试覆盖

- `internal/mockgen`：生成确定性、示例值、标注 rune 偏移与引用对齐、错误条目拆分。
- `internal/engine`：三级依赖链传播路径、种子表单二级链、规则校验、批量重算的
  Mock 自动更新 / 人工保留 / 冲突理由 / 逐字段确认 / 历史归档 / 错误语境过滤。
- `internal/store`：state.json 原子往返、事件持久化、JSONL 恢复与重置。
- `internal/api`：健康/状态、新增-生成-采纳-改写、规则变更→影响→重算→冲突→保留、
  链上传播冲突、非法规则 400、模型日志。

扩展为真实模型时，只需让生成器实现与 `mockgen.Generate` 相同的输入输出（结构化 Prompt 已由
`mockgen.BuildPrompt` 产出并记入日志），在 `main.go` 注入新客户端即可，业务与前端无需改动。

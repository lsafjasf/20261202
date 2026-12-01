# GoalFlow · 季度目标拆解与冲突复核闭环

基于 **Go 1.24 标准库 + JSON 文件 + 原生 HTML/JavaScript** 实现的季度目标拆解页面。
不使用任何 Web 框架、前端框架或外部模型服务；“模型”是仓库内确定性的本地 Mock
规则引擎（`internal/mockmodel`），所有建议可复现、可复核。

## 需求闭环对照

| 需求 | 实现位置 | 可复核证据 |
| --- | --- | --- |
| 员工输入岗位目标，系统建议可衡量季度目标、检查点、截止日期 | `internal/mockmodel/model.go`、`web/js/views.js` | 建议含指标/基线/目标值、3 个带日期检查点；`scripts/verify_e2e.py` 第 1 组断言 |
| 标出描述模糊的位置 | Mock 模糊词典 + rune 偏移；页面内联高亮与问题列表 | `VagueSpan{Start,End}` 偏移经测试逐字校验 |
| 员工可编辑、删除、提交主管确认 | `internal/service/service.go`（Create/Update/Delete/Submit）、`web/js/modals.js` | 草稿→提交→审核状态机；软删除保留记录 |
| 上级修改目标时逐项显示冲突 | `internal/engine/engine.go` 字段级 diff + `preview-change`；审核页修订弹窗 | 每个字段 old→new、严重级别、进度影响逐项渲染 |
| 已完成进度不能因换版本丢失 | 检查点稳定 ID + 追加式 `ProgressRecord` + 不可变 `GoalRevision` 快照 | 57 项 e2e 中断言：删除已完成检查点后记录仍在、v1 快照保留 |
| 上级目标变更逐层显示冲突传播 | 对齐链接图 + 携带新值的 BFS 传播，报告按层分组 | 种子树 公司→部门→团队→个人 4 层；e2e 断言层数/路径/阻断项 |
| 员工已完成进度和旧承诺不能被自动覆盖 | 级联只登记 `Conflict(open)`，下游目标内容/版本不变；`align/keep/discuss/close` 显式解决 | e2e 断言下游仍为 v1、旧值不变；`align` 才生成员工新版本 |

## 快速开始

要求 Go 1.24+（开发环境使用 Go 1.27 编译，`go.mod` 声明 `go 1.24`，无第三方依赖）。

```bash
go run .
# 打开 http://localhost:8090/
```

常用参数 / 环境变量：

```bash
go run . -addr :18091 -data ./data          # 自定义端口与数据目录
ADDR=:18091 DATA_DIR=./data go run .         # 等价的环境变量方式
go build -o goalflow . && ./goalflow
```

首次启动自动写入种子数据到 `data/store.json` 与 `data/audit.jsonl`；
页面右上角可切换三个 Mock 身份（林岚=员工 / 周衡=研发主管 / 陈远=研发总监），
也可在「复核中心」或顶栏一键「重置演示数据」（`POST /api/admin/reset`）。

## 目录结构

```
main.go                     入口：参数、嵌入 web、装配服务
go.mod                      module goalflow，go 1.24，零依赖
internal/domain/            领域模型：Goal/Revision/Checkpoint/Progress/Conflict/Link/Event
internal/store/              JSON 文档存储（互斥锁 + 临时文件原子改名）+ audit.jsonl 追加日志
internal/seed/               确定性演示种子：四层目标树、进度、对齐链接、历史事件
internal/mockmodel/         本地 Mock“模型”：模糊检测、主题模板、指标/截止日期生成
internal/engine/            纯逻辑：字段 diff、进度影响、对齐图逐层传播、报告汇总、校验
internal/service/            用例编排：状态机、版本快照、冲突登记与显式解决、审计事件
internal/httpapi/           net/http 路由、JSON API、嵌入静态资源、访问日志
web/index.html              单页骨架
web/styles.css              设计系统与全部组件样式
web/js/api.js               API 客户端 + 徽章/弹窗/Toast 等基础工具
web/js/components.js        目标卡片、检查点、冲突项、传播报告、层级树、模糊标注
web/js/modals.js            目标编辑器、打卡、版本历史、冲突列表、修订+预览流程
web/js/views.js             员工工作台 / 主管审核 / 传播视图 / 复核中心
web/js/app.js               全局状态、事件委托与动作编排
scripts/verify.sh          构建 + 起服务 + 运行 e2e 断言（57 项）
scripts/verify_e2e.py      零依赖 Python 端到端验证驱动
```

## 推荐演示剧本（约 5 分钟走完整闭环）

1. **员工生成建议**：以「林岚」身份在员工工作台输入岗位目标
   （可直接用页面占位示例，或输入含“提升/优化/加强/尽快”的文字），
   点击「✨ 生成建议（Mock）」。观察：生成 3-5 个带指标、基线、目标值和
   3 个检查点日期的季度目标；原文中模糊词被高亮，下方列出原因与改写建议。
2. **编辑/删除/提交**：对建议卡片点「编辑该建议」修改字段或检查点，
   「删除建议」移除本地建议，「保存为草稿」入库；在「我的季度目标」中
   可继续编辑、删除（软删除）或「提交主管确认」。
3. **主管逐项修订（进度不丢）**：切换「周衡」→ 主管审核，打开林岚已确认的
   「订单核心接口性能优化达标」（已有 2 个完成检查点），点「修改目标 ·
   预览逐项冲突」。把 P95 目标 `≤ 200ms` 改为 `≤ 150ms`、把已完成的
   `cp-e1-2` 日期提前、删除已完成的 `cp-e1-1`，点「预览」：
   每个字段的 old→new、阻断级别、完成记录数逐项列出。应用修订后目标升到
   v2，版本历史保留 v1 快照，3 条进度记录原样保留，被移出的检查点进度在
   卡片“历史保留”区和版本快照中仍可见。
4. **上级目标逐层传播（不自动覆盖）**：切换「陈远」→「上级目标 · 传播冲突」，
   在层级树顶部对「四季度核心交易体验跃升」点「变更/修订」，把可用率目标
   `≥ 99.95%` 改为 `≥ 99.99%`、把 `cp-co-2` 日期改为 `2026-11-13`，
   预览可见 **5 个图层卡片 / 4 个传播层**：公司 → 部门（可用率档位+演练日期）
   → 团队（里程碑日期接力）→ 林岚两个个人目标；其中 `g-emp-1` 的已完成
   检查点日期冲突为**阻断级**并显示进度保护提示。应用后只有公司目标升 v2，
   下游全部仍是 v1、旧值不变，5 个下游冲突进入待处理台账。
5. **员工显式处理冲突**：切回「林岚」，在传播视图对 `g-emp-1` 的阻断冲突点
   「接受对齐 · 生成新版本」（填写说明）：目标生成 v2 并写入新日期，完成
   进度仍在；对 `g-emp-2` 点「保留旧承诺」：目标版本与日期不变，冲突记为
   `kept`。主管身份可对其余冲突「主管关闭」或协商。
6. **复核中心**：查看统计、审计时间线（创建/建议/提交/通过/修订/传播/解决/
   打卡/更正）、任意目标的不可变版本快照 JSON、完整冲突台账与变更批次 ID；
   磁盘上 `data/store.json` 为全部状态，`data/audit.jsonl` 为追加式事件流。

## HTTP API（JSON）

所有接口以请求头 `X-Actor-Id: u-linlan|u-zhouheng|u-chenyuan` 标识 Mock 身份
（缺省 `u-linlan`）；写接口请求体均为 JSON。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 全量读模型：用户、目标（含派生完成/冲突计数）、版本、进度、冲突、事件 |
| GET | `/api/audit` | 读取 `audit.jsonl` 审计事件 |
| POST | `/api/admin/reset` | 重置为确定性种子数据并重写审计日志 |
| POST | `/api/mock/suggest` | `{text, quarter}` → 建议目标 + 模糊跨度 |
| POST | `/api/goals` | 新建草稿（`GoalPatch` + 可选 `origin`） |
| PUT | `/api/goals/{id}` | 员工编辑草稿/被退回目标（版本 +1 并快照） |
| DELETE | `/api/goals/{id}` | 软删除草稿/被退回目标 |
| POST | `/api/goals/{id}/submit` · `/withdraw` | 提交 / 撤回 |
| POST | `/api/goals/{id}/approve` · `/reject` | 主管通过 / 退回（reject 需 reason） |
| POST | `/api/goals/{id}/checkins` | 追加进度 `{checkpointId, kind: complete|update, note}` |
| DELETE | `/api/checkins/{id}` | 更正/删除误录进度（留审计） |
| POST | `/api/goals/{id}/preview-change` |  dry-run：字段 diff + 逐层传播报告，不落库 |
| POST | `/api/goals/{id}/apply-change` | `{patch, note, approve}`：根目标新版本 + 冲突登记 |
| POST | `/api/conflicts/{id}/resolve` | `{decision: align|keep|discuss|close, note}` |

## 可复核性设计

- **单一 JSON 文档**：`data/store.json` 保存 `users/goals/revisions/progress/
  conflicts/events/seq`；写入走“临时文件 + rename”原子替换，互斥锁保护。
- **追加式审计**：每个用例动作同时写入 `data/audit.jsonl`（每行一个事件），
  事件含操作者、时间、目标、变更批次 `changeId`、版本 `revisionId` 与摘要。
- **版本不可变**：每次内容修订追加 `GoalRevision` 完整快照（v1 起编号），
  版本浏览器与 API 均可回溯任意历史内容。
- **进度不绑定版本内容**：`ProgressRecord` 只追加，引用稳定的 `CheckpointID`
  与记录时的 `Revision`；检查点改名/改期/被移出都不会删除记录，完成态由
  记录派生。
- **冲突不自动覆盖**：上级变更只修订变更根目标；下游通过显式对齐链接计算
  冲突并登记为 `open`。只有负责人对某冲突选择 `align` 时，才会把该传播值
  写入其目标并生成新版本；`keep` 则明确保留旧承诺。阻断级冲突在涉及已完成
  检查点时自动标记。

## 验证

```bash
go test ./...                 # 引擎传播/进度保护/校验 + Mock 确定性测试
bash scripts/verify.sh        # 构建二进制、随机端口起服务、运行 57 项 e2e 断言
```

`scripts/verify_e2e.py` 覆盖：Mock 建议与 rune 偏移、员工 CRUD/提交、主管
逐项预览与修订、已完成进度跨版本保留、四层传播与阻断冲突、403 权限、
align/keep/close 解决、审计文件与持久化、软删除与进度更正。

前端为零依赖原生 JS，已通过 `node --check` 语法检查与真实 Chrome（CDP）
端到端冒烟：四个视图渲染、建议生成与模糊标注、审核预览、四层传播报告、
应用修订、冲突处理弹窗与复核时间线均无页面异常。

## 说明

- 数据与模型均为本地 Mock，不发起任何网络请求；切换身份仅为演示权限闭环，
  不是真实鉴权。
- 种子季度为 `2026Q4`（含进行中的进度）；建议表单默认生成 `2027Q1`
  （季度起始 +20/+52/+84 天得到三个检查点截止日，可在编辑器中调整）。

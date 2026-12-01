# CSV 数据质量检查台（csvquality）

导入 CSV 表格后自动检查 **缺失值、重复记录、格式异常、疑似异常数值**，输出可定位到
「数据行 / CSV 物理行 / 列 / 稳定字段」的问题清单与分类计数；支持带理由忽略、批量忽略、
CSV/JSON 导出与全程审计。规则版本、字段映射或字段类型变化时，**只重跑受影响规则**；
CSV 列重命名或类型迁移通过稳定字段标识（`fld_…`）复用身份，忽略理由跨重跑保留。

技术约束：后端仅使用 **Go 1.24 标准库**（`net/http`、`encoding/csv`、`encoding/json`、
`crypto/sha256` 等，零第三方依赖）；前端为 **原生 HTML/CSS/JavaScript，无框架、无构建步骤**，
通过 `go:embed` 随二进制发布；数据持久化为 **JSON 文件**（`data/state.json` + 追加式
`data/audit.jsonl`）；“模型”响应来自进程内 **确定性本地 Mock**（`local-mock-quality-v1`，
不访问网络），每次调用都记入 `state.json` 的 `modelCalls`。

## 快速开始

```bash
go run .                 # 默认监听 :8080，数据目录 ./data，首次启动自动写入示例数据集
# 或
go build -o csvquality . && ./csvquality -addr 127.0.0.1:8080 -data ./data
# 环境变量：PORT=8081 DATA_DIR=./data go run .   （-addr 优先级最高）
go test ./...            # 引擎增量逻辑 + HTTP 端到端测试
```

打开 <http://localhost:8080> 即可使用。内置示例 `web/sample.csv`（客户订单表，38 行 × 9 列，
预置四类问题与 1 条带理由的已忽略问题），也可在页面点「载入内置示例客户表」或直接访问
<http://localhost:8080/sample.csv> 下载。

## 页面与使用流程

- **检查结果**：五张计数卡（总数 + 四类）可点击筛选；运行面板展示最近一次增量检查的
  「重跑 N 条 / 复用 M 条」与每条规则的判定原因；支持增量检查、强制全量重跑、查看增量计划、
  本地 Mock 质检摘要。问题表支持类别/状态/关键词筛选、分页、多选批量忽略、单条忽略（必填理由）、
  取消忽略、逐条「AI 解读」（本地 Mock），并可导出 **CSV（带 UTF-8 BOM，含状态与忽略理由）**
  或 **JSON**。
- **字段映射**：把当前 CSV 列绑定到稳定字段 `fld_…`（可新建字段、改规范名、迁移类型
  string/integer/number/boolean/date/email/phone）。保存后一次性提交映射与类型变更并触发增量检查。
  「重新导入」上传新 CSV 时按 旧列名 → 同位置 → 规范名 自动匹配稳定字段，列改名但顺序/数据不变时
  所有规则指纹一致、全部复用。
- **规则与版本**：内置「缺失值检查」「重复记录检查」，并按推断类型为邮箱/手机/日期/整数/数值/
  布尔字段自动生成格式规则、为数值字段生成 IQR/Z-Score 离群规则，另有示例正则规则
  （会员等级 `^[ABC]$`）。编辑配置或名称会把规则版本 `v1 → v2…` 并升级配置指纹；可启停、
  新建自定义规则（含正则）、删除自定义规则。
- **审计日志**：导入/重新导入、映射提交、字段创建/改名/类型迁移、规则创建/版本变更/启停/删除、
  忽略（含理由）/取消忽略/批量忽略、检查运行、导出全部记录；`data/audit.jsonl` 为只追加镜像。
  同页展示本地 Mock 模型调用记录（prompt/output/tokens/耗时）。

## 增量重跑与稳定身份设计

- **稳定字段标识**：首次导入为每列生成 `fld_xxxxxxxx`，字段注册表独立于 CSV 表头。列重命名、
  列顺序调整或类型迁移都通过映射把列重新绑定到同一 `fld_…`；规则 ID 也按
  `rule_<kind>_<fieldID>` 稳定派生（内置跨字段规则为 `rule_missing`、`rule_duplicate`）。
- **稳定问题键**：`iss_<sha256(datasetID|ruleID|fieldID|rowID|discriminator)[:12]>`。
  `rowID` 为数据行位次 `r000001…`（同序重新导入保持不变），键中**不含 CSV 列名/列序号**，
  因此改名/迁移后同一问题仍是同一键；合并结果时按键保留 `ignored.reason/actor/at`。
- **规则指纹**（每次执行后存入 `runStates[ruleID]`）：
  - `ruleVersion` + 配置/绑定字段集合哈希；
  - `typeSig`：仅格式/离群规则包含所绑定字段的类型（缺失/重复只读原始字符串，类型迁移不影响它们）；
  - `bindSig`：`字段ID@列序号`（位置绑定，刻意不含列显示名，故纯改名不失效）；
  - `dataSig`：规则实际读取列的全部单元格内容哈希。
- **脏判定优先级**：强制全量 > 新规则 > 规则版本变化（`rule_version`）> 配置变化 >
  字段类型迁移（`type_changed`）> 映射/列位置变化（`mapping_changed`）> 数据内容变化
  （`data_changed`）> 指纹一致（`unchanged`，复用缓存问题）。
  只有脏规则执行检查；干净规则的问题保留，并刷新列名等展示快照。新结果按键合并，消失的键标记
  `resolved`（忽略记录与审计仍在）。每次运行返回 `RunRecord`（每规则 ran/reused/skipped/error
  与原因、耗时、计数），前端与审计均可见。

## 存储文件

```
data/
  state.json     # State：数据集、修订行、字段注册表、映射、规则、问题（含忽略信息）、
                 # 每规则指纹、运行历史、审计事件、Mock 调用（原子写 temp+rename）
  audit.jsonl    # 审计事件的 append-only 镜像（每行一个 JSON，带全局 seq）
```

删除 `data/` 或调用 `POST /api/admin/reset` 后重启/重置会重新播种示例。

## 主要 HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` `/api/mock/info` | 健康检查 / 本地模型信息 |
| GET | `/api/datasets` | 数据集列表与计数 |
| POST | `/api/datasets` | 导入（JSON `{name,csv}` 或 multipart `file`），自动建字段/规则并首跑 |
| GET | `/api/datasets/{id}` | 工作台完整视图（字段/映射/规则/运行状态/计划/计数/预览） |
| POST | `/api/datasets/{id}/reimport` | 上传新 CSV 修订版并自动匹配稳定字段 |
| PUT | `/api/datasets/{id}/mapping` | 提交列绑定、新建字段、类型迁移，随后增量运行 |
| PUT | `/api/datasets/{id}/fields/{fieldId}` | 改规范名/类型 |
| GET/POST | `/api/datasets/{id}/rules` | 规则列表 / 新建规则 |
| PUT/DELETE | `/api/datasets/{id}/rules/{ruleId}` | 编辑（升版本）/启停 / 删除自定义规则 |
| POST | `/api/datasets/{id}/run` | 增量或 `{force:true}` 全量运行 |
| GET | `/api/datasets/{id}/run-plan` |  dry-run 每规则重跑/复用判定 |
| GET | `/api/datasets/{id}/issues` | 问题分页与 `kind/state/q` 筛选 |
| POST | `/api/datasets/{id}/issues/{key}/ignore` `/unignore` | 忽略（必填理由）/ 取消 |
| POST | `/api/datasets/{id}/issues/ignore-bulk` | 批量忽略 |
| GET | `/api/datasets/{id}/export?format=csv\|json&scope=current\|all` | 导出下载（记审计） |
| GET | `/api/datasets/{id}/audit` `/api/model-calls` | 审计日志 / Mock 调用记录 |
| POST | `/api/mock/insight` `/api/mock/summary` | 本地 Mock 问题解读 / 质检摘要 |
| POST | `/api/admin/reset` | 重置为内置示例 |

## 目录结构

```
main.go                  # 入口：flag/env、store、种子、HTTP 服务与优雅关闭
go.mod                   # module csvquality，go 1.24，无依赖
internal/model           # 领域类型（Dataset/Field/Mapping/Rule/Issue/Run/Audit…）
internal/csvx            # CSV 解析（BOM/分隔符嗅探/物理行号）、类型推断、格式校验
internal/quality         # 四类检查器、增量引擎/指纹/合并、忽略动作、规则工厂
internal/report          # CSV/JSON 导出
internal/mock            # 确定性本地 Mock 模型
internal/store           # JSON 文件持久化 + audit.jsonl 追加镜像
internal/seed            # 内置示例工作区（含预置忽略与审计）
internal/api             # 路由、handler、中间件、HTTP 端到端测试
web/                     # index.html / styles.css / app.js（原生前端）+ sample.csv（go:embed）
```

## 测试

- `internal/quality/engine_test.go`：四类检出、二次运行全复用、版本升级仅重跑一条且保留忽略、
  类型迁移仅重跑类型相关规则、改名重导入复用稳定字段与忽略理由、强制全量。
- `internal/api/api_test.go`：健康/嵌入式静态资源、筛选/忽略/审计/导出、规则版本增量、
  类型迁移+改名重导入保留忽略、Mock 调用留痕、JSON 导入与参数校验、`audit.jsonl` 落盘。

```bash
go test ./...
```

Repository initialized for 20261202.

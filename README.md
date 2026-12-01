# 专注复盘（Personal Focus Review）

一个围绕「记录专注 → 系统总结 → 编辑结论 → 保存周复盘 → 跨周合并对比」流程的个人专注复盘页面。

严格限定：**Go 1.24 标准库**（无任何第三方依赖）、**JSON 文件**持久化、**无框架的原生 HTML/JavaScript/CSS** 页面；分析能力由**本地确定性 mock 模型**（归一化词典 + 规则评分 + 模板叙事）提供，不调用任何网络模型。

## 使用流程

1. 在「记录与复盘」页填写日期、任务（按版本选择，或新建任务并填版本号）、计划专注分钟、实际专注分钟，以及一条或多条中断原因（可点选常用原因、可填次数）。
2. 提交后后端保存**原始记录**并返回 mock 分析：时间偏差与达成率环形图、评分、常见干扰条形图（同义写法已归一）、下一次调整建议、模型结论草稿。
3. 右侧「周复盘结论」自动填入该周草稿（若该周已保存过则载入已编辑结论）；用户可修改结论、调整建议（每行一条）和标题。
4. 点击「保存为周复盘」写入 JSON。旧规则下保存的历史周复盘在列表和跨周报告中带 `不可直接比较` 标记。
5. 在「跨周合并对比」勾选若干周并生成报告：
   - **合并重复中断原因**：`手机通知 / 微信消息 / 手机震动 / 手机推送` 等归一到同一类别，所有原始写法作为别名保留；
   - **保留原始记录**：每条 session 的 `rawReason` 原样存储，报告末尾可展开原始记录表；
   - **按任务版本对齐**：同一任务的 `v1 / v2 / v3` 分组并列，给出达成率、人均中断、评分与趋势；
   - **比较调整效果**：把上周复盘里的调整动作通过关键词关联到下一周期对应干扰的次数变化，给出改善 / 反复 / 持平 / 待验证；
   - **评分规则变化**：规则 `v1`（严格扣分）→ `v2`（容忍缓冲，2026-11-23 生效），`2026-W47` 种子复盘按 v1 评分，在所有对比视图中标记为不可直接比较；时长、中断次数等原始指标仍可对比。

## 快速开始

```bash
go run ./cmd/focusreview
# 默认监听 :8080，数据文件 data/store.json（首次运行自动写入内置三周示例数据）
```

打开 `http://localhost:8080` 即可使用。若 8080 被占用：

```bash
go run ./cmd/focusreview -addr 127.0.0.1:18099 -data /tmp/focus.json
# 或环境变量 FOCUS_ADDR / PORT、FOCUS_DATA
```

常用参数：

- `-addr`：监听地址（也读 `FOCUS_ADDR`、`PORT`）
- `-data`：JSON 数据文件路径（默认 `data/store.json`，也读 `FOCUS_DATA`）
- `-reset`：启动时用示例数据覆盖数据文件（或设 `FOCUS_RESET=1`）
- `-seed-only`：只生成示例数据文件后退出

## 测试与冒烟

```bash
go test ./...          # 规则评分、原因归一、跨周合并、存储往返、HTTP 全流程
go vet ./...
bash scripts/smoke.sh  # 构建 + 临时数据 + 随机空闲端口 + curl 全流程断言
```

## 目录结构

```
cmd/focusreview/main.go        # 入口：flag、JSON 存储、HTTP 服务、优雅关闭
internal/domain/types.go       # 核心数据结构（记录/分析/周复盘/StoreData）
internal/scoring/rules.go      # 版本化评分规则 v1/v2 与可比性判定
internal/analyze/              # 本地 mock 模型：原因词典归一、偏差、建议、叙事
internal/store/store.go       # JSON 文件存储：RWMutex + 临时文件原子替换
internal/weekly/weekly.go     # ISO 周计算、周聚合、周复盘草稿
internal/merge/merge.go        # 跨周合并：原因去重、任务版本对齐、调整效果
internal/seed/seed.go          # 三周示例数据（含同义原因、任务版本、规则切换）
internal/httpapi/              # net/http 路由与 JSON handler
web/                           # index.html / styles.css / app.js（go:embed 内嵌）
scripts/smoke.sh               # 端到端冒烟脚本
data/store.json                # 首次运行/seed-only 生成的示例数据
```

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 当前规则、规则历史、周概览（含可比性）、任务版本、原因词典 |
| `GET` | `/api/rules` | 评分规则版本与公式 |
| `POST` | `/api/analyze` | 无状态 mock 分析（不落库） |
| `GET` | `/api/sessions?week=2026-W49` | 原始专注记录 |
| `POST` | `/api/sessions` | 新建记录并返回分析与该周编辑器数据 |
| `DELETE` | `/api/sessions/{id}` | 删除记录 |
| `GET` | `/api/weekly` | 全部已保存周复盘（带 `comparable` 标记） |
| `GET` | `/api/weekly/{weekId}` | 某周指标、当前规则草稿、已保存复盘、原始记录 |
| `PUT` | `/api/weekly/{weekId}` | 保存/更新用户编辑后的周复盘 |
| `POST` | `/api/cross-week/report` | 跨周合并报告（body `{"weekIds":[...]}`，空=全部） |
| `POST` | `/api/admin/reset` | 重置为内置示例数据 |

## 数据与规则说明

- 数据文件为单个 JSON 文档：`{ "sessions": [...], "reviews": [...], "seq": N }`；写入采用 `*.tmp` + `rename` 原子替换。
- 每条中断同时保存 `rawReason`（用户原文，永不改写）与归一后的 `reasonKey/label`（合并视图）。
- 评分规则不可变且带版本：周复盘保存时盖当前规则版本；读取/合并时若与当前版本不同，输出 `comparable:false` 与中文原因。用户主动编辑并重新保存旧周后，该复盘按当前规则重新计算并转为可比，原始专注记录不受影响。
- 内置示例覆盖 `2026-W47`（规则 v1，4 条记录 + 已保存复盘）、`2026-W48`（规则 v2，4 条 + 已保存复盘）、`2026-W49`（当前周，3 条记录，待用户在页面上保存复盘）。

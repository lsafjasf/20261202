# 预测假设检查工具

提交预测表和假设说明后，自动标出**缺失、互相冲突或明显偏离历史**的假设，
给出修正建议并保存检查报告；用户可修正后重新检查。

- 服务端：Go 1.24 标准库（`net/http`、`encoding/json`），无第三方依赖
- 状态存储：JSON 文件（原子写入），默认位于 `data/`
- 页面：原生 HTML / JavaScript / CSS，无构建步骤
- 模型：本地 mock，指标目录、历史数据、冲突规则与重算公式均内置
- 依赖图：上游变化沿图向下游传播失效；**人工锁定的假设不会被重算覆盖**，
  锁定期间挂起重算，解锁后下一次检查自动补算

## 启动

```bash
go run ./cmd/hypocheck
# 可选参数
go run ./cmd/hypocheck -addr :8080 -data data -web web
# 也支持环境变量 HYPOCHECK_ADDR / HYPOCHECK_DATA / HYPOCHECK_WEB
```

打开 http://localhost:8080 即可使用。首次启动会在数据目录写入演示状态。

## 页面操作

1. 在「假设说明」填写口径与依据，在表格中直接编辑假设值、备注，可锁定/解锁、增删行，或导入 CSV。
2. 点击「提交并检查」，右侧展示问题卡片（缺失/冲突/偏离历史/失效）与修正建议，并渲染 SVG 依赖图。
3. 按建议修正后点击「重新检查」；每次检查都会生成一份报告，可在底部历史中回看。

CSV 列格式：`key,指标,单位,值,备注,上游`（多个上游用 `|` 分隔）。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 当前假设表、说明与报告摘要 |
| POST | `/api/state` | 整体保存假设表与说明 |
| POST | `/api/checks` | 保存（可选请求体）并执行检查，返回报告 |
| GET | `/api/reports` | 报告摘要列表 |
| GET | `/api/reports/{id}` | 读取单份完整报告 |
| PATCH | `/api/hypotheses/{key}` | 局部更新一条假设 |
| POST | `/api/hypotheses` | 新增假设 |
| POST | `/api/hypotheses/{key}/lock`、`/unlock` | 人工锁定 / 解锁 |
| GET | `/api/catalog` | mock 模型指标目录（含历史值、依赖、是否可重算） |

## 存储布局

```
data/
├── state.json            # 假设表、说明、报告摘要（tmp + rename 原子写入）
└── reports/
    └── rpt-*.json        # 每次检查的完整报告
```

## 代码结构

```
cmd/hypocheck/      程序入口
internal/model/     数据类型、mock 指标目录、冲突规则、演示种子
internal/check/     检查引擎：拓扑重算、失效传播、四类检查
internal/store/     JSON 文件持久化
internal/api/       HTTP 路由与处理器
web/                原生前端页面
```

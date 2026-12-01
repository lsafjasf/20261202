# 团队技能差距分析

从「岗位要求 + 成员技能」导入走到缺口分析、培训建议与报告保存的全栈示例。

- 服务端：Go 1.24，仅使用标准库（`net/http`、`encoding/json`）
- 页面：原生 HTML / CSS / JavaScript，无框架、无构建步骤
- 持久化：所有数据写入 `data/state.json`（临时文件 + 原子 rename）
- 模型：本地规则 mock（`local-mock-trainer-1`），不访问外部服务

## 运行

```bash
go run . -addr :8080
# 浏览器打开 http://localhost:8080
```

可选参数：`-addr` 监听地址、`-data` JSON 数据目录、`-web` 静态页面目录。

## 页面流程

1. **导入**：粘贴 JSON 或选择文件（结构见 `web/sample-data.json`），也可一键载入内置 mock 数据
2. **调整范围**：负责人按岗位 / 部门过滤，随时重算缺口
3. **缺口结果**：每项技能归入三类——覆盖充分、人数不足、完全缺失
4. **培训建议**：mock 模型按缺口等级给出方式、优先级、参训成员与文字依据
5. **保存报告**：报告内嵌完整数据快照、版本变更映射与培训依据
6. **历史**：查看历次导入的版本映射，并可回看任意历史报告的原始依据

## 版本与依据规则

- 每次导入生成递增版本，并与上一版本做 diff，形成变更映射：
  岗位技能新增/移除、要求等级与人数变化、成员技能新增/移除与等级变化
- 导入后立即基于新版本重算缺口；范围调整只影响当前分析，不改写历史数据
- 报告保存时固化当时的岗位要求、成员技能、范围、缺口结果、建议依据与变更映射；
  后续重新导入不会改变历史报告中的培训依据

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/sample` | 内置示例数据 |
| GET | `/api/state` | 版本元数据与报告列表 |
| GET | `/api/current` | 当前版本完整数据 |
| GET | `/api/versions/{v}` | 指定历史版本数据 |
| POST | `/api/import` | 导入数据，生成版本并自动重算 |
| POST | `/api/analyze` | 按版本与范围重算缺口 |
| POST | `/api/reports` | 保存报告（含快照与依据） |
| GET | `/api/reports` | 报告列表 |
| GET | `/api/reports/{id}` | 报告详情（含原始快照） |

## 代码结构

```
main.go                    程序入口与路由装配
internal/types/            领域模型与缺口状态常量
internal/store/            JSON 持久化、原子写、版本 diff
internal/analysis/         范围过滤与三类缺口计算
internal/mockmodel/        本地培训建议规则模型
internal/api/              HTTP 处理器、参数校验、内置示例数据
web/                       原生前端页面与示例 JSON
data/state.json            运行后生成的数据文件
```

## 测试

```bash
go test ./...
```

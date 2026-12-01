# 20261202

# 用户群组对比页面

原生 HTML/JavaScript 前端 + Go 1.24 标准库后端的单服务应用。分析师选择两个群组和时间区间后，
页面展示规模、留存、转化三类指标差异，并由本地 mock 模型生成简短中文解释；支持切换聚焦指标、
手动标记不可比、保存对比、数据回填与定义变更后的状态重估，以及带留痕的重算。

## 运行

```bash
go run . -addr :8080 -data data
# 浏览器打开 http://localhost:8080
```

首次启动会在 `-data` 目录生成 `state.json` 并写入三个演示群组（北京、上海、付费渠道）各 30 天数据。
所有状态都保存在这一个 JSON 文件中，写入采用临时文件 + 原子替换。

## 目录结构

- `main.go`：入口，`go:embed` 托管 `web/` 静态资源，按路径前缀分发 API 与页面。
- `internal/model`：群组、指标、快照、对比、重算历史等数据结构。
- `internal/store`：JSON 持久化、读写锁、口径哈希与种子数据。
- `internal/engine`：时间窗聚合、差异计算、漂移检测、状态判定与重算留痕。
- `internal/mockai`：本地确定性 mock 模型，无网络调用，同输入同输出。
- `internal/api`：HTTP 处理器（仅用标准库 `net/http` 的 `ServeMux`）。
- `web/`：原生 `index.html`、`styles.css`、`app.js`，无框架与第三方依赖。

## 状态语义

- `current`：群组定义、数据版本、时间窗均与保存时一致，可直接使用。
- `stale`：群组定义或底层数据发生回填，历史数值不可直接使用，需重算。
- `incomparable`：分组口径/条件变化、时间窗被调整、跨口径对比或分析员手动标记。

关键规则：

- 群组条件或口径变化会升级 `version` 并改变 `criteriaHash`，引用它的历史对比立即重估。
- 数据回填推进全局 `dataVersion`，历史对比标记为 `stale` 并附漂移说明。
- 重算始终把旧时间窗、旧口径、旧差异数值和旧解释写入 `history`，再写入新结果。
- 时间窗调整会置持久标记 `windowIncomparable`，只有分析员在页面上显式“确认窗口变化”才清除。
- 手动不可比标记优先级最高，可附原因，也可随时取消。

## 主要接口

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/groups` / `POST /api/groups` / `PUT /api/groups/{id}` | 群组查询、新建、编辑定义 |
| `GET /api/metrics?groupId=&start=&end=` | 单群组时间窗聚合与明细 |
| `POST /api/metrics/backfill` | 模拟数据回填，推进数据版本并重估历史对比 |
| `POST /api/compare` | 试算两群组差异与 mock 解释，不落盘 |
| `POST /api/comparisons` | 保存对比结果（含双侧快照） |
| `GET /api/comparisons` / `GET /api/comparisons/{id}` | 历史列表与详情（含重算历史） |
| `POST /api/comparisons/{id}/recompute` | 按当前数据或新时间窗重算，旧口径留痕 |
| `POST /api/comparisons/{id}/mark` | 手动标记/取消不可比，或确认窗口变化 |
| `DELETE /api/comparisons/{id}` | 删除对比记录 |

## 测试

```bash
go test ./...
```

引擎测试覆盖：窗口聚合与差异方向、回填后 `stale` 与重算恢复、时间窗变化的持久不可比、
口径定义变更不可比及手动标记优先级。

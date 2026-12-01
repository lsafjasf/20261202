# 20261202

Repository initialized for 20261202.

## 周度经营指标摘要

Go 1.24 标准库服务端 + 原生 HTML/JavaScript 页面 + JSON 文件存储，模型为本地 mock。

### 运行

```sh
go run . -addr :8080
# 打开 http://localhost:8080
```

### 功能

- 选择本周 / 上周后生成摘要，按上升、下降、持平分组，变化最大项高亮并给出原因候选
- 顶部显示周期、数据版本与口径版本；摘要可逐段编辑并保存
- 重算失败时保留上一版结论并提示当前数据版本
- 指标口径或数据版本变化时，摘要与对应段落标记过期
- 重算只更新受影响（口径或数据快照变化）的段落，其余保留旧分析结论；人工编辑过的内容不被覆盖

### API

- `GET /api/weeks` 可选周次与版本信息
- `GET /api/summary` 当前摘要（实时刷新过期标记）
- `POST /api/summary/generate` `{thisWeek, lastWeek}` 全量生成
- `POST /api/summary/recompute` 只重算受影响段落
- `PUT /api/summary` 保存编辑
- `POST /api/admin/bump?kind=spec&metric=<id>` / `?kind=data` 演示用：模拟口径 / 数据版本变化

### 目录

- `main.go` 路由与 HTTP 处理；`summary.go` 生成 / 重算 / 过期逻辑；`mockmodel.go` 本地 mock 模型；`store.go` JSON 存储
- `static/` 前端页面；`data/` 指标口径、周度数据快照与摘要存储

# 盲评台

模型回答偏好评测页：同一输入的两份匿名响应并列展示，评测者分别判断事实、引用、完整性和表达，再提交总体偏好与理由。模型来源在任务 API 和页面中均被隐藏。

## 运行

需要 Go 1.24 或更高版本，无第三方依赖。

```bash
go run .
```

打开 `http://localhost:8088`。默认读取 `data/mock.json`，评测记录写入 `data/evaluations.json`。

可用参数：

```bash
go run . \
  -addr :8088 \
  -data data/mock.json \
  -store data/evaluations.json \
  -min-samples 12 \
  -min-model-decisions 3 \
  -min-dimension-votes 8
```

## 评测规则

- 响应只显示为 A/B，任务接口不包含模型 ID、模型名称或供应商。
- 事实、引用、完整性、表达分别判断，可选 A、B、平局或拿不准。
- 提交后返回文字理由、结构化理由、四项判断和一致性检查。
- 同一评测者 + 同一输入 + 同一响应组合构成版本序列。重复评测会生成新版本并保留旧版本，汇总只取最新版本。
- 使用相同 `request_id` 的网络重试会被幂等去重，不新增版本。
- 有效去重样本少于阈值时不生成 leader、排名或胜负结论，只保留原始观察计数。

## API

- `GET /api/tasks/next?evaluator_id=...&exclude=...`：取得下一组匿名任务。
- `POST /api/evaluations`：提交四项判断、总体偏好与理由。
- `GET /api/summary`：读取按系列去重后的汇总。
- `GET /api/health`：健康检查。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖版本保留与汇总去重、一致性检查、任务载荷防泄漏、样本不足不产生胜负结论，以及达到阈值后的 leader 计算。

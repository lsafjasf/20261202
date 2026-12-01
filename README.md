# 20261202

Repository initialized for 20261202.

## 行动项排期服务

Go 1.24 标准库实现的行动项排期页面：状态持久化到 JSON，前端为零框架原生 HTML/CSS/JS，
模型调用由本地规则 mock 完成，无任何外部依赖。

### 运行

```bash
go run . -addr :8080 -state data/state.json
```

打开 `http://localhost:8080`，在导入框中每行输入一条行动项，例如：

```text
接口设计 2 小时，截止 2026-12-15
联调支付链路，依赖 #1，90 分钟
等待第三方回执，阻塞，30 分钟
上线准备 1 小时，依赖 #2
```

mock 模型支持解析时长（小时/分钟）、截止日期、`#行号` 依赖与「阻塞」标记。

### 排期规则

- 导入后按截止时间与每日容量给出建议日期，页面按天展示任务卡片与每日负载条。
- 拖动卡片调整日期、修改时长、标记阻塞、人工锁定均触发全量重排。
- 重排同时满足依赖先后顺序、个人每日容量与锁定时段；锁定项固定不动。
- 无法满足时任务进入「未排入计划」，并在冲突面板给出原因与完整冲突链，不做静默延期。

### 主要接口

- `GET /api/state`：状态与最新排期（含负载、冲突链）
- `POST /api/import`：导入自然语言行动项
- `PATCH /api/tasks/{id}`：改日期/时长/阻塞/锁定/标题/截止时间
- `PUT /api/settings`：起始日、每日容量等排期参数
- `POST /api/replan`、`POST /api/reset`：重排与清空

### 目录结构

```text
main.go                     入口与装配
internal/mockmodel/         本地 mock 模型（自然语言解析）
internal/scheduler/         排期引擎与冲突链
internal/store/             JSON 原子持久化
internal/server/            HTTP 接口
web/                        原生前端（无框架）
```

### 测试

```bash
go test ./...
```

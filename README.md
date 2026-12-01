# 20261202

Repository initialized for 20261202.

## 项目风险看板

从任务更新和会议摘要中识别延期、依赖、资源风险,给出证据、等级与建议动作;
项目经理可筛选风险列表,并确认、忽略或指派负责人。

### 运行

```bash
go run .
# 打开 http://localhost:8080
```

### 结构

- `main.go` — HTTP 服务与路由(Go 1.24 标准库)
- `store.go` — 风险数据模型与 JSON 文件存储(`data/risks.json`)
- `model.go` — 本地 mock 模型,规则式风险识别
- `static/` — 原生 HTML/JavaScript 页面

### 接口

- `GET /api/risks?category=&level=&status=&conflict=&stale=` 风险列表(支持筛选)
- `POST /api/ingest` 导入任务更新/会议摘要,body: `{"kind","ref","text","at?"}`
- `POST /api/risks/{id}/confirm|ignore|reopen` 确认 / 忽略 / 重新打开
- `POST /api/risks/{id}/assign` 指派负责人,body: `{"owner"}`;负责人变化会触发重新确认

### 行为说明

- 风险信号相互冲突时,各来源的等级与证据并列保留,风险等级取最高。
- 证据超过 7 天标记为过期,仍并列保留并展示来源。
- 负责人变更后风险回到待确认状态,需项目经理重新确认。

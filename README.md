# 20261202

Repository initialized for 20261202.

## 会议未决问题追踪

导入会议记录后自动提取未回答问题、负责人和原文依据，生成待办事项；
支持答复、关闭、重新打开与恢复；同一问题跨会议自动合并，已关闭问题
再次出现时恢复原链条，所有提出 / 答复 / 关闭记录完整保留。

### 运行

```sh
go run .
# 打开 http://localhost:8080
```

- 后端：Go 1.24 标准库（`net/http`），状态持久化在 `data/store.json`
- 前端：原生 HTML/JavaScript（`static/`）
- 问题提取：本地 mock 模型（`extractor.go`），按疑问词 / 问号识别问题，
  按 `@姓名`、`负责人：姓名`、`由某负责` 识别负责人

### API

- `GET  /api/questions` 列出全部问题及历史
- `POST /api/meetings/import` 导入会议记录 `{title, content}`
- `POST /api/questions/{id}/answer` 提交答复 `{answer}`
- `POST /api/questions/{id}/close` 标记关闭
- `POST /api/questions/{id}/reopen` 重新打开
- `POST /api/questions/{id}/restore` 恢复（保留历史链条）

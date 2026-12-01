# 20261202

邮件收件箱优先级排序系统。后端 Go 1.24 标准库，前端原生 HTML/JavaScript，
数据存 JSON（`data.json`），优先级模型为本地 mock（`mock.go`）。

## 运行

```sh
go run .          # 默认 :8080
PORT=9000 go run .
```

打开 http://localhost:8080 。首次启动自动写入示例数据。

## 功能

- 系统按截止时间、发件人、内容待办关键词给出高/中/低优先级及理由
- 用户可手动覆盖优先级（附理由）、按关键词搜索；排序结果持久化，刷新保留
- 新邮件到达通过 SSE 即时刷新排序，人工覆盖标记保留
- 同一线程新邮件增量重排，只重算该线程，人工覆盖不被覆盖
- 同一线程跨账号重复上报按 Message-ID / 规范化主题去重合并，来源账号保留
- 优先级变化历史记录来源邮件、来源账号与人工覆盖理由

## API

- `GET  /api/threads?q=` 列表（按有效优先级排序，支持搜索）
- `POST /api/ingest` 新邮件入箱（去重/合并/增量重排）
- `PUT  /api/threads/{id}/override` 人工覆盖 `{priority, reason}`
- `DELETE /api/threads/{id}/override` 恢复自动
- `GET  /api/events` SSE 刷新推送

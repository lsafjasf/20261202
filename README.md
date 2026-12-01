# 20261202

Repository initialized for 20261202.

## 邮件长线程摘要工具

仅使用 Go 标准库 + JSON 文件 + 原生 HTML/JavaScript，摘要模型为本地确定性 mock。

### 运行

```sh
go run . -addr 127.0.0.1:8080 -data data
```

打开 http://127.0.0.1:8080 ，选择线程后点击「生成 / 刷新」。

### 功能

- 生成「背景 / 当前结论 / 待回复事项 / 信息缺口」四段摘要，每句带来源定位（邮件 ID + 句序号），点击即可回查原文。
- 摘要可编辑、保存、复制到剪贴板。
- 每段可锁定；新回复到达（「模拟新回复」按钮或 `POST /api/threads/{id}/messages`）后只重新生成未锁定部分。
- 乱序到达、同一邮件多副本、附件重名、附件缺失都会在「信息缺口」中标注，并保留各自定位。

### API

- `GET /api/threads` / `GET /api/threads/{id}`
- `POST /api/threads/{id}/summary` 生成（保留锁定段）
- `GET / PUT /api/threads/{id}/summary` 读取 / 保存编辑
- `POST /api/threads/{id}/summary/lock` 锁定或解锁某段
- `POST /api/threads/{id}/messages` 模拟新回复到达

### 测试

```sh
go test ./...
```

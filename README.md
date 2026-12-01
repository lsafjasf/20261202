# 多语言内容术语统一工具

导入原文、译稿和术语表后，自动标出译稿中未采用指定译法的位置并给出建议；
译者可逐条应用替换、手动编辑译文、查看修改历史，或维护术语表。
术语存在一对多译法时，由本地 mock 模型按上下文关键词消歧；
术语表支持多版本，切换版本后自动重新分析并标记受影响段落。

## 运行

```sh
go run .
```

打开 http://localhost:8080 。首次启动会写入演示术语表（含 Apple / server / cloud
等一对多译法）。数据持久化在 `data/store.json`。

## 技术栈

- Go 1.24 标准库（`net/http` + `encoding/json`，无第三方依赖）
- JSON 文件存储
- 原生 HTML / JavaScript 前端（`static/`）
- 本地 mock 模型（`mockmodel.go`）负责一对多译法的上下文消歧

## 主要接口

- `POST /api/projects` 导入原文/译稿并分析
- `POST /api/projects/{id}/apply/{issueId}` 应用单条术语建议
- `PUT /api/projects/{id}/segments/{segId}` 手动编辑译文（自动重新分析）
- `POST /api/projects/{id}/version` 切换术语表版本（标记受影响段落）
- `GET /api/projects/{id}/history` 修改历史
- `POST /api/glossaries/{id}/versions` 术语表另存为新版本

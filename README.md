# FactDesk · 新闻稿事实核对

面向编辑部发布前流程的本地事实核对工作台。提交新闻稿后，系统用本地 Mock 模型抽取公司、产品、时间、数字与引用，保留原文段落和字符位置；编辑可以逐条确认、补充或更新来源，冲突与确认失效会自动重算并写入审计历史。

## 运行

```bash
go run .
```

打开 <http://localhost:8080>。项目仅使用 Go 1.24 标准库、JSON 文件与原生 HTML/CSS/JavaScript，不需要安装前端依赖或外部服务。

```bash
go test ./...
```

可配置环境变量：

- `ADDR`：监听地址，默认 `:8080`
- `DATA_FILE`：JSON 数据文件，默认 `data/releases.json`

仓库自带一篇演示稿，展示了已核验、未核验冲突和已失效三类状态。新提交的稿件会立即追加到同一 JSON 文件。

## 核对规则

- 本地 `local-mock-v1` 使用确定性规则识别五类事实，并返回 Unicode 字符区间、段落、行号与上下文。
- 来源按主张归一化后合并为证据组；同一主张的多个来源会合并计数。
- 来源主张不一致时标记 `conflict`，风险等级根据冲突组数、来源类型和事实类型重新计算。
- 编辑确认后记录确认人、确认时间与备注。确认后任何来源新增、更新或删除都会使原确认进入 `invalidated`，但原确认信息与完整历史仍保留。
- 冲突解除后不会自动恢复确认，必须由编辑重新确认。
- 来源每次修改都会递增版本，并保留上一版主张、引用与更新时间。

## API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/releases` | 稿件列表与统计 |
| `POST` | `/api/releases` | 提交新闻稿并抽取事实 |
| `GET` | `/api/releases/{id}` | 稿件、事实、证据与历史 |
| `POST` | `/api/releases/{id}/facts/{factID}/confirm` | 确认事实 |
| `POST` | `/api/releases/{id}/facts/{factID}/sources` | 补充来源 |
| `PUT` | `/api/releases/{id}/facts/{factID}/sources/{sourceID}` | 更新来源引用 |
| `DELETE` | `/api/releases/{id}/facts/{factID}/sources/{sourceID}` | 移除来源 |
| `GET` | `/api/health` | 本地服务与模型状态 |

提交示例：

```bash
curl -X POST http://localhost:8080/api/releases \
  -H 'Content-Type: application/json' \
  -d '{"title":"新品发布","editor":"林知夏","body":"星澜科技于2026年12月2日发布星澜 X1 智能眼镜，售价2499元。"}'
```

确认时若仍存在多组冲突证据，接口返回 `409 Conflict`。所有写操作都会原子替换 JSON 文件，避免进程中断留下半写入文件。

## 目录

- `main.go`：服务启动与静态资源嵌入
- `internal/factcheck/model.go`：本地 Mock 抽取模型
- `internal/factcheck/store.go`：JSON 持久化、证据合并、冲突与确认状态机
- `internal/factcheck/http.go`：标准库 HTTP API
- `web/`：原生单页界面
- `data/releases.json`：稿件与审计数据

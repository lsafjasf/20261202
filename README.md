# 搜索主题简报生成器

输入关键词和目标读者，系统基于本地 mock 模型生成标题方向、内容问题和内部资料建议，并完整保留资料来源。编辑可把任意建议添加为待写任务，任务合并后简报建议会自动重算。

技术约束：仅使用 Go 1.24 标准库与原生 HTML/JavaScript，数据以 JSON 文件保存，模型为本地 mock，无任何外部依赖。

## 运行

```bash
go run .
# 打开 http://localhost:8080
```

可选环境变量：

- `ADDR`：监听地址，默认 `:8080`
- `DATA_DIR`：JSON 数据目录，默认 `./data`，首次启动自动写入种子资料并生成 `data.json`

## 核心规则

- 生成简报：产出标题方向、内容问题、资料建议三类内容，每条建议保留资料来源（含版本快照）。
- 归档/撤回排除：资料被归档或撤回后，任何重算都不会再引用该来源。
- 版本变化标记过期：资料发布新版本时，引用旧版本的建议被标记为“已过期”并记录原因，不直接改写建议内容。
- 版本切换触发重算：切换资料版本时，引用该资料的简报自动重算，刷新来源版本并清除过期标记。
- 任务合并触发重算：待写任务被合并时，所属简报自动重算，并排除已撤回或归档的来源。
- 历史可追溯：每次重算把上一代建议快照存入简报历史，并追加事件记录。

## API

- `GET/POST /api/briefings`，`GET /api/briefings/{id}`，`POST /api/briefings/{id}/recompute`
- `POST /api/briefings/{id}/tasks`
- `GET/POST /api/materials`
- `POST /api/materials/{id}/versions`（发布新版本，标记过期）
- `POST /api/materials/{id}/switch`（切换版本并触发重算）
- `POST /api/materials/{id}/status`（`active` / `archived` / `withdrawn`）
- `GET /api/tasks`，`POST /api/tasks/{id}/merge`

## 测试

```bash
go test ./...
```

## 目录结构

- `main.go`：HTTP 入口与静态资源托管
- `internal/model`：领域模型
- `internal/store`：JSON 持久化（互斥锁 + 临时文件原子替换）
- `internal/mockmodel`：本地 mock 生成模型
- `internal/service`：业务规则与重算逻辑
- `internal/httpapi`：HTTP 路由与请求处理
- `web`：原生 HTML/CSS/JavaScript 单页界面

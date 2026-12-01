# 绩效评价草稿生成器

管理者选择目标、成果和反馈记录后，由本地 mock 模型生成评价草稿，
并标出缺少证据的判断；管理者可修改、删除、补充实例并保存历史版本。

## 技术栈

- 服务端：Go 1.24 标准库（`net/http`，无第三方依赖）
- 数据：JSON 文件（`data/data.json`，首次启动自动写入种子数据）
- 页面：原生 HTML/JavaScript（`static/`）
- 模型：本地 mock（`mockgen.go`，确定性规则生成）

## 运行

```sh
go run .          # 监听 http://localhost:8080
go test ./...     # 运行单元测试
```

## 功能闭环

- `POST /api/drafts/generate`：按所选目标/成果/反馈生成草稿，
  无证据支撑的判断标记 `unsupported`。
- `POST /api/drafts/{id}/versions`：保存新版本；旧版本全部保留；
  管理者修改评语时，服务端强制保留该语句历史版本中的引用证据（并集去重）。
- `POST /api/drafts/{id}/merge-evidence`：跨版本合并证据，按 `kind+id` 去重，
  并将已被取代或早于考核周期的成果标记为 `stale`（过期），另存为新版本。
- 前端支持：勾选证据生成草稿、编辑/删除判断、补充实例、
  切换查看历史版本、一键合并证据。

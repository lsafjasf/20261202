# 内容审批工作流（Content Approval Workflow）

面向“编辑投稿 → 审阅人审批”的内容审批页面。核心流程可直接操作：编辑提交文章后，审阅人可查看 **AI 摘要、修改清单、问题位置**，并选择 **通过 / 退回 / 要求补充**；每次操作都保留 **审批意见、所基于的版本与审批状态**。退回后正文继续修改时，历史意见通过稳定段落 ID + 引文锚点定位到具体段落，重新提交不丢失任何旧版本。

- 前端：原生 HTML / CSS / JavaScript，**无任何框架与构建步骤**（`web/`）。
- 后端：**Go 1.24 标准库**（`net/http`、`encoding/json`、`embed` 等），零第三方依赖。
- 存储：单个 JSON 文件（`data/store.json`），互斥锁 + 临时文件原子重命名。
- 模型：本地 Mock（`internal/ai`），确定性生成摘要、逐段修改清单与问题位置，不发起网络请求。

## 快速开始

```bash
go run .
# 打开 http://localhost:8080/
```

也可以构建后运行：

```bash
go build -o approvalflow .
./approvalflow                      # 默认 :8080，数据文件 ./data/store.json
./approvalflow -addr :18080 -data /tmp/state.json
# 或用环境变量：ADDR=:18080 DATA_FILE=/tmp/state.json go run .
```

首次启动若数据文件不存在，会自动写入三篇演示文章。页面右上角「重置演示数据」可随时恢复。

## 演示数据

- `art-demo-001`《一刻钟便民生活圈……》：**已退回**。含两条锚定到具体段落的历史意见（第 3 段“买菜难、修鞋难”、第 4 段占位引文），编辑在退回后已修改第 3 段但保留段落 ID 与引文，可直接体验“历史意见定位段落 + 修改后重新提交”。
- `art-demo-002`《社区食堂运营现状调查……》：**待审阅**，已生成 Mock AI 分析（摘要、相对上一版的修改清单、3 个问题位置），适合直接走审批动作与并发冲突演练。
- `art-demo-003`《数字遗产……》：**已通过**，完整保留“提交 → 要求补充（带锚点）→ 修改 → 再提交 → 通过”的 4 个版本与 2 条意见。

## 核心操作路径

1. 左侧选择文章（或「＋ 新建文章」）。右上角切换身份为「编辑」或「审阅人」，姓名会按身份记忆。
2. 编辑：在「编辑正文」模式修改标题与逐段正文（每段有稳定 ID，可增删段落），点「保存草稿」生成 `save` 版本，或点「重新提交审批」生成 `submit` 版本并触发 Mock 分析。
3. 审阅人：在右侧「AI 审阅辅助」查看摘要、修改清单（含新旧文本字符级差异）与问题位置（点击滚动定位段落）；在「审批操作」选择通过 / 退回 / 要求补充，填写意见。
4. 段落锚点：切换到「预览 · 定位」，用鼠标选中正文文字后点「标记问题位置」，填写说明即加入意见清单；提交后锚点随意见持久化。
5. 定位历史意见：审批记录中的 📍 芯片（或正文序号标记）点击后，编辑态会滚动到对应文本框并选中引文，预览态会高亮 `<mark>` 并脉冲段落；若段落已删除，记录仍保留并标注“锚点段落已删除”。
6. 版本与回退：「版本历史 / 回退」展示全部不可变快照（创建/保存/提交/回退、作者、时间、修订号、回退来源），可展开快照或「回退到此版本」——回退会基于旧快照生成**新版本**并回到草稿状态，历史与意见不删除。
7. 并发冲突：两个标签页分别以编辑/审阅身份操作同一篇文章，后提交者收到 `409`，弹窗按字段展示「基线 / 我的 / 服务器最新」三方取值；正文冲突可逐字段选择后合并保存，审阅冲突可一键加载最新版本并保留已填意见重新提交。

## 并发与字段级冲突

聚合根 `Article` 维护单调递增的 `revision`（每次正文版本或审批记录写入都推进）。所有写请求携带 `baseRevision`；服务端发现过期时返回 `409 Conflict`：

```json
{
  "error": "conflict",
  "conflict": {
    "baseRevision": 3, "currentRevision": 4,
    "baseVersionNo": 3, "currentVersionNo": 4,
    "fields": [
      {"key": "paragraph:q4", "kind": "paragraph", "change": "server",
       "label": "第 4 段", "base": "...", "client": "...", "server": "..."},
      {"key": "reviews", "kind": "reviews", "change": "server",
       "serverReviews": [ {"action": "return", "comment": "..."} ]}
    ],
    "article": { "...": "服务器最新完整状态" }
  }
}
```

`change` 取值：`both`（双方都改，需逐字段选择）、`client`（仅客户端改）、`server`（仅服务器改，合并时自动采用）。审批意见是独立追加的留痕记录，正文合并永远不会覆盖或删除意见。

可运行 `python3 scripts/conflict_demo.py`（先启动服务）复现完整冲突链路；Go 测试 `internal/store/store_test.go` 与 `internal/api/api_test.go` 也覆盖了该场景。

## HTTP 接口

所有接口返回 JSON；写接口请求体均为 JSON，正文段落使用 `{id, text}`（新段落可不带 `id`，由服务端分配）。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/articles` | 文章摘要列表（状态、版本、修订、意见数） |
| `POST` | `/api/articles` | 新建文章（`title`、`paragraphs`、`owner`），生成 v1 |
| `GET` | `/api/articles/{id}` | 文章完整聚合：当前正文、全部版本、审批记录、AI 分析 |
| `PUT` | `/api/articles/{id}` | 保存草稿正文，生成 `save` 版本；携带 `baseRevision` 做乐观锁 |
| `POST` | `/api/articles/{id}/submit` | 提交审批，生成 `submit` 版本并运行 Mock 分析，状态→`submitted` |
| `POST` | `/api/articles/{id}/reviews` | 提交审批：`action=approve/return/supplement`、`comment`、`anchors[]`、`baseRevision` |
| `POST` | `/api/articles/{id}/rollback` | 回退：`targetVersion`、`baseRevision`，基于旧快照生成新 `rollback` 版本 |
| `GET` | `/api/articles/{id}/analysis?version=N` | 读取某版本的 Mock 分析（默认当前版本） |
| `POST` | `/api/reset` | 恢复内置演示数据 |
| `GET` | `/`、`/styles.css`、`/js/*.js` | 内嵌原生前端静态资源 |

状态机：`draft → submitted → approved`；`submitted → returned / supplement_requested`；退回/补充后编辑并重新提交回到 `submitted`。`approved` 正文锁定，需通过版本回退生成新草稿修订。

## 目录结构

```
main.go                  # 入口：标志/环境变量、嵌入 web、HTTP 服务装配
go.mod                   # module contentapproval，go 1.24，无第三方依赖
internal/
  model/model.go         # Article / Version / Review / Anchor / Analysis 等领域模型
  store/
    store.go             # JSON 文件存储、工作流操作、乐观锁
    conflict.go          # 字段级三方差异与冲突载荷计算
    helpers.go           # 原子落盘、深拷贝、ID/段落归一化
    seed.go              # 三篇演示文章与完整版本/锚点数据
    store_test.go        # 工作流、冲突、回退、并发落盘测试
  ai/mock.go             # 本地 Mock 模型：摘要 / 修改清单 / 问题位置规则
  api/server.go          # net/http 路由、JSON 编解码、错误映射、日志/恢复中间件
  api/api_test.go        # HTTP 端到端与静态资源测试
web/
  index.html             # 页面外壳
  styles.css             # 全部样式（无 UI 框架）
  js/util.js             # 转义、时间、字符级 diff 等工具
  js/api.js              # fetch 客户端与 ApiError（携带 409 冲突载荷）
  js/render.js           # 列表/正文编辑/预览/时间线/AI 卡片渲染
  js/modals.js           # 新建、锚点、版本历史、冲突、确认弹窗
  js/app.js              # 状态、事件委托、工作流动作、冲突合并、锚点定位、轮询
scripts/conflict_demo.py# 并发字段冲突可复现演示
```

## 验证

```bash
go test ./...          # 存储层 + HTTP 集成测试（含并发冲突与版本保留）
go vet ./...
gofmt -l .
for f in web/js/*.js; do node --check "$f"; done
```

已用无头 Chromium + Playwright 对页面做过真实交互冒烟：列表/AI 卡片渲染、选中文字添加锚点、双标签页并发触发字段级冲突弹窗、冲突后重载重提、历史锚点选中段落引文、版本快照展开、回退入口与新建文章均通过，浏览器无 JS 运行时错误。

## 说明与假设

- 演示环境不做登录鉴权，右上角「编辑 / 审阅人」是工作流身份切换，姓名保存在 `localStorage`；真实系统可在 `api` 层接入认证与权限。
- 段落以稳定 `id` 作为锚点主键；编辑器在段内修改文字不会改变 ID，因此历史意见可持续定位。段落被删除时锚点保留为“已失效定位”，意见本身不丢失。
- JSON 文件存储适合单机演示与中小数据量；写操作串行化并原子替换，多进程部署时可将 `Store` 替换为数据库实现而不动 API 与前端契约。

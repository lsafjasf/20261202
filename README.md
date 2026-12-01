# 邮件简报编排工具

在同一个页面里完成邮件简报的编排：选择已发布文章后，系统按主题生成栏目顺序、
导语和每篇摘要；编辑可以调整栏目、重新排序、编辑导语，并预览最终标题与目录。

- 页面：原生 HTML / JavaScript / CSS，无框架、无构建步骤、无外部依赖。
- 接口：Go 1.24 标准库 `net/http`（`ServeMux` 方法路由 + `embed` 托管静态页）。
- 内容：单个 JSON 文件持久化，临时文件 + rename 原子写入。
- 模型：本地 mock（`internal/llm`），确定性生成，便于测试与离线运行。

## 运行

```bash
go run ./cmd/newsletter -addr :8080 -data data/newsletter.json
```

首次启动若 JSON 文件不存在，会自动播种 11 篇已发布文章。打开
`http://localhost:8080` 即可使用。

## 目录结构

```
cmd/newsletter/          程序入口
internal/model/          文章、栏目、引用、简报数据模型
internal/store/          JSON 持久化与种子数据
internal/llm/            本地 mock 模型（栏目名/标题/导语/摘要）
internal/service/        业务规则：引用关系、重排、锁定保护、落盘
internal/httpapi/        HTTP 接口与内嵌静态页面（web/）
data/newsletter.json     运行后生成的内容文件
```

## 引用关系与锁定规则

- 文章是只读素材；文章进入栏目会生成一条**引用（Ref）**，同一文章可在多个栏目
  各持一条引用，彼此独立。
- 每次结构变更（栏目重排、栏目内排序、移动/加入/移除引用、改名）后，服务端统一
  重算栏目与篇序，并只重写**未锁定**的生成内容。
- 可分别锁定每条引用的标题与摘要，以及简报总标题与导语；锁定内容在重排和
  “重新生成”时都不会被覆盖，解锁后下一次变更才会恢复模型生成。
- mock 生成结果带有 `第N栏·第M篇` 标记，可直接观察重排后未锁定内容是否按引用
  位置更新。

## HTTP 接口

所有接口返回 JSON，错误响应为 `{"error": "..."}`，状态码：400 参数错误、
404 资源不存在、409 状态冲突（如重复引用、尚未生成简报）。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/articles` | 已发布文章列表 |
| GET | `/api/briefing` | 当前简报（未生成时为 `null`） |
| POST | `/api/briefing/generate` | 按文章 ID 生成简报 |
| POST | `/api/briefing/regenerate` | 重新生成未锁定内容 |
| PUT | `/api/briefing` | 编辑/锁定总标题与导语 |
| PUT | `/api/sections/{id}` | 栏目改名 |
| POST | `/api/sections/reorder` | 按 ID 顺序重排栏目 |
| DELETE | `/api/sections/{id}` | 删除栏目及其引用 |
| POST | `/api/sections/{id}/refs` | 把文章加入栏目 |
| POST | `/api/refs/reorder` | 栏目内文章重排 |
| POST | `/api/refs/{id}/move` | 把引用移动到其他栏目 |
| PATCH | `/api/refs/{id}` | 编辑/锁定引用标题与摘要 |
| DELETE | `/api/refs/{id}` | 移除一次引用 |

## 测试

```bash
go test ./...
```

服务层测试覆盖：主题分栏与序号、锁定内容在重排/再生后保留、同一文章多栏目独立
引用、栏目内重排更新位置、JSON 落盘后重载恢复；HTTP 层覆盖完整接口链路与状态码。

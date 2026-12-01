# 校样台 · 结构化校对报告

一个直接嵌在文章编辑页里的结构化校对工作台。左侧编辑原文，右侧按严重度输出可定位的问题清单；同句多条规则会按优先级合并为一个问题，同时完整保留规则版本与逐条处理历史。

## 功能

- 检查四类问题：拼写、标点、重复词、前后不一致。
- 每个问题包含行列号、原句、命中片段、修改建议与置信度，可一键定位回原文。
- 支持按类别、严重度和处理状态筛选；类别筛选会识别合并问题中的所有规则类别。
- 作者可接受、忽略、重新打开问题，或添加备注。
- 接受、忽略、备注、规则合并、重新校对和归档都会写入逐条处理历史。
- 多条规则命中同一句时，按规则优先级选出主规则，严重度取命中规则的最高值；全部规则版本仍保留在问题详情中。
- 重新校对时，同一句问题的作者状态与历史会保留；不再出现的问题进入 JSON 归档。
- 本地 mock 模型使用确定性规则，不发起任何外部网络请求。
- 仅使用 Go 1.24 标准库；数据保存在单个 JSON 文件中；前端为原生 HTML/CSS/JavaScript。

## 运行

```bash
go run . -addr :8080 -data data/store.json
```

打开 <http://localhost:8080>。首次启动会自动写入示例文章并完成一次校对。

```bash
go test ./...
go vet ./...
```

## 规则优先级

同一句命中多条规则时，按以下优先级合并：

| 优先级 | 规则 ID | 类别 | 严重度 |
| ---: | --- | --- | --- |
| 95 | `consistency.term` | 一致性 | 中风险 |
| 90 | `spell.common_typo` | 拼写 | 高风险 |
| 80 | `repeat.adjacent` | 重复 | 中风险 |
| 70 | `punct.duplicate` | 标点 | 中风险 |
| 60 | `punct.ascii` | 标点 | 中风险 |
| 55 | `consistency.number_format` | 一致性 | 提示 |
| 54 | `consistency.date_format` | 一致性 | 提示 |
| 30 | `punct.space` | 标点 | 提示 |
| 25 | `punct.missing_terminal` | 标点 | 提示 |

合并后问题的严重度取所有命中规则中的最高值，因此主规则是“术语统一”时，也可能因同句拼写错误而显示为高风险。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/state` | 获取文档、问题、统计、规则目录和最近一次校对信息 |
| `PUT` | `/api/document` | 保存标题与正文，body: `{"title":"...","text":"..."}` |
| `POST` | `/api/check` | 校对正文，body: `{"text":"..."}`；省略 `text` 时校对已保存正文 |
| `POST` | `/api/issues/{id}/action` | 处理问题，body: `{"action":"accept|ignore|reopen|note","note":"..."}` |
| `POST` | `/api/reset` | 恢复示例文章与初始校对结果 |
| `GET` | `/api/health` | 健康检查与模型信息 |

## 数据与结构

```text
main.go                         服务入口、静态资源嵌入
server.go                       HTTP API 与中间件
internal/proofread/types.go     报告模型、规则目录、统计
internal/proofread/model.go     本地 mock 模型与句子切分
internal/proofread/spelling.go  拼写检查
internal/proofread/punctuation.go 标点检查
internal/proofread/repeat.go    相邻重复检查
internal/proofread/consistency.go 术语、数字、日期一致性
internal/proofread/merge.go     同句合并与稳定问题 ID
internal/store/store.go         JSON 持久化、历史保留、动作处理
internal/store/seed.go          示例文章
web/                            原生前端
```

每个问题保存：

- `rules`：合并前全部规则版本，含规则版本号、优先级、命中范围、原文、建议和置信度。
- `history`：合并、接受、忽略、重新打开、备注等逐条事件，含操作者与时间。
- `status`、`note`：作者当前处理状态与最新备注。

存储采用临时文件写入后原子替换，避免 JSON 文件写一半导致损坏。

## 示例文章

示例内容有意包含“更块 / 更快”、“帐号 / 账号”、“使用者 / 用户”、“登陆 / 登录”、ASCII 逗号、重复标点、重复词、中文百分比与 `%`、中文日期与短横线日期等问题，用来展示同句合并和筛选效果。

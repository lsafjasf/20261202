# 多模型输出一致性仲裁台

接收主模型（primary）与备用模型（backup）对同一请求的响应，先按统一 Schema
解析并抽取事实主张，再自动标记**一致 / 冲突 / 缺失**三类条目。仲裁员可查看双方
原文、逐条选择采纳、要求任一模型重答，并在最终仲裁时锁定模型版本、累计成本与
最终责任人。

- 后端：Go 1.24，仅使用标准库（`net/http`、`encoding/json` 等），无第三方依赖。
- 前端：原生 HTML / CSS / JavaScript，无框架、无构建步骤。
- 状态：每个仲裁单一个 JSON 文件，原子写入，进程重启后自动恢复。
- 模型：本地 mock，按场景脚本输出原文与结构化事实清单，不发起任何网络请求。

## 目录结构

```
arbiter/
├── main.go            # 入口与命令行参数
├── types.go           # 统一 Schema：事实主张、模型响应、比对条目、仲裁单
├── mock.go            # 本地 mock 模型目录与三个演示场景脚本
├── parse.go           # 原文 -> 统一 Schema 解析、token 与成本估算
├── compare.go         # 主张对齐与 agree/conflict/missing 判定
├── store.go           # JSON 文件存储（互斥锁 + 临时文件原子重命名）
├── server.go          # HTTP API 与静态资源服务
├── web/               # 原生前端（index.html / styles.css / app.js）
└── data/              # 运行时生成的仲裁单 JSON（已 gitignore）
```

## 启动

```bash
cd arbiter
go run . -addr :8080 -data data -web web
# 浏览器打开 http://localhost:8080
```

参数：

- `-addr`：HTTP 监听地址，默认 `:8080`
- `-data`：JSON 状态目录，默认 `data`
- `-web`：前端静态资源目录，默认 `web`

## 统一 Schema 与比对规则

事实主张以三元组表示：`Subject（主体） + Predicate（谓词） + Object（结论）`。
解析器从模型原文的“事实清单”区块抽取主张；比对时以归一化（去空白、统一大小写
与标点）后的 `主体|谓词` 作为跨模型对齐键：

- 双方都有且 `Object` 归一化后相等 → `agree`（一致）
- 双方都有但 `Object` 不同 → `conflict`（冲突）
- 仅一方存在 → `missing`（缺失），并注明缺失方

重答生成新一轮响应后会重新比对；只要对齐键不变，已有的逐条采纳选择会保留。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/scenarios` | 列出本地 mock 场景 |
| POST | `/api/cases` | 新建仲裁单，同步调用双模型并完成首轮比对 |
| GET | `/api/cases` | 仲裁单列表（按创建时间倒序） |
| GET | `/api/cases/{id}` | 仲裁单完整状态（含全部轮次原文与成本） |
| POST | `/api/cases/{id}/reanswer` | 要求 `primary` 或 `backup` 重答一轮 |
| POST | `/api/cases/{id}/adopt` | 对单条主张采纳 `primary` / `backup`，或传空字符串清除 |
| POST | `/api/cases/{id}/finalize` | 最终仲裁：记录责任人、仲裁人、答复与理由并锁定 |

仲裁单锁定后，重答、采纳与重复裁决均返回 `409 Conflict`；非法入参返回
`400 Bad Request`；不存在的仲裁单返回 `404 Not Found`。

## 留痕字段

每轮模型响应均持久化：模型名、版本、轮次、原文、解析后的主张、输入/输出
token、单轮成本（美元）、延迟与响应时间。仲裁单层级累计双方所有轮次成本；
最终仲裁记录最终责任人（主模型或备用模型）、仲裁人、裁决理由、最终答复与
裁决时间。

## 内置 mock 场景

- `temperature` 设备温度核查：首轮温度读数冲突，主模型重答后收敛为一致。
- `revenue` 季度营收口径核对：四条主张全部冲突，演示口径差异取舍。
- `missing` 安全通告信息补全：双方各有独有主张，演示缺失项与逐条采纳。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖统一 Schema 解析、三类状态判定、重答后采纳保留、mock 轮次成本、
HTTP 接口状态码以及 JSON 文件存储的写入 / 读取 / 恢复。

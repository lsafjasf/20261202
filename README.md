# 面试深潜 · 行为面试题生成器

一个不依赖外部框架的本地面试题工具。服务端使用 Go 1.24 标准库，前端使用原生 HTML/CSS/JavaScript，数据持久化到 JSON，题目由本地 mock 模型生成。

## 功能

- 编辑岗位名称与多项能力，填写候选人经历后生成行为面试题、建议追问和考察点。
- 按能力、有效/过期状态、收藏状态和关键词筛选题目。
- 收藏、替换、删除题目；替换采用归档而不是覆盖。
- 同岗位、同版本、同能力下按题目正文指纹去重；重复生成会换用同考点的新变体。
- 每道题记录岗位 ID、岗位版本、能力 ID、变体分组、变体序号和来源快照。
- 保存岗位修改时自动升级版本，所有旧版本题目保留并标记过期。
- 删除或替换原题后，后续变体中的来源快照仍然保留。

## 运行

```bash
go run .
```

打开 `http://localhost:8080`。

可通过参数或环境变量修改监听地址和数据文件：

```bash
go run . -addr :9000 -data ./data/store.json
# 或
ADDR=:9000 DATA_FILE=./data/store.json go run .
```

## 数据规则

- `job.version` 每次岗位标题或能力项发生变化时递增。
- `question.jobVersion` 固定记录出题时的岗位版本。
- `question.fingerprint` 基于“岗位 + 版本 + 能力 + 规范化题目正文”生成，用于去重。
- `question.variantGroup` 基于“岗位 + 能力 + 考察点”生成，同一考点的不同措辞共用分组。
- `question.source` 保存来源题 ID、来源正文、来源岗位版本和关系；即使来源题被归档或删除也不丢失。
- `question.deleted` 为软删除标记，保证已有变体的来源链完整。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/state` | 获取岗位、候选人经历、题目与统计 |
| `PUT` | `/api/job` | 保存岗位；内容变化时升级版本并标记旧题过期 |
| `PUT` | `/api/candidate` | 保存候选人经历 |
| `POST` | `/api/generate` | 生成题目，可传 `competencyIds` 限定能力 |
| `PUT` | `/api/questions/{id}/favorite` | 更新收藏状态 |
| `POST` | `/api/questions/{id}/replace` | 归档原题并生成同考点替换变体 |
| `DELETE` | `/api/questions/{id}` | 软删除题目 |

## 验证

```bash
go vet ./...
go test ./...
node --check web/app.js
```

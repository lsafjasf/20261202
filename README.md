# 重复待办识别

在单页应用内扫描任务列表，标出标题或上下文高度相似的任务，给出相似原因与合并建议，
支持合并、保留、撤销合并和标记为不重复。

## 技术约束

- API 仅使用 Go 1.24 标准库（`net/http`、`encoding/json`），无第三方依赖
- 浏览器页面为原生 HTML/CSS/JavaScript，不引入任何前端框架
- 相似度模型为本地 mock 实现（`internal/model`），不访问外部服务
- 全部数据通过 JSON 文件持久化（默认 `data/todos.json`），写入采用临时文件 + 原子替换

## 目录结构

```
cmd/server/        服务入口与种子数据
internal/store/    JSON 持久化与领域类型（互斥锁 + 原子写 + 深拷贝快照）
internal/model/    本地 mock 相似度模型（混合分词、unigram/bigram Jaccard）
internal/dedup/    扫描聚类、跨项目兼容性、合并/撤销/保留/忽略
internal/api/      net/http 接口层
web/               原生前端页面（index.html / styles.css / app.js）
data/              JSON 数据文件目录
```

## 运行

```bash
go run ./cmd/server
# 浏览器打开 http://localhost:8080
```

可选参数：`-addr` 监听地址（默认 `:8080`）、`-data` 数据文件路径、`-web` 静态资源目录。
首次启动且数据文件为空时会自动写入 10 条演示任务并执行一次扫描。

## 识别与合并规则

- 扫描对全部未合并任务两两评分：总分 = 0.6 × 标题相似度 + 0.4 × 上下文相似度，
  达到阈值（`model.MatchThreshold`）视为高度相似，并用并查集聚合成重复组
- 每个任务对返回相似原因：标题/上下文相似度百分比、共同关键词、可读说明
- 同项目任务可直接合并；跨项目任务必须同时满足
  负责人一致、截止时间一致、上下文兼容，否则按钮禁用并给出阻断原因
- 合并时原始任务标记为 `merged` 并在 `mergeRecords` 中保存完整快照，
  生成新任务记录来源 ID 与合并上下文；撤销合并会删除合并产物、原样恢复所有任务
- “保留”和“标记为不重复”的决定在重新扫描后按任务指纹沿用，可随时恢复为待处理

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/tasks` | 全部任务 |
| GET | `/api/groups` | 重复组、任务映射与合并记录 |
| POST | `/api/scan` | 重新扫描并更新重复组 |
| POST | `/api/groups/{id}/merge` | 合并组内任务（不兼容返回 422） |
| POST | `/api/groups/{id}/undo` | 撤销合并，完整拆分还原 |
| POST | `/api/groups/{id}/keep` | 保留，不合并 |
| POST | `/api/groups/{id}/ignore` | 标记为不重复 |
| POST | `/api/groups/{id}/reset` | 恢复为待处理 |

## 测试

```bash
go test ./...
```

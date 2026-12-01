# 20261202

Repository initialized for 20261202.

## 语义缓存演示服务

Go 1.24 标准库实现的多租户语义缓存问答服务：JSON 文件持久化、原生 HTML/JavaScript 前端、本地 mock 模型与 mock 语义向量，无任何第三方依赖。

### 运行

```bash
go run .
# 打开 http://localhost:8080
```

测试：

```bash
go test ./...
```

### 缓存匹配规则（四维必须全部满足）

1. 规范化问题：小写化、标点/空白归一、停用词与同义词归并后计算语义相似度（阈值 0.55）。
2. 模型版本：版本不一致即失效，审计中记录具体未命中原因。
3. 知识索引：索引 ID 与版本号同时匹配，索引升版后旧缓存自动不再命中。
4. 权限范围：缓存引用所需权限必须是请求权限的子集；跨租户为硬隔离，其他租户缓存完全不可见。

命中时返回缓存 ID、命中原因、相似度，并原样保留引用；用户可选择「重新生成」绕过缓存写入新条目。

### 分层淘汰

`POST /api/invalidate` 按租户 + 可选的模型版本 / 索引 / 索引版本 / 权限范围淘汰：

- 只清理受影响维度命中的缓存，未命中的条目保留。
- 淘汰不跨租户，每个条目都返回「清理 / 保留」及原因。
- 全部命中、未命中、重新生成与失效事件写入审计日志（`data/runtime/audit.json`）。

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/query` | 问答，请求体见 `store.QueryRequest`，`regenerate:true` 绕过缓存 |
| POST | `/api/invalidate` | 分层淘汰，返回每条缓存的清理/保留原因 |
| GET | `/api/cache?tenantId=` | 查看缓存条目（含引用与命中次数） |
| GET | `/api/audits?tenantId=` | 查看命中、未命中、失效审计 |
| GET | `/api/meta` | 知识索引、用户权限、模型版本元数据 |

### 目录结构

```
main.go                     HTTP 路由与静态页托管
internal/semantic/          问题规范化、mock 嵌入与相似度
internal/knowledge/         JSON 知识加载、mock 检索与生成
internal/cache/             四维匹配、重新生成、分层淘汰
internal/store/             JSON 持久化、缓存与审计存储
data/knowledge.json         种子知识（两租户、两索引、多权限文档）
web/                        原生 HTML/CSS/JavaScript 控制台
```

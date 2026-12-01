# 20261202

Repository initialized for 20261202.

## 用户反馈转需求卡工具

把多渠道用户反馈去重合并，经本地 mock 模型生成需求卡草稿（问题描述、受影响用户、证据、期望结果，并标出待确认字段），产品经理在页面上编辑确认后加入需求池；优先级或负责人变化时保留带证据依据的历史版本。

### 技术栈

- 页面：原生 HTML / JavaScript / CSS（`web/`，无框架、无构建步骤）
- 接口：Go 1.24 标准库 `net/http`（`internal/api`）
- 存储：JSON 文件 + 读写锁 + 临时文件原子替换（`internal/store`，默认 `data/db.json`）
- 模型：本地确定性规则 mock（`internal/ai`），无外部依赖

### 运行

```bash
go run .                         # 默认 :8080，数据文件 data/db.json
go run . -addr :9090 -data /tmp/db.json
```

打开 `http://localhost:8080`。数据文件不存在时自动写入 3 条种子反馈（含一组跨渠道重复上报）。

### 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/feedbacks` | 反馈列表（含合并后的证据） |
| POST | `/api/feedbacks` | 提交反馈；同指纹去重，跨渠道合并证据 |
| GET | `/api/feedbacks/{id}` | 反馈详情 |
| POST | `/api/feedbacks/{id}/analyze` | mock 模型生成需求卡草稿 |
| POST | `/api/feedbacks/{id}/cards` | 确认草稿并创建需求卡 |
| GET | `/api/cards?pool=true` | 需求卡列表，`pool=true` 仅看已入池 |
| GET | `/api/cards/{id}` | 需求卡详情（含历史） |
| PUT | `/api/cards/{id}` | 编辑需求卡 |
| GET | `/api/cards/{id}/history` | 历史版本列表 |

### 关键业务规则

- 去重：对反馈文本归一化后取 SHA-256 指纹；同一反馈重复提交只累加提交次数与受影响用户，不新增反馈。
- 证据合并：同指纹反馈来自新渠道时追加证据，同渠道再次上报只累加该证据的次数。
- 待确认：mock 无法确定的字段（如负责人、缺失的受影响用户）在草稿与页面中标记“待确认”，由产品经理确认。
- 历史留存：仅当优先级或负责人变化时，把变更前的完整快照、变更字段、变更原因和证据依据写入 `history`；其他字段编辑不产生新版本。

### 测试

```bash
go test ./...
```

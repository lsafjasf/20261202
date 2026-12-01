# 20261202

Repository initialized for 20261202.

## 多语言 Prompt 配置系统

基于 Go 1.24 标准库、JSON 文件与原生 HTML/JavaScript 的多语言 Prompt
配置管理服务。模型响应由本地确定性 mock 生成，无任何外部依赖。

### 运行

```bash
go run . -addr :8080 -data data
# 打开 http://localhost:8080
```

### 目录结构

- `data/registry.json`：支持的区域、区域优先级、两套回退规则（`fallbackRules`
  与 `customRules`，用于演示规则冲突）。
- `data/locales/*.json`：每个语言一份完整版本（术语、区域格式、禁止表达、
  system prompt、模板）。`zh-HK`、`en-GB`、`de-DE`、`ko-KR` 故意缺失以演示回退。
- `data/changes.json`：变更记录与受影响语言标记。
- `internal/config`：JSON 存储、回退解析器、受影响语言计算。
- `internal/engine`：Prompt 组装、区域日期格式化、本地 mock 响应与禁止表达检查。
- `internal/server`：HTTP API。
- `web/`：原生 HTML/CSS/JS 管理界面（预览对比、配置编辑、变更记录）。

### 回退规则

- 回退以**整份配置**为单位，绝不混用不同语言的术语或格式规则。
- 语言版本缺失时按 BFS 搜索候选：同语言区域 → 规则候选 → 全局默认 `en-US`。
- 当两套回退规则对同一区域的首选候选不一致时判定为冲突，按
  `regionalPriority` 区域优先级裁决，并在回退链与界面中标注。
- 缺失版本不阻塞其他语言；每个区域的解析结果独立返回生效版本与完整回退链。
- 编辑某语言后，自动标记所有通过回退链实际生效该配置的语言为受影响。

### HTTP API

- `GET /api/statuses`：区域可用性、版本与规则冲突状态。
- `GET /api/configs/{locale}`：读取单个语言版本。
- `PUT /api/configs/{locale}`：编辑版本（自动升版本号并标记受影响语言）。
- `POST /api/preview`：同一输入在所选语言下的解析结果、最终 Prompt 与 mock 响应。
- `GET /api/changes`：变更记录。

### 测试

```bash
go test ./...
```

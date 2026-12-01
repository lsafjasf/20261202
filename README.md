# Draftline · 岗位说明生成器

一个只使用 Go 1.24 标准库、JSON 文件存储和原生 HTML/CSS/JavaScript 的岗位说明工作台。模型响应由本地 mock 提供，不访问外部模型服务。

## 运行

```bash
go run . -addr :8080 -data data/store.json
```

打开 <http://localhost:8080>。首次启动会自动创建一个演示岗位和初稿。

## 功能

- 输入岗位名称、团队背景、职责和技能要求，本地生成分段草稿。
- 自动标记可能过于宽泛的要求和可能重复的职责/技能，并给出具体化建议。
- 每个条款可独立编辑、锁定并保存；可以保存为新版本。
- 保存时使用修订号做乐观锁。发生并发冲突时保留“当前版本”和“冲突草稿”，并在双栏视图中逐字符突出差异。
- 可以按最新职责和技能对齐旧版本；人工撰写或锁定的条款不会被覆盖，只生成冲突提示。
- 任意两个版本都可以比较和合并。合并结果保留双方来源链，锁定条款不会被合并覆盖。
- 支持生成 `en-US` 本地化版本。锁定条款保持原文并记录本地化冲突。

## 数据与测试

```bash
go test ./...
go vet ./...
```

数据以原子写入方式保存到 `data/store.json`。删除该文件后会重新生成演示数据。

主要 API：

- `POST /api/jobs/{jobID}/generate`
- `PUT /api/jobs/{jobID}/versions/{versionID}`
- `POST /api/jobs/{jobID}/versions/{versionID}/align`
- `POST /api/jobs/{jobID}/versions/{versionID}/localize`
- `GET /api/jobs/{jobID}/compare?left={id}&right={id}`
- `POST /api/jobs/{jobID}/merge`

保存请求需携带 `expectedRevision`。修订号过期时接口返回 `409`，响应中同时包含 `job`、`draftVersion` 和 `comparison`。

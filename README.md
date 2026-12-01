# 落地 · 新人入职清单生成器

一个面向 People Ops 的入职准备应用。选择岗位和入职日期后，系统会生成账号、培训、资料和联系人四类任务，给出建议完成时间，并支持管理员增删任务、调整负责人以及追踪历史交接。

实现只使用 Go 1.24 标准库和原生 HTML/CSS/JavaScript，不依赖数据库或第三方前端框架。状态保存在本地 JSON 文件中，安排建议由确定性的本地 Mock 模型生成。

## 运行

```bash
go run .
```

打开 http://localhost:8080 。首次启动会写入两条示例清单，之后的数据保存在 `data/state.json`。

可选环境变量：

```bash
PORT=9000 ONBOARDING_DATA=/tmp/onboarding.json go run .
```

## 完整操作路径

1. 在工作台点击「新建入职清单」，填写姓名，选择岗位和入职日期。
2. 右侧实时预览任务分类和关键时间点；提交后生成 11 项带依赖关系的任务。
3. 在清单详情中按分类推进任务。勾选完成会更新进度并写入变更记录。
4. 点击任务负责人可打开交接弹窗，选择新负责人并填写交接说明；每次指派和交接均保留历史。
5. 使用「新增任务」或任务行右侧菜单增删任务。删除操作也会留痕。
6. 点击「调整岗位或日期」提交变更。系统会重算未完成任务、保留已完成项，并展示新增、移除、重排、交接和保留的明细。
7. 在右侧「变更与交接」中查看最近记录，或打开全部记录审计完整操作历史。

## 重算规则

- 入职日期作为时间锚点，任务建议日期按岗位模板偏移量生成。
- 岗位专属任务以岗位 key 区分，岗位变化时会移除未完成的旧岗位任务，并新增新岗位任务。
- 未完成任务按依赖图重新计算建议完成日期；已完成任务保留原状态、原负责人和原完成日期。
- 已完成但仍属于旧岗位的任务会标记为「历史保留」，不会从清单中删除。
- 岗位变化导致负责人变化时，系统自动追加负责人交接历史；管理员手动交接也会记录原因、操作人和时间。
- 每次重算写入一条审计日志，包含变更前后岗位、日期、原因和逐项影响。

## 代码结构

- `main.go`：HTTP 服务、静态资源嵌入和 JSON API。
- `internal/onboarding/templates.go`：岗位、团队和任务模板。
- `internal/onboarding/service.go`：清单生成、查询和示例数据。
- `internal/onboarding/recalculate.go`：依赖重算、影响报告和审计日志。
- `internal/onboarding/tasks.go`：任务完成、交接、增删操作。
- `internal/onboarding/mock_model.go`：本地 Mock 建议模型。
- `web/`：原生前端页面、样式和交互模块。

## API

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/options` | 岗位和团队成员选项 |
| `GET` | `/api/checklists` | 清单摘要 |
| `POST` | `/api/checklists` | 创建清单 |
| `GET` | `/api/checklists/{id}` | 清单详情 |
| `PUT` | `/api/checklists/{id}/details` | 调整岗位或入职日期并重算 |
| `POST` | `/api/checklists/{id}/tasks` | 新增任务 |
| `PATCH` | `/api/checklists/{id}/tasks/{taskID}` | 完成任务、重新打开或交接负责人 |
| `DELETE` | `/api/checklists/{id}/tasks/{taskID}` | 删除任务 |

## 验证

```bash
go test ./...
go vet ./...
```

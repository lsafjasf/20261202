# 需求拆解工作台

面向需求拆解页面的最小可用实现：粘贴需求说明后，由本地 mock 模型生成
开发、测试、验收三类任务，标出缺失信息与验收条件；支持任务合并、
改标题、分配负责人、删除，以及需求修订后的稳定对齐。

仅依赖 Go 1.24 标准库与 JSON 文件，浏览器端为原生 HTML/JavaScript，
无外部依赖、无构建步骤。

## 运行

```bash
go run . -addr :8080 -data data/workspace.json
```

浏览器打开 http://localhost:8080 。数据以原子写入方式保存在单个 JSON
文件中，重启后自动恢复。

## 主流程

1. 粘贴需求文本（支持编号列表，或用分号/句号分隔的条目），点击“生成任务”。
2. 每个条目生成开发/测试/验收三个任务，附带缺失信息提示和可确认的验收条件。
3. 可直接在表格中修改标题、负责人、状态，勾选验收条件，或删除/勾选合并任务。
4. 修改需求文本后点击“提交修订版本”，系统按稳定标识对齐并输出修订报告。

## 修订对齐规则

- 稳定标识由条目规范化内容派生，纯标点/空格变化不影响身份。
- 标识相同的条目直接对齐；其余条目按字符级 bigram 相似度识别
  新增、移除、拆分、合并与内容演化。
- 已完成任务的模型侧改动不会被静默覆盖，而是生成冲突，由人工选择
  “保留当前”或“采纳建议”。
- 拆分/合并产生的新任务通过血缘（lineage）继承负责人、进度和已确认
  的验收条件；父条目任务保留为 `superseded`，移除条目的任务标记为
  `obsolete`，均不物理删除。
- 删除为软删除，可通过“显示已删除/废弃”开关查看。

## HTTP 接口

- `GET  /api/workspace` 完整工作区快照
- `POST /api/requirements` 首次提交需求
- `POST /api/revisions` 提交需求修订
- `PATCH /api/tasks/{id}` 修改标题/负责人/状态
- `DELETE /api/tasks/{id}` 软删除任务
- `POST /api/tasks/merge` 合并多个任务
- `PATCH /api/tasks/{id}/criteria/{cid}` 编辑/确认验收条件
- `GET  /api/conflicts`、`POST /api/conflicts/{id}/resolve`
- `GET  /api/reports` 历次修订报告

## 测试

```bash
go test ./...
```

覆盖 mock 解析、稳定标识、拆分/合并继承、已完成任务保护、人工合并与
HTTP 端到端流程及 JSON 持久化恢复。

## 目录结构

```
main.go                     程序入口
internal/model/             持久化数据结构
internal/store/             JSON 文件存储（锁 + 原子写）
internal/mockmodel/         本地 mock 模型：拆分、签名、任务生成
internal/alignment/         修订对齐引擎与人工操作
internal/server/            HTTP 路由与处理器
internal/server/webassets/  原生前端（embed 内嵌）
```

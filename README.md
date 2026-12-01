# 候选人岗位匹配工作台

围绕招聘使用流程实现的候选人与岗位匹配页面：选择简历和岗位说明后，系统列出匹配技能、
缺口、案例依据和待确认问题；招聘人员可以调整权重、标记不匹配并保存人工结论。

## 技术栈

- 后端：Go 1.24 标准库（`net/http`、`encoding/json`、`crypto/rand`），无第三方依赖
- 存储：JSON 文件（`data/candidates.json`、`data/jobs.json`、`data/matches.json`），
  读写由互斥锁保护，保存采用临时文件 + 原子替换
- 前端：原生 HTML / CSS / JavaScript，无框架无构建
- 模型调用：本地 mock（`internal/match`），不访问任何外部模型服务

## 运行

```bash
go run ./cmd/server -addr :8080 -data data -web web
```

首次启动若 `data` 目录为空，会自动写入内置候选人与岗位种子数据。
浏览器打开 `http://localhost:8080` 即可使用。

测试：

```bash
go test ./...
go test -race ./...
```

## 使用流程

1. 在左侧选择候选人简历与岗位说明，点击“生成匹配分析”。
2. 查看匹配技能、技能缺口、每个技能的案例依据，以及针对缺口/弱依据生成的待确认问题。
3. 在“调整权重”区修改各技能权重或勾选“不匹配”，分别触发重新计算或保存人工标记，
   系统追加评分快照并并列展示旧/新评分。
4. 在“保存人工结论”区填写操作人与结论（匹配 / 人工否定）。
5. 在左侧“岗位版本变更”区调整岗位要求并保存新版本，系统归档旧版本并为相关候选人
   自动追加版本变更快照。
6. “多岗位评分”区并列展示同一候选人在各岗位的评分；分差 ≥ 25 时标注冲突，
   仅并列展示依据，不自动覆盖任何人工结论。

## 关键业务规则

- 评分：按技能权重与匹配置信度加权换算为 0–100 分；必备技能存在缺口时评分封顶 60。
- 人工标记不匹配：仅压低“调整后评分”，原始评分保留，便于区分模型判断与人工干预。
- 人工否定结论：保存在匹配线程级别（独立于快照）。任何重新计算只追加新快照，
  新快照带 `manual_locked` 标记与提示，绝不修改或覆盖人工结论。
- 岗位版本变化：旧要求归档到 `history`，版本号递增；该岗位下所有匹配线程自动追加
  `job_version_change` 快照，页面按相邻快照生成旧/新评分对比。
- 权重变化：新增 `weight_change` 快照，历史快照不可变，对比视图展示总分与单技能分差。
- 多岗位冲突：同一候选人两个岗位最新调整评分分差 ≥ 25 时双向标注冲突，并列保留双方
  案例依据，不做自动结论合并或覆盖。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/candidates` | 候选人列表 |
| GET | `/api/jobs` | 岗位列表（含版本历史） |
| GET | `/api/matches` | 全部匹配线程视图（含对比、冲突、人工结论） |
| POST | `/api/matches` | 生成首次匹配（`candidate_id`、`job_id`） |
| GET | `/api/matches/{candidateID}/{jobID}` | 单个匹配线程 |
| POST | `/api/matches/{candidateID}/{jobID}/recalculate` | 按权重新增评分快照 |
| PUT | `/api/matches/{candidateID}/{jobID}/marks` | 保存人工不匹配技能 |
| PUT | `/api/matches/{candidateID}/{jobID}/manual` | 保存人工结论（`fit` / `not_fit`） |
| GET | `/api/candidates/{candidateID}/overview` | 候选人多岗位概览 |
| POST | `/api/jobs/{jobID}/version` | 岗位升级新版本并触发重算 |

## 目录结构

```
cmd/server          启动入口
internal/store      数据模型、JSON 存储与种子数据
internal/match      本地 mock 匹配引擎与旧/新评分对比
internal/service    业务编排、人工结论保护、冲突检测
internal/api        HTTP 路由、中间件与请求校验
internal/util       通用工具
web                 原生 HTML / CSS / JavaScript 页面
```

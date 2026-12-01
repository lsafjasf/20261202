# 20261202

Repository initialized for 20261202.

## 面试反馈汇总

面试官提交多份评分与文字评价后，系统按确定性规则（本地 mock 模型）汇总共同优势、
分歧与能力缺口，并保留每条原始评价；招聘人员可编辑结论、标记已审阅并保存汇总，
每次保存自动归档历史版本供回看。

### 运行

```sh
go run . -addr :8471
# 打开 http://localhost:8471
```

首次启动自动写入演示数据到 `data/state.json`（JSON 文件即全部状态）。

### 规则

- 同一维度所有面试官评分一致偏高（≥4）→ 共同优势；一致偏低（≤2）→ 能力缺口。
- 评分分差 ≥2 → 标记为分歧，保留各方原文，不取平均。
- 面试官使用的评分标准版本不一致 → 标记为不可直接合并，需主管核对。
- 主管修改某条意见时，原始意见保留并标记 `supersededBy`，汇总只统计有效意见。
- 汇总每次保存生成新版本，旧版本进入历史列表可回看。

### API

- `GET /api/interviews` 面试列表
- `GET /api/interviews/{id}` 面试详情（含反馈、汇总、结论、历史版本）
- `POST /api/interviews/{id}/feedback` 提交评价（`supersedes` 字段用于主管覆盖修改）
- `POST /api/interviews/{id}/aggregate` 重新生成汇总
- `PUT /api/interviews/{id}/summary` 保存汇总结论 / 审阅标记（自动归档旧版本）

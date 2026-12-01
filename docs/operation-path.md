# 课程测验生成器 · 完整操作路径

本文描述一条从课程文本到试卷导出的端到端路径，并标注每一步对应的页面操作与后端接口。

## 角色与前置条件

- 角色：教师。
- 服务：`go run . -seed` 启动后访问 `http://localhost:8080`（`-seed` 会在状态为空时写入演示课程）。
- 状态文件：默认 `data/state.json`，所有课程、章节、题目、试卷均以 JSON 落盘。
- 模型：本地 mock（`mock.go`），同一章节版本的生成结果可复现，无外部依赖。

## 操作路径总览

1. 新建课程与章节，录入课程文本。
2. 选择题型并生成选择题、答案、解析，保留原文依据。
3. 题目自动去重、校验答案唯一性。
4. 教师修改题目、删除不合格项。
5. 组卷、预览并导出 HTML。
6. 章节内容更新后，版本号 +1，旧题失效、受影响试卷标记过期。
7. 仅对受影响章节重新生成题目，其他章节不动，旧试卷保持过期留痕。

## 分步说明

### 1. 新建课程与章节

- 页面：左侧「新建课程」→ 输入标题；进入课程后在「章节」页签点「新增章节」，粘贴课程原文。
- 接口：`POST /api/courses`、`POST /api/courses/{id}/chapters`。
- 章节初始 `version = 1`，后续每次保存内容都会自增。

### 2. 选择题型并生成题目

- 页面：「题库」页签选择章节，勾选单选 / 多选 / 判断，设置数量，点「生成题目」。
- 接口：`POST /api/courses/{id}/questions/generate`，请求体：

```json
{ "chapterId": "chap_xxx", "types": ["single", "multiple", "judge"], "count": 5 }
```

- 每道题包含题干、选项、唯一答案、解析、原文依据 `evidence`，并记录 `chapterId` 与 `chapterVersion`。
- 页面在题目卡片上展示「原文依据」与答案解析。

### 3. 去重与答案唯一性校验

- 去重：对「课程 + 章节 + 题型 + 归一化题干 + 选项」计算 SHA-256 指纹（`questionHash`），课程内命中相同指纹的候选题直接跳过，返回 `duplicate` 计数。
- 答案校验（`validateQuestionPayload`）：
  - 答案非空、下标合法、不允许重复下标（答案唯一）；
  - 单选、判断恰好一个正确答案；多选至少两个；
  - 判断题固定「正确 / 错误」两个选项。
- 校验未通过的候选计入 `invalid`，不会落盘；教师手动改题时同样执行全部校验，重复题目返回 `409 Conflict`。

### 4. 教师修改与删除题目

- 修改：题目卡片「修改题目」→ 调整题型、题干、选项、答案字母、解析后保存（`PUT /api/questions/{qid}`），保存时重算哈希并重新校验。
- 删除：「删除」移除不合格题目（`DELETE /api/questions/{qid}`），引用该题的试卷立即标记 `stale` 并记录原因。

### 5. 组卷、预览与导出

- 页面：「试卷」页签「新建试卷」，勾选有效题目后创建；卡片上可「预览」「导出 HTML」「删除试卷」。
- 接口：`POST /api/courses/{id}/papers`、`GET /api/papers/{pid}`、`DELETE /api/papers/{pid}`。
- 试卷快照保存题目 ID 列表与各章节版本基线 `chapterVersions`；导出为自带样式的独立 HTML 文件，包含答案、解析、原文依据，过期试卷导出时带醒目提示。

### 6. 章节更新：失效题与受影响试卷

- 页面：「章节」页签「编辑章节」并保存。
- 接口：`PUT /api/courses/{id}/chapters/{chapId}`，返回：

```json
{
  "chapter": { "id": "chap_xxx", "version": 2 },
  "invalidatedQuestions": ["q_a", "q_b"],
  "stalePapers": ["paper_x"]
}
```

- 处理规则：
  - 章节 `version` 自增；绑定旧版本的题目 `valid=false`，附带失效原因，默认列表隐藏，勾选「显示失效题」可查看留痕；
  - 全量重算试卷状态：题目失效、题目被删除、章节版本漂移任一命中即把试卷标记 `stale`，原因写入 `staleReasons`。

### 7. 只重算受影响章节

- 页面：在「题库」页签选中更新过的章节，点「重新生成该章节」。
- 接口：`POST /api/courses/{id}/questions/regenerate`。
- 规则：
  - 仅移除目标章节当前有效的旧题并按新版本重新生成，新题绑定新的 `chapterVersion`；
  - 失效题保留作为历史留痕，其他章节的题目完全不参与重算；
  - 重算过程引用旧题的试卷保持 `stale`，教师可重新组卷后得到最新试卷。

## 接口清单

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/courses` | 课程列表 |
| POST | `/api/courses` | 新建课程 |
| GET | `/api/courses/{id}` | 课程详情（含题目、试卷） |
| POST | `/api/courses/{id}/chapters` | 新增章节 |
| PUT | `/api/courses/{id}/chapters/{chapId}` | 更新章节（版本 +1、失效联动） |
| GET | `/api/courses/{id}/questions` | 题目列表（`chapterId`、`includeInvalid` 过滤） |
| POST | `/api/courses/{id}/questions/generate` | 生成题目（去重 + 校验） |
| POST | `/api/courses/{id}/questions/regenerate` | 仅重算指定章节 |
| PUT | `/api/questions/{qid}` | 教师改题 |
| DELETE | `/api/questions/{qid}` | 教师删题 |
| GET | `/api/courses/{id}/papers` | 试卷列表 |
| POST | `/api/courses/{id}/papers` | 创建试卷 |
| GET | `/api/papers/{pid}` | 试卷预览详情 |
| DELETE | `/api/papers/{pid}` | 删除试卷 |

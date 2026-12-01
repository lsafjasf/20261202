# 20261202

Repository initialized for 20261202.

## 学员答题反馈系统

Go 1.24 标准库 + 原生 HTML/JavaScript 实现，无第三方依赖；反馈持久化在 `data/store.json`，评分由本地 mock 模型（`grader.go`）完成。

### 运行

```sh
go run .          # 默认监听 :8090，可用 ADDR=:8080 覆盖
```

- 学生页面：`http://localhost:8090/` — 提交答案后展示错误位置、可展开提示、推荐复习段落，支持重试；同一答案多次提交生成独立记录，旧反馈不会被覆盖。
- 教师页面：`http://localhost:8090/teacher` — 调整各要点权重（规则版本递增）、隐藏/显示参考答案、按当前规则重判历史作答；重判结果与历史成绩分别展示。

### 主要接口

- `POST /api/submissions` 提交答案并评分
- `GET /api/submissions?studentId=&questionId=` 查询作答（含历史成绩与重判结果）
- `PUT /api/questions/{id}/rule` 调整评分规则
- `POST /api/submissions/{id}/rejudge` 按当前规则重判
- `PUT /api/questions/{id}/visibility` 隐藏/显示参考答案

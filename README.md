# 20261202

Repository initialized for 20261202.

## 课程测验生成器

基于 Go 1.24 标准库与原生 HTML/JavaScript 的课程测验生成器：教师录入课程章节文本，选择题型后由本地 mock 模型生成选择题、答案与解析并保留原文依据，支持改题、删题、组卷、预览导出，以及章节版本更新后的题目失效与试卷过期联动。

### 技术约束

- 接口：仅使用 Go 标准库（`net/http` 1.24 方法路由、`encoding/json`），无第三方依赖。
- 页面：`web/` 下原生 HTML/CSS/JavaScript，无框架、无构建步骤。
- 存储：单个 JSON 文件（默认 `data/state.json`），临时文件 + rename 原子写入。
- 模型：本地 mock（`mock.go` / `mockgen.go`），同章节版本生成结果可复现。

### 快速开始

```bash
go run . -seed          # 启动并写入演示课程，访问 http://localhost:8080
go test ./...           # 运行单元测试
```

常用参数：`-addr :8080` 监听地址、`-data data/state.json` 状态文件、`-web web` 静态目录。

### 核心规则

- 题目与答案绑定 `chapterId + chapterVersion`；章节更新版本号自增，旧题标记失效并保留留痕。
- 课程内题目按题干与选项的哈希去重；答案做下标合法性、非空、唯一性校验。
- 任一章节更新后只重算该章节题目（`regenerate`），引用旧题的试卷统一标记 `stale` 并记录原因。
- 完整操作路径见 `docs/operation-path.md`。

### 目录结构

```
main.go / handlers.go    HTTP 入口与路由
models.go / validate.go  领域模型、答案校验、去重哈希
store.go / paper_store.go JSON 存储与试卷联动
service.go               生成 / 重算业务编排
mock.go / mockgen.go     本地 mock 题目生成
seed.go                  演示数据
web/                     原生前端页面
docs/operation-path.md   完整操作路径
```

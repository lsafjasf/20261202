# 反馈语气改写台（Feedback Tone Rewriter）

管理者输入原始反馈后，可选择 **事实清晰 / 支持改进 / 简洁直接** 三种改写方式；
本地 Mock 模型生成改写句子、保留事实点并给出逐句修改说明，管理者核对后**确认才保存**为不可变版本。
工具围绕「事实约束 → 分支版本 → 影响标记 → 并列比较 → 审计留痕」提供可复核的功能闭环。

- 后端：Go 1.24，仅使用标准库（`net/http`、`encoding/json`、`embed` 等），无第三方依赖
- 持久化：JSON 文件（`data/feedback.json`，临时文件 + `fsync` + 原子 rename）
- 页面：原生 HTML / CSS / JavaScript，无框架、无构建步骤，资源由 Go `embed` 打包
- 模型：本地确定性规则 Mock（`local-mock-rewrite-v1`），不访问任何外部服务

## 运行

```bash
go run .
# 浏览器打开 http://localhost:8080
```

也可以构建后运行：

```bash
go build -o feedbackrewrite .
./feedbackrewrite
```

可选环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `FEEDBACK_ADDR` | `:8080` | 监听地址，如 `127.0.0.1:9000` |
| `FEEDBACK_CATALOG` | `data/catalog.json` | 三种方式 / 收件人 / 模板版本 / 示例数据 |
| `FEEDBACK_DATA` | `data/feedback.json` | 反馈、事实、分支、版本与事件的 JSON 存储 |

测试：

```bash
go test ./...
go vet ./...
```

## 业务闭环

1. **输入原始反馈**：填写管理者与原文（页面可一键载入两份内置示例）。创建时 Mock 按句抽取事实点与锚点（日期、数量、领域专有名词），并自动建立一个默认分支。
2. **建立分支**：同一反馈可添加多个分支，每个分支 = 一个「收件人（含称谓）× 模板版本」，并独立勾选该分支追踪的事实约束（例如 HR 分支只追踪投诉事实，协作同事分支只追踪交付时间）。
3. **选择方式并生成**：在分支上选择三种方式之一（也可切换模板版本、称谓、事实范围后保存配置），调用生成接口得到**待确认提案**：
   - 句子按 `称谓开场 / 事实陈述 / 影响说明 / 改进建议 / 鼓励收束` 分段；
   - 每个句子带 `fact_ids` 关联事实、`change_type` 与中文**修改说明**；
   - 返回每个事实点的**保留核对报告**（命中/缺失的锚点、覆盖句子）与整体修改说明。
4. **核对与修订**：页面高亮事实保留状态；可进入句子编辑模式直接改文，保存后服务端按最新文本重算锚点覆盖；也可放弃提案（不产生版本）或重新生成（旧提案被替换，历史版本不受影响）。
5. **确认才保存**：确认时服务端强制校验该分支所有必保事实的锚点均出现在最终文本中，否则返回 `422 constraint_violation` 并列出缺失事实；通过后把提案固化为分支内递增的不可变版本（含确认人、备注、时间、快照与核对报告），并追加审计事件。
6. **变更与选择性失效**：管理者编辑事实点（内容/锚点/增删）或修改分支称谓并保存后，服务端把各版本/提案固化时的事实快照与当前事实、版本所用称谓与当前称谓比对，**标记所有受影响句子**并派生分支状态：
   - 有已确认版本句子受影响的分支 → `stale`（已失效·需改写），句子卡片显示红色标记与具体原因；
   - 只关联未变更事实、称谓未变的分支 → 保持 `current`（已保存·有效）；
   - 影响分析接口与页面横幅分别给出受影响/未受影响分支清单，即「修改后只让受影响分支失效」。
7. **并列比较**：任意两个分支版本（或待确认提案、同分支历史版本）可在比较区按句子对齐（事实链接 + 文本相似度的 LCS），输出 `相同 / 改写 / 仅左侧 / 仅右侧` 行与统计，受影响句子在比较中同样带标记。
8. **留痕**：创建、分支增改、生成、修订、确认、放弃、事实变更均写入追加式事件时间线；所有已确认版本永久保留、可回看。

## 核心概念

- `Feedback`：一份原始反馈，持有不可变原文 `raw_text`、规范事实集 `facts`、若干 `Branch` 与 `events`。
- `Fact` / 锚点 `anchors`：必须保留的事实约束；锚点是归一化（去空白标点、小写）后宽松匹配的关键片段。
- `Branch`：收件人（`recipient_*`、`salutation` 称谓）+ 模板版本（`template_id@version`）+ 本分支 `constraints`（事实 ID 与必保标记）。
- `Proposal`：生成结果，挂在 `branch.pending`，确认前不是正式版本；支持手动改句与重算核对。
- `Version`：确认后固化的快照（句子、说明、事实报告、事实快照、称谓、模板、确认人/时间），分支内 `v1、v2…` 递增。
- 影响标记是**读取时派生**的视图：存储内容保持不可变，`GET /api/feedbacks/{id}` 返回的句子带 `affected / affected_reasons`，分支带派生 `status` 与 `affected_sentence_ids`。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/meta` | 目录：三种方式、收件人、模板版本、模型信息、示例 |
| `GET` | `/api/sample?id=sample-payment` | 内置示例反馈 |
| `GET` | `/api/feedbacks` | 反馈摘要列表（含分支/失效/待确认/版本计数） |
| `POST` | `/api/feedbacks` | 创建反馈并抽取事实、建默认分支 |
| `GET` | `/api/feedbacks/{id}` | 反馈全量（含影响标记的派生视图） |
| `PUT` | `/api/feedbacks/{id}/facts` | 全量替换事实点（按 ID 对账增改删） |
| `POST` | `/api/feedbacks/{id}/branches` | 新增「收件人 × 模板版本」分支与事实约束 |
| `PATCH` | `/api/feedbacks/{id}/branches/{bid}` | 改称谓/姓名/模板版本/事实范围 |
| `POST` | `/api/feedbacks/{id}/branches/{bid}/generate` | 按 `style` 生成待确认提案 |
| `PATCH` | `/api/feedbacks/{id}/branches/{bid}/proposal` | 保存管理者对提案句子的修订并重算核对 |
| `POST` | `/api/feedbacks/{id}/branches/{bid}/confirm` | 校验事实约束后固化为新版本 |
| `POST` | `/api/feedbacks/{id}/branches/{bid}/discard` | 放弃待确认提案 |
| `GET` | `/api/feedbacks/{id}/impact` | 事实/称谓变更的分支影响报告 |
| `GET` | `/api/feedbacks/{id}/compare?left_branch=&left_version=&right_branch=&right_version=` | 两版本并列对齐比较；`version=pending` 表示提案 |

创建示例：

```bash
curl -s localhost:8080/api/feedbacks -H 'Content-Type: application/json' -d '{
  "manager": "赵磊",
  "raw_text": "支付模块原定 11月30日上线，12月2日才提测，晚了 2 天；出现 3 次支付回调失败，客户投诉 2 次。"
}'
```

生成并确认：

```bash
curl -s localhost:8080/api/feedbacks/<id>/branches/<bid>/generate \
  -H 'Content-Type: application/json' -d '{"style":"improvement"}'
curl -s localhost:8080/api/feedbacks/<id>/branches/<bid>/confirm \
  -H 'Content-Type: application/json' -d '{"manager":"赵磊","note":"已核对"}'
```

错误约定：`400 validation_error`（字段校验）、`404 not_found`、`422 constraint_violation`（确认时事实锚点缺失，响应 `error.missing` 给出报告）。

## 代码结构

```
main.go                     入口、配置、embed web、优雅关停
internal/domain/            领域模型与常量
internal/catalog/           data/catalog.json 加载与校验、目录查找
internal/rewrite/           本地 Mock：事实抽取、三风格改写、事实核对、影响标记、版本对齐
internal/store/             JSON 文件存储、互斥、原子写、深拷贝
internal/service/           业务闭环：创建/事实对账/分支/生成/修订/确认/放弃/影响/比较
internal/httpapi/           路由、JSON 编解码、错误映射、安全头与访问日志
web/                        原生页面 index.html / styles.css / app.js / favicon.svg
data/catalog.json           方式、收件人、模板版本与示例
data/feedback.json          运行时数据（初始为空结构）
```

`internal/rewrite.Rewriter` 是模型抽象，接入真实模型时只需替换 `rewrite.NewMock()` 的实现，服务层与持久化无需改动。Mock 为确定性规则：同一输入与配置恒得同一输出，便于测试与复核。

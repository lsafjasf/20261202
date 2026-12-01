# 手册条款罗盘

员工手册条款适用性检查工具，覆盖“输入事实 → 本地 Mock 判定 → 条款/例外/待确认事实展示 → 逐条人工确认 → 版本与政策留痕”的完整流程。

技术栈仅使用 Go 1.24 标准库、JSON 文件与原生 HTML/CSS/JavaScript，无第三方框架或外部模型调用。

## 运行

```bash
go run .
```

打开 <http://localhost:8080>。默认读取：

- `data/handbook.json`：员工手册政策库
- `data/checks.json`：检查结果、判定版本和人工确认记录

可用环境变量覆盖：

```bash
HANDBOOK_ADDR=127.0.0.1:9000 \
HANDBOOK_POLICY=/path/to/handbook.json \
HANDBOOK_CHECKS=/path/to/checks.json \
go run .
```

## 业务流程

1. 管理者填写确认人、员工雇佣类型、工作地点和具体情形。
2. 本地 Mock 模型根据条款声明的适用范围和情形关键词，返回可能适用的条款、可能性等级、判断依据、例外及仍需确认的事实。
3. 结果保存为一条检查记录，并生成不可变的 `v1` 判定版本。
4. 管理者可对每个条款选择“适用 / 不适用 / 待补充”，每次操作追加人工确认事件。
5. 员工雇佣类型或工作地点变化后，点击“保存变更并重新判定”，系统生成新的判定版本；旧版本、旧政策快照和旧确认记录均保留。
6. 页面可切换查看历史版本，并展示包含政策版本、确认人、时间和备注的完整确认记录。

本地 Mock 是确定性的规则模拟，仅用于演示产品流程，不构成法律意见。接入真实模型时可替换 `internal/checker.Evaluator` 实现，服务层与持久化逻辑无需改变。

## API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/meta` | 政策、枚举选项、决策类型和模型信息 |
| `GET` | `/api/checks` | 已保存检查的摘要列表 |
| `POST` | `/api/checks` | 新建检查并保存首个判定版本 |
| `GET` | `/api/checks/{id}` | 获取检查的全部版本与确认记录 |
| `POST` | `/api/checks/{id}/reassess` | 更新雇佣类型/地点/情形并生成新版本 |
| `POST` | `/api/checks/{id}/confirmations` | 对当前版本的某个条款追加人工确认 |
| `GET` | `/api/health` | 健康检查 |

`/api/analyses` 提供与 `/api/checks` 完全相同的读写接口，便于其他系统按“分析记录”命名集成。

新建检查：

```json
{
  "employment_type": "full_time",
  "work_location": "shanghai",
  "situation": "员工在试用期，计划每周远程办公两天，并咨询年假如何折算。"
}
```

人工确认：

```json
{
  "revision": 1,
  "clause_id": "remote-work",
  "decision": "applicable",
  "note": "直线经理已批准远程申请",
  "manager": "李经理"
}
```

`decision` 可选值为 `applicable`、`not_applicable`、`needs_more_info`。只能确认当前版本，历史版本仍可查看。

`employment_type` 和 `work_location` 既可使用 JSON 中的代码值，也可直接传中文标签（如“全职员工”“上海”）。

## 留痕模型

- 每次新建或重新判定产生一个 `Revision`，其中固化输入事实、政策版本、政策摘要、模型标识和完整条款判定。
- `Confirmation` 是追加事件，不会被后续判定修改或删除；每条记录包含版本号、条款 ID、结论、备注、确认人、时间及当时政策版本。
- `data/checks.json` 使用临时文件加原子重命名写入，避免进程中断造成半写文件。
- 更换政策文件并重启服务后，新判定使用新政策版本，历史记录继续保留原版本信息。

## 测试

```bash
go test ./...
```

测试覆盖本地 Mock 的地点变化判断、检查创建、逐条确认、重新判定、历史确认保留、政策快照和 HTTP API 完整流程。

## 目录

```text
main.go                    HTTP 服务入口与静态资源嵌入
internal/domain/           数据模型
internal/policy/           政策 JSON 加载与校验
internal/checker/          本地 Mock 判定器
internal/store/            JSON 文件持久化
internal/service/          判定、重判与确认业务逻辑
internal/httpapi/          JSON API 与静态页面路由
web/                       原生 HTML/CSS/JavaScript 页面
data/handbook.json         示例政策库
data/checks.json           运行期检查记录
```

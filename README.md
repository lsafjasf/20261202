# 发票审核工作台

本地化的发票审核应用：上传发票文本后自动检查商户、金额、日期与重复记录，
列出需人工确认的问题；审核人可接受、驳回、补充备注并保留完整审核历史。

- 服务端：仅使用 Go 1.24 标准库（含 `net/http` 方法路由、`ServeMux`），无第三方依赖
- 存储：单个 JSON 文件，写时加锁并通过临时文件 + 原子重命名落盘
- 浏览器端：原生 HTML/CSS/JavaScript，不引入任何框架或构建工具
- 模型：内置本地 mock 解析器（`internal/mockmodel`），确定性解析、无网络访问

## 运行

```bash
go run ./cmd/invoiceaudit -addr :8080 -data data/invoices.json -web web
```

打开 http://localhost:8080 即可使用。首次启动会自动写入种子供应商与初始政策 v1。

## 检查规则

| 代码 | 含义 |
| --- | --- |
| `parse` | mock 模型无法解析出发票字段 |
| `merchant_known` / `merchant_status` | 商户未登记 / 供应商已停用 |
| `date_range` / `date_future` | 超出政策报销窗口 / 开票日期在未来 |
| `amount_positive` / `policy_amount_limit` | 金额非正 / 超出政策金额上下限 |
| `supplier_amount_limit` / `supplier_contract_expiry` | 供应商当日累计超日限额 / 开票日晚于合同到期日 |
| `duplicate` | 同发票号，或同商户 + 金额 + 日期的重复记录 |

## 重新检查与审计保证

- 供应商新增/更新（版本号递增）后，自动重新检查匹配该供应商的发票，并二次重算
  重复记录与日限额等跨发票规则。
- 发布新政策版本后，全部发票按新版本重新检查；旧政策版本永久保留在历史与证据快照中。
- 重新检查采用问题对账：已消除的问题标记为 `resolved` 并记录原因，问题内容变化时
  旧问题关闭、新问题获得新 ID，任何问题都不会被删除。
- 已审核发票若被重新检查出新问题，状态变为 `needs_recheck`，等待人工再次确认；
  原审核结论保留在审核历史中，不可覆盖。
- 每次人工审核都会保存证据快照（发票全量字段、当时政策、供应商名录、未解决问题 ID），
  可在详情弹窗中展开查看。

## 主要 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 全量数据快照（发票/供应商/政策） |
| POST | `/api/invoices` | 上传发票文本，自动解析并检查 |
| POST | `/api/invoices/{id}/recheck` | 手动重新检查单张发票 |
| POST | `/api/invoices/{id}/reviews` | 提交审核（`accept`/`reject` + 审核人 + 备注） |
| GET/POST | `/api/suppliers` | 供应商列表 / 新增 |
| PUT | `/api/suppliers/{id}` | 更新供应商（递增版本并触发重审） |
| GET/POST | `/api/policies` | 政策版本列表 / 发布新版本并全量重审 |
| POST | `/api/recheck-all` | 按当前数据重新检查全部发票 |

## 目录结构

```
cmd/invoiceaudit      程序入口与静态资源挂载
internal/domain       领域模型与常量
internal/store        JSON 文件存储（锁、原子写、种子数据）
internal/mockmodel    本地 mock 发票文本解析
internal/check       检查规则引擎与问题对账/状态迁移
internal/server       HTTP 接口
web                   无框架前端页面
data                  JSON 数据文件目录
```

## 测试

```bash
go test ./...
go test -race ./...
```

# 多租户模型网关

Go 1.24 标准库 + JSON 文件持久化 + 原生 HTML/JS，模型网关为本地 mock。

## 运行

```sh
go run .            # 监听 :8080，首次启动生成种子租户
go test ./...       # 运行测试
```

环境变量：`ADDR`（默认 `:8080`）、`DATA_DIR`（默认 `data`）、`OPS_TOKEN`（默认 `ops-dev-token`）。
首次启动后初始密钥写入 `data/initial-keys.json`（仅此一处可见明文，HTTP 接口永不返回密钥）。

打开 `http://localhost:8080` 使用控制台：租户视图（输入 API Key）与运维视图（输入 Ops Token）。

## 设计要点

- **租户隔离**：API Key、模型白名单、调用日志均按租户隔离；`/tenant/*` 只返回调用者自己的数据。
- **脱敏**：所有接口只暴露 `sha256:` 指纹，运维也看不到密钥明文。
- **轮换**：新版本立即生效，旧版本进入 `retiring`，仅允许在途请求（已租约）完成；新请求用旧 key 会被拒绝。
- **回滚**：仅用于恢复——旧版本重新激活、问题版本吊销，历史调用日志不可变、不重新开放。
- **多区域并行校验**：轮换时在租户所有区域并行校验新旧两个版本；任一区域失败则只回滚该租户，其他租户不受影响。
- **审计**：种子、轮换、轮换失败、回滚均写入 append-only 审计日志（`/ops/audit`）。

## API 摘要

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/v1/chat` | `X-API-Key` | 调用模型（校验白名单，租约当前密钥版本） |
| GET | `/tenant/config` | `X-API-Key` | 本租户配置（脱敏） |
| GET | `/tenant/logs` | `X-API-Key` | 本租户调用日志 |
| GET | `/ops/tenants` | `X-Ops-Token` | 全部租户（脱敏指纹） |
| POST | `/ops/tenants/{id}/rotate` | `X-Ops-Token` | 单租户轮换 |
| POST | `/ops/tenants/{id}/rollback` | `X-Ops-Token` | 单租户回滚（恢复用） |
| POST | `/ops/rotate` | `X-Ops-Token` | 批量轮换，失败按租户隔离 |
| GET | `/ops/audit` | `X-Ops-Token` | 审计日志 |
| POST | `/ops/regions/{name}/toggle` | `X-Ops-Token` | 模拟区域故障（演示/测试） |

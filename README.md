# 20261202

Repository initialized for 20261202.

## 培训进度督导

在现有应用中接入的「培训进度督导」页面：管理员导入学员课程完成情况与最近作业后，
系统自动标记进度为**正常 / 滞后 / 中断**并给出联系建议；负责人可搜索、分派跟进
任务并导出进度。

技术栈遵循约束：Go 1.24 标准库（`net/http`、`encoding/json`、`embed`）+ 原生
HTML / JavaScript（无框架、无第三方依赖），状态持久化到本地 JSON 文件，模型使用
本地 mock 数据。

### 运行

```bash
go run ./cmd/server -addr :8080 -data data/state.json -seed
```

- 打开 http://localhost:8080 即可使用督导页面。
- `-seed` 在状态文件为空时载入本地 mock 学员与课程；页面右上角也可手动载入。
- 所有变更通过原子写（临时文件 + rename）保存到 `-data` 指定的 JSON 文件。

### 核心规则

- **分类**：暂停或连续 14 天无学习活动 → 中断；进度落后计划或有逾期未交作业 →
  滞后；其余 → 正常。每次分类同时生成确定性联系建议。
- **重新计算**：课程暂停 / 恢复、作业提交或阶段补交、课程版本变化都会触发进度
  重新计算并重新分类，记录写入学员 `recomputeLog`。
- **负责人变更**：未完成跟进任务自动转移给新负责人，任务的完整流转历史（含历任
  负责人）保留；同时写入负责人变更记录与审计日志。
- **导出**：按当前搜索 / 状态筛选导出带 UTF-8 BOM 的 CSV，可直接用 Excel 打开。

### 目录结构

```
cmd/server        入口与静态资源（go:embed 原生 HTML/JS/CSS）
internal/model    领域模型与状态常量
internal/store    JSON 文件存储（互斥锁 + 原子写 + 深拷贝快照）
internal/supervision  分类引擎、用例服务、mock 数据、CSV 导出
internal/httpapi  REST 处理器与路由
```

### 测试

```bash
go test ./...
```

测试覆盖分类规则、补交后重新分类、课程版本变化重算、负责人变更任务转移与历史保留、
搜索与 CSV 导出。

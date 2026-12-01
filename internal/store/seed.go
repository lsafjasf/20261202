package store

import "tasktpl/internal/model"

// SeedTasks 返回演示用的已完成任务，包含可复用步骤与任务专属步骤。
func SeedTasks() []model.Task {
	return []model.Task{
		{
			ID: "task-1", Title: "客户A官网发布上线", Category: "发布上线",
			Status: "done", Summary: "将客户A定制官网发布到生产环境",
			Fields: []model.TaskField{
				{Key: "env", Label: "目标环境", Value: "production"},
				{Key: "version", Label: "发布版本", Value: "v2.3.1"},
				{Key: "token", Label: "部署令牌", Value: "tok-secret-xxx", Sensitive: true},
			},
			Steps: []model.TaskStep{
				{ID: "s1", Name: "确认发布清单", Detail: "核对版本与变更单",
					Checkpoints: []model.Checkpoint{{ID: "c1", Name: "变更单已审批", Detail: "工单状态为已批准"}}},
				{ID: "s2", Name: "备份当前环境", Detail: "备份数据库与静态资源",
					Checkpoints: []model.Checkpoint{{ID: "c2", Name: "备份可恢复", Detail: "完成一次恢复演练"}}},
				{ID: "s3", Name: "导入客户A专属活动数据", Detail: "一次性导入客户A定制的促销配置",
					TaskSpecific: true, SpecificReason: "仅客户A的一次性促销活动需要"},
				{ID: "s4", Name: "发布后验收", Detail: "执行冒烟用例并通知干系人",
					Checkpoints: []model.Checkpoint{
						{ID: "c3", Name: "核心页面可用", Detail: "首页与登录页返回 200"},
						{ID: "c4", Name: "通知已发送", Detail: "上线通知已发到值班群"},
					}},
			},
			CreatedAt: "2026-11-20T09:00:00Z",
		},
		{
			ID: "task-2", Title: "客户B官网发布上线", Category: "发布上线",
			Status: "done", Summary: "将客户B官网发布到生产环境",
			Fields: []model.TaskField{
				{Key: "env", Label: "目标环境", Value: "production"},
				{Key: "version", Label: "发布版本", Value: "v2.4.0"},
				{Key: "region", Label: "部署区域", Value: "cn-east"},
			},
			Steps: []model.TaskStep{
				{ID: "s1", Name: "确认发布清单", Detail: "核对版本与变更单",
					Checkpoints: []model.Checkpoint{{ID: "c1", Name: "变更单已审批", Detail: "工单状态为已批准"}}},
				{ID: "s2", Name: "备份当前环境", Detail: "备份数据库与静态资源",
					Checkpoints: []model.Checkpoint{{ID: "c2", Name: "备份可恢复", Detail: "完成一次恢复演练"}}},
				{ID: "s3", Name: "配置客户B专属域名", Detail: "本任务临时绑定客户B独有域名",
					TaskSpecific: true, SpecificReason: "客户B独有的域名绑定，不具通用性"},
				{ID: "s4", Name: "发布后验收", Detail: "执行冒烟用例并通知干系人",
					Checkpoints: []model.Checkpoint{
						{ID: "c3", Name: "核心页面可用", Detail: "首页与登录页返回 200"},
						{ID: "c5", Name: "区域访问正常", Detail: "目标区域健康检查通过"},
					}},
			},
			CreatedAt: "2026-11-25T14:00:00Z",
		},
		{
			ID: "task-3", Title: "内部系统季度补丁", Category: "运维补丁",
			Status: "done", Summary: "为内部系统安装季度安全补丁",
			Fields: []model.TaskField{
				{Key: "patchLevel", Label: "补丁级别", Value: "quarterly"},
				{Key: "window", Label: "维护窗口", Value: "周日 02:00-04:00"},
			},
			Steps: []model.TaskStep{
				{ID: "s1", Name: "确认补丁清单", Detail: "核对 CVE 与补丁包",
					Checkpoints: []model.Checkpoint{{ID: "c6", Name: "CVE 已确认", Detail: "高危项全部覆盖"}}},
				{ID: "s2", Name: "备份当前环境", Detail: "备份系统快照",
					Checkpoints: []model.Checkpoint{{ID: "c2", Name: "备份可恢复", Detail: "快照可回滚"}}},
				{ID: "s4", Name: "补丁后验收", Detail: "验证服务并记录结果",
					Checkpoints: []model.Checkpoint{{ID: "c7", Name: "服务健康", Detail: "监控指标恢复基线"}}},
			},
			CreatedAt: "2026-11-28T20:00:00Z",
		},
	}
}

package seed

import "triage/internal/model"

func Teams() []model.Team {
	return []model.Team{
		{
			ID:        "tech",
			Name:      "技术支持组",
			Duty:      "系统故障、接口报错、性能与缺陷处理",
			Capacity:  3,
			Keywords:  []string{"报错", "故障", "崩溃", "接口", "性能", "卡顿", "bug", "登录不上", "无法访问", "超时"},
			Materials: []string{"故障截图或录屏", "复现步骤", "接口请求编号"},
		},
		{
			ID:        "billing",
			Name:      "财务结算组",
			Duty:      "账单、发票、退款与对账问题",
			Capacity:  2,
			Keywords:  []string{"账单", "发票", "退款", "扣费", "对账", "金额", "重复扣款", "报销"},
			Materials: []string{"订单号或账单编号", "支付凭证", "开票抬头信息"},
		},
		{
			ID:        "hr",
			Name:      "人事服务组",
			Duty:      "入职、考勤、薪酬与员工关系",
			Capacity:  2,
			Keywords:  []string{"入职", "考勤", "请假", "薪资", "工资", "社保", "公积金", "离职"},
			Materials: []string{"员工工号", "考勤周期", "相关审批单"},
		},
		{
			ID:        "ops",
			Name:      "运维保障组",
			Duty:      "环境、权限、网络与发布变更",
			Capacity:  2,
			Keywords:  []string{"权限", "网络", "环境", "发布", "部署", "服务器", "VPN", "证书", "配置"},
			Materials: []string{"影响环境与范围", "权限申请单", "变更时间窗口"},
		},
	}
}

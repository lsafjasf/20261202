package onboarding

var positions = []Position{
	{
		Key: "backend", Name: "后端工程师", Department: "技术中心",
		Summary: "账号、研发环境、代码规范与服务发布准备",
		Manager: "周远", Buddy: "顾言", Mentor: "陈序", MentorRole: "技术导师",
		SpecialTitle: "完成服务发布与值班流程演练",
	},
	{
		Key: "frontend", Name: "前端工程师", Department: "技术中心",
		Summary: "账号、设计协作、前端工程与发布流程准备",
		Manager: "周远", Buddy: "唐梨", Mentor: "唐梨", MentorRole: "前端导师",
		SpecialTitle: "完成前端发布与设计走查演练",
	},
	{
		Key: "product", Name: "产品经理", Department: "产品部",
		Summary: "需求评审、数据看板、灰度发布与跨团队协作",
		Manager: "林岚", Buddy: "许知", Mentor: "林岚", MentorRole: "产品导师",
		SpecialTitle: "完成需求评审与灰度发布演练",
	},
	{
		Key: "design", Name: "体验设计师", Department: "设计部",
		Summary: "设计资产、评审机制、交付规范与走查流程",
		Manager: "林岚", Buddy: "沈白", Mentor: "沈白", MentorRole: "设计导师",
		SpecialTitle: "完成设计交付与走查流程演练",
	},
	{
		Key: "operations", Name: "运营专员", Department: "运营部",
		Summary: "后台账号、内容发布、数据复盘与值班机制",
		Manager: "陈岑", Buddy: "叶禾", Mentor: "叶禾", MentorRole: "运营导师",
		SpecialTitle: "完成内容发布与数据复盘演练",
	},
	{
		Key: "sales", Name: "销售顾问", Department: "销售部",
		Summary: "CRM 权限、产品培训、客户交接与合规规范",
		Manager: "韩松", Buddy: "罗可", Mentor: "韩松", MentorRole: "销售导师",
		SpecialTitle: "完成 CRM 与客户交接流程演练",
	},
}

var team = []TeamMember{
	{Name: "林晓", Role: "HRBP", Initials: "LX"},
	{Name: "陈默", Role: "IT 服务台", Initials: "CM"},
	{Name: "宋禾", Role: "信息安全", Initials: "SH"},
	{Name: "程宁", Role: "行政与财务", Initials: "CN"},
	{Name: "周远", Role: "技术负责人", Initials: "ZY"},
	{Name: "顾言", Role: "后端导师", Initials: "GY"},
	{Name: "陈序", Role: "架构师 / 技术导师", Initials: "CX"},
	{Name: "唐梨", Role: "前端导师", Initials: "TL"},
	{Name: "林岚", Role: "产品负责人", Initials: "LL"},
	{Name: "许知", Role: "产品经理", Initials: "XZ"},
	{Name: "沈白", Role: "设计导师", Initials: "SB"},
	{Name: "陈岑", Role: "运营负责人", Initials: "CC"},
	{Name: "叶禾", Role: "运营导师", Initials: "YH"},
	{Name: "韩松", Role: "销售负责人", Initials: "HS"},
	{Name: "罗可", Role: "销售导师", Initials: "LK"},
}

func positionByKey(key string) (Position, bool) {
	for _, position := range positions {
		if position.Key == key {
			return position, true
		}
	}
	return Position{}, false
}

func templatesFor(position Position) []TaskTemplate {
	return []TaskTemplate{
		{
			Key: "documents-contract", Title: "签署劳动合同与保密协议",
			Description: "确认合同信息、签署保密与竞业条款，并归档至员工档案。",
			Category:    CategoryDocuments, Owner: "林晓", OwnerRole: "HRBP",
			OffsetDays: -14,
		},
		{
			Key: "documents-profile", Title: "提交入职资料与银行卡信息",
			Description: "收集身份证、学历证明、紧急联系人与薪资发放信息。",
			Category:    CategoryDocuments, Owner: "林晓", OwnerRole: "HRBP",
			OffsetDays: -10, DependsOn: []string{"documents-contract"},
		},
		{
			Key: "account-sso", Title: "开通企业邮箱与单点登录",
			Description: "创建企业账号，加入部门组织架构并绑定多因素认证。",
			Category:    CategoryAccount, Owner: "陈默", OwnerRole: "IT 服务台",
			OffsetDays: -7,
		},
		{
			Key: "contact-manager", Title: "与直属主管进行入职前沟通",
			Description: "确认岗位目标、试用期计划、首周安排和沟通节奏。",
			Category:    CategoryContact, Owner: position.Manager, OwnerRole: "直属主管",
			OffsetDays: -5, DependsOn: []string{"documents-contract"},
		},
		{
			Key: "account-device", Title: "领取电脑与岗位权限包",
			Description: "准备办公设备，按最小权限原则开通岗位所需的系统权限。",
			Category:    CategoryAccount, Owner: "陈默", OwnerRole: "IT 服务台",
			OffsetDays: -3, DependsOn: []string{"account-sso"},
		},
		{
			Key: "documents-handbook", Title: "阅读员工手册并确认制度",
			Description: "完成考勤、假期、报销、信息安全与行为规范确认。",
			Category:    CategoryDocuments, Owner: "林晓", OwnerRole: "HRBP",
			OffsetDays: -2,
		},
		{
			Key: "training-security", Title: "完成信息安全与合规培训",
			Description: "通过账号安全、数据分级、隐私保护和反舞弊基础培训。",
			Category:    CategoryTraining, Owner: "宋禾", OwnerRole: "信息安全",
			OffsetDays: -2, DependsOn: []string{"account-sso"},
		},
		{
			Key: "contact-buddy", Title: "认识岗位导师与入职伙伴",
			Description: "建立导师关系，领取岗位学习地图和首月成长目标。",
			Category:    CategoryContact, Owner: position.Buddy, OwnerRole: "入职伙伴",
			OffsetDays: -1, DependsOn: []string{"contact-manager"},
		},
		{
			Key: "training-role", Title: "完成岗位基础与团队协作培训",
			Description: "了解团队职责、核心流程、协作工具和岗位关键指标。",
			Category:    CategoryTraining, Owner: position.Mentor, OwnerRole: position.MentorRole,
			OffsetDays: 0, DependsOn: []string{"account-device"},
		},
		{
			Key: "contact-intro", Title: "参加团队见面会并完成自我介绍",
			Description: "与跨职能伙伴建立联系，明确首周沟通对象与协作接口。",
			Category:    CategoryContact, Owner: position.Manager, OwnerRole: "直属主管",
			OffsetDays: 1, DependsOn: []string{"training-security", "contact-buddy"},
		},
		{
			Key: "training-specific-" + position.Key, Title: position.SpecialTitle,
			Description: "在导师陪同下完成一次贴近真实工作的全流程演练并复盘。",
			Category:    CategoryTraining, Owner: position.Mentor, OwnerRole: position.MentorRole,
			OffsetDays: 2, DependsOn: []string{"training-role"},
		},
	}
}

func teamMemberExists(name string) bool {
	for _, member := range team {
		if member.Name == name {
			return true
		}
	}
	return false
}

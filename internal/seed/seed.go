// Package seed 提供首次启动与重置时载入的内置示例表单工作区。
// 该表单刻意包含条件显示与跨字段依赖，用于演示依赖链传播重算。
package seed

import (
	"time"

	"formhelp/internal/model"
)

var seedTime = time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))

func floatPtr(v float64) *float64 { return &v }

func vis(mode string, conds ...model.Condition) *model.Visibility {
	return &model.Visibility{Mode: mode, Conditions: conds}
}

// DefaultState 返回示例工作区：企业开票与交付信息登记表。
func DefaultState() *model.State {
	fields := []*model.Field{
		{
			ID: "customer_type", Label: "客户类型", Type: model.TypeSelect, Order: 1,
			Purpose:      "区分个人客户与企业客户，决定是否需要填写企业名称与开票信息。",
			CommonErrors: "误选个人导致企业名称未填；切换类型后已填内容残留。",
			Rules: model.Rules{Required: true, Options: []model.Option{
				{Value: "personal", Label: "个人"},
				{Value: "enterprise", Label: "企业"},
			}},
		},
		{
			ID: "company_name", Label: "企业名称", Type: model.TypeText, Order: 2,
			Placeholder:  "与营业执照上的全称保持一致",
			Purpose:      "用于合同与发票开具，需与营业执照登记名称完全一致。",
			CommonErrors: "使用简称或错别字；包含“有限公司”被省略；长度超过 50 个字符。",
			Rules: model.Rules{
				Required: true, MinLength: 2, MaxLength: 50,
				VisibleWhen: vis("all", model.Condition{Field: "customer_type", Op: "eq", Value: "enterprise"}),
			},
			Applied: manualCopy(
				"请填写与营业执照完全一致的企业全称，长度不超过 50 个字符，请勿使用简称或错别字。",
				"北京星河示例科技有限公司"),
		},
		{
			ID: "contact_name", Label: "联系人姓名", Type: model.TypeText, Order: 3,
			Purpose:      "用于订单沟通与交付联系，需要填写真实收件负责人。",
			CommonErrors: "只填姓氏（如“王经理”）；填写昵称导致无法联系。",
			Rules:        model.Rules{Required: true, MinLength: 2, MaxLength: 20},
		},
		{
			ID: "contact_phone", Label: "联系手机", Type: model.TypePhone, Order: 4,
			Purpose:      "用于物流与交付通知，需为可接通的中国大陆手机号。",
			CommonErrors: "填写座机或带区号；多填一位或少填一位；包含空格或连字符。",
			Rules: model.Rules{
				Required: true, Pattern: `^1[3-9]\d{9}$`, PatternHint: "11 位大陆手机号",
			},
		},
		{
			ID: "email", Label: "电子邮箱", Type: model.TypeEmail, Order: 5,
			Purpose:      "用于接收订单确认与电子发票，需保证邮箱可正常收信。",
			CommonErrors: "缺少 @ 或域名；使用中文邮箱名；把 QQ 邮箱写成 qq.com 以外后缀。",
			Rules:        model.Rules{Required: true, MaxLength: 60, Pattern: `^[^\s@]+@[^\s@]+\.[^\s@]+$`, PatternHint: "标准邮箱格式，如 name@example.com"},
		},
		{
			ID: "invoice_type", Label: "发票类型", Type: model.TypeSelect, Order: 6,
			Purpose:      "决定开具普通发票还是增值税专用发票，专票需要完整税务与银行信息。",
			CommonErrors: "选错发票类型导致税号、开户行等专票信息缺失；误以为普票也需要税号。",
			Rules: model.Rules{Required: true, Options: []model.Option{
				{Value: "normal", Label: "普通发票"},
				{Value: "special", Label: "增值税专用发票"},
			}},
		},
		{
			ID: "invoice_title", Label: "发票抬头", Type: model.TypeText, Order: 7,
			Purpose:      "发票上的购买方名称，企业发票应与企业名称一致。",
			CommonErrors: "抬头与企业名称不一致；多写“发票”二字；使用个人抬头却选了企业。",
			Rules:        model.Rules{Required: true, MinLength: 2, MaxLength: 100},
		},
		{
			ID: "tax_number", Label: "统一社会信用代码", Type: model.TypeText, Order: 8,
			Placeholder:  "18 位数字与大写字母",
			Purpose:      "增值税专用发票的购买方税务识别号，需与税务登记信息一致。",
			CommonErrors: "误填 15 位旧税号；字母写成小写；混入空格；把容易混淆的 I、O、Z、S、V 写入。",
			Rules: model.Rules{
				Required:    true,
				MaxLength:   18,
				Pattern:     `^[0-9A-HJ-NPQRTUWXY]{18}$`,
				PatternHint: "18 位统一社会信用代码（数字与大写字母，不含 I、O、Z、S、V）",
				VisibleWhen: vis("all", model.Condition{Field: "invoice_type", Op: "eq", Value: "special"}),
			},
			Applied: manualCopy(
				"请填写 18 位统一社会信用代码，需与税务登记信息一致；注意不要填成 15 位旧税号，字母请使用大写且不要带空格。",
				"91110108MA01ABC23X"),
		},
		{
			ID: "bank_name", Label: "开户银行", Type: model.TypeText, Order: 9,
			Purpose:      "增值税专用发票需要填写购买方开户银行名称。",
			CommonErrors: "只写“工行”等简称；缺少支行信息；与银行账号不属同一网点。",
			Rules: model.Rules{
				Required:    true,
				MaxLength:   40,
				VisibleWhen: vis("all", model.Condition{Field: "invoice_type", Op: "eq", Value: "special"}),
			},
		},
		{
			ID: "bank_account", Label: "银行账号", Type: model.TypeText, Order: 10,
			Purpose:      "增值税专用发票需要填写购买方银行账号。",
			CommonErrors: "账号位数不对；混入空格或连字符；填写成银行卡号以外的账户。",
			Rules: model.Rules{
				Required:    true,
				Pattern:     `^\d{8,30}$`,
				PatternHint: "8–30 位数字银行账号",
				VisibleWhen: vis("all", model.Condition{Field: "invoice_type", Op: "eq", Value: "special"}),
			},
		},
		{
			ID: "taxpayer_type", Label: "纳税人身份", Type: model.TypeRadio, Order: 11,
			Purpose:      "用于判断专票税率与抵扣方式，填写税号后才需要选择。",
			CommonErrors: "小规模纳税人误选一般纳税人；未填写税号时无法判断身份。",
			Rules: model.Rules{
				Required: true,
				Options: []model.Option{
					{Value: "general", Label: "一般纳税人"},
					{Value: "small", Label: "小规模纳税人"},
				},
				VisibleWhen: vis("all", model.Condition{Field: "tax_number", Op: "nonempty"}),
			},
		},
		{
			ID: "order_date", Label: "下单日期", Type: model.TypeDate, Order: 12,
			Purpose:      "记录订单提交日期，作为交付日期校验的基准。",
			CommonErrors: "选择了未来日期；格式与系统要求不一致。",
			Rules:        model.Rules{Required: true},
		},
		{
			ID: "delivery_date", Label: "期望交付日期", Type: model.TypeDate, Order: 13,
			Purpose:      "约定交付时间，不能早于下单日期，用于排产与物流安排。",
			CommonErrors: "交付日期早于下单日期；只填月日未填年份。",
			Rules: model.Rules{
				Required: true,
				Cross:    &model.CrossCheck{Type: "gte", Field: "order_date", Message: "期望交付日期不能早于下单日期"},
			},
			Applied: manualCopy(
				"请选择期望交付日期，日期不能早于下单日期，格式为 YYYY-MM-DD；如有紧急需求请在备注中说明。",
				"2026-03-20"),
		},
		{
			ID: "need_contract", Label: "是否需要合同", Type: model.TypeRadio, Order: 14,
			Purpose:      "确认是否需要签署纸质/电子合同，需要时填写合同金额。",
			CommonErrors: "需要合同却选了不需要；金额与合同正文不一致。",
			Rules: model.Rules{Required: true, Options: []model.Option{
				{Value: "yes", Label: "需要"},
				{Value: "no", Label: "不需要"},
			}},
		},
		{
			ID: "contract_amount", Label: "合同金额（元）", Type: model.TypeNumber, Order: 15,
			Purpose:      "合同约定的含税金额，用于合同审批与开票金额核对。",
			CommonErrors: "填入了带千分位逗号的文本；金额为 0 或负数；与合同金额大小写不一致。",
			Rules: model.Rules{
				Required:    true,
				Min:         floatPtr(0.01),
				Max:         floatPtr(10000000),
				VisibleWhen: vis("all", model.Condition{Field: "need_contract", Op: "eq", Value: "yes"}),
			},
		},
		{
			ID: "remark", Label: "备注", Type: model.TypeTextarea, Order: 16,
			Purpose:      "补充其他需要说明的交付、开票或联系方式信息。",
			CommonErrors: "把关键要求写在备注但未通知客服；内容超过 200 字被截断。",
			Rules:        model.Rules{Required: false, MaxLength: 200},
		},
	}
	for _, f := range fields {
		f.CreatedAt = seedTime
		f.UpdatedAt = seedTime
	}
	return &model.State{
		FormTitle: "企业开票与交付信息登记",
		Fields:    fields,
		Events:    []model.Event{},
		Seq:       0,
		Version:   1,
		UpdatedAt: seedTime,
	}
}

func manualCopy(help, example string) *model.Copy {
	return &model.Copy{
		Help: help, Example: example, Origin: "manual",
		Revision: 1, UpdatedAt: seedTime,
	}
}

package main

import (
	"strings"
	"unicode/utf8"
)

type MockModel struct{}

type questionBank struct {
	AssessmentPoint string
	Variants        []DraftQuestion
}

func (MockModel) Generate(competency Competency, experience string, ordinal int) DraftQuestion {
	bank := bankFor(competency)
	if ordinal < 0 {
		ordinal = 0
	}
	draft := bank.Variants[ordinal%len(bank.Variants)]
	draft.AssessmentPoint = bank.AssessmentPoint
	draft.FollowUps = append([]string(nil), draft.FollowUps...)
	if followUp := experienceFollowUp(experience); followUp != "" {
		draft.FollowUps = append([]string{followUp}, draft.FollowUps...)
	}
	return draft
}

func (MockModel) VariantCount(competency Competency) int {
	return len(bankFor(competency).Variants)
}

func bankFor(competency Competency) questionBank {
	text := strings.ToLower(competency.Name + " " + competency.Description)
	switch {
	case containsAny(text, "数据", "指标", "增长", "实验", "分析"):
		return questionBank{
			AssessmentPoint: "数据判断与证据意识",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次你通过数据发现业务问题并推动改变的经过。你看到了什么信号，做了哪些验证？",
					FollowUps: []string{
						"你如何排除数据口径或样本偏差带来的误判？",
						"你的判断最终带来了什么可量化或不可量化的变化？",
						"如果当时没有足够的数据，你会怎样降低决策风险？",
					},
				},
				{
					Text: "请分享一次你需要在多个指标之间做取舍的经历。当时为什么这样取舍，结果如何？",
					FollowUps: []string{
						"你如何判断哪个指标更接近真实用户价值？",
						"取舍之后出现了哪些你没有预料到的副作用？",
						"复盘时，你会调整哪一条判断标准？",
					},
				},
				{
					Text: "请举一个你主导设计指标或实验来验证假设的例子。你如何定义成功与失败？",
					FollowUps: []string{
						"你如何避免只寻找支持自己观点的数据？",
						"实验结果不符合预期时，你做了什么？",
						"这套判断方法后来被复用到哪些场景？",
					},
				},
			},
		}
	case containsAny(text, "用户", "洞察", "调研", "需求", "客户"):
		return questionBank{
			AssessmentPoint: "用户理解与需求辨别",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次你从零散的用户反馈中识别出关键需求的经历。你如何确认那不是少数人的声音？",
					FollowUps: []string{
						"你用了哪些方法区分用户表达的需求和真实动机？",
						"哪些证据让你决定调整原有判断？",
						"这个洞察最后如何影响了产品或服务决策？",
					},
				},
				{
					Text: "请举一个用户诉求与业务目标发生冲突的例子。你如何理解问题并推动团队做出选择？",
					FollowUps: []string{
						"你找了哪些不同角色的用户来验证判断？",
						"你如何向团队说明取舍依据？",
						"如果只能保留一个用户价值点，你会保留什么，为什么？",
					},
				},
				{
					Text: "请分享一次你的用户假设被事实推翻的经历。你如何发现错误，又如何调整后续行动？",
					FollowUps: []string{
						"最初是什么让你相信那个假设成立？",
						"你如何避免沉没成本影响判断？",
						"这次经历改变了你后来做用户研究的方式吗？",
					},
				},
			},
		}
	case containsAny(text, "协作", "沟通", "团队", "影响", "跨部门"):
		return questionBank{
			AssessmentPoint: "协作影响力与冲突处理",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次你需要在目标或资源不一致的情况下推动多个团队协作的经历。当时分歧是什么，你具体做了什么？",
					FollowUps: []string{
						"你最先对齐了哪些人，如何确认对方真正达成共识？",
						"遇到不配合时，你采取了哪些不同做法？",
						"如果重来一次，你会怎样更早发现协作风险？",
					},
				},
				{
					Text: "请分享一次你通过影响没有直接汇报关系的同事来推进工作的经历。你依靠什么建立信任？",
					FollowUps: []string{
						"你如何理解对方真正关心的是什么？",
						"当你的优先级和对方冲突时，你怎样处理？",
						"这段合作关系后来留下了什么长期影响？",
					},
				},
				{
					Text: "请举一个团队对优先级判断不一致、由你亲自协调并推动决策的例子。你如何让讨论回到共同目标？",
					FollowUps: []string{
						"你提供了哪些事实或框架帮助团队决策？",
						"有人仍然不认同时，你如何处理？",
						"最终结果如何，团队从中学到了什么？",
					},
				},
			},
		}
	case containsAny(text, "推进", "交付", "项目", "执行", "上线"):
		return questionBank{
			AssessmentPoint: "目标推进与风险控制",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次项目在截止时间前出现重大风险的经历。你如何识别风险、调整计划并保证结果？",
					FollowUps: []string{
						"你最早在什么信号出现时意识到风险？",
						"你如何向相关方同步取舍和影响？",
						"如果风险无法完全消除，你保留了哪些底线？",
					},
				},
				{
					Text: "请分享一次你同时推进多项高优先级工作的经历。你如何安排顺序，并处理被延后的一方？",
					FollowUps: []string{
						"你用什么标准判断优先级？",
						"你如何确保被延后的工作不会彻底失控？",
						"最终有没有出现你低估的成本？",
					},
				},
				{
					Text: "请举一个跨团队依赖导致交付受阻的例子。你如何推动问题解决，而不是只做进度同步？",
					FollowUps: []string{
						"你为清除阻塞具体承担了什么责任？",
						"你如何判断何时需要升级问题？",
						"这次经历后你建立了什么机制？",
					},
				},
			},
		}
	case containsAny(text, "领导", "管理", "带团队", "培养", "激励"):
		return questionBank{
			AssessmentPoint: "团队领导与人才发展",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次团队成员表现持续低于预期的经历。你如何判断原因并采取行动？",
					FollowUps: []string{
						"你如何区分能力问题、意愿问题和环境问题？",
						"你给过哪些具体反馈，对方如何回应？",
						"如果改进没有发生，你做了什么决定？",
					},
				},
				{
					Text: "请分享一次团队面临变化或压力时，你如何稳定状态并重新聚焦目标的经历。",
					FollowUps: []string{
						"你如何了解团队真实的担忧？",
						"你做了哪些取舍来保护团队的执行力？",
						"团队事后如何评价这段经历？",
					},
				},
				{
					Text: "请举一个你帮助成员突破成长瓶颈的例子。你如何识别潜力并设计成长机会？",
					FollowUps: []string{
						"你如何确认自己的判断不是主观偏好？",
						"你提供了哪些可执行的反馈或资源？",
						"最终成长结果如何衡量？",
					},
				},
			},
		}
	case containsAny(text, "问题", "解决", "分析", "决策"):
		return questionBank{
			AssessmentPoint: "问题拆解与决策质量",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次你面对信息不完整、目标又比较模糊的问题时，如何拆解并推进解决的过程。",
					FollowUps: []string{
						"你如何界定问题边界，排除了哪些错误方向？",
						"你做了哪些低成本验证来减少不确定性？",
						"决策结果与预期不一致时，你如何复盘？",
					},
				},
				{
					Text: "请分享一次多个方案各有明显代价、你需要做关键决策的经历。你如何比较并最终选择？",
					FollowUps: []string{
						"你用了哪些判断标准，哪个标准权重最高？",
						"你如何让关键相关方接受这个选择？",
						"事后看，哪个代价被低估了？",
					},
				},
				{
					Text: "请举一个你解决了反复出现的问题、而不只是处理表面现象的例子。你如何找到根因？",
					FollowUps: []string{
						"你用什么证据确认根因成立？",
						"方案上线后，你如何验证问题没有复发？",
						"你沉淀了哪些机制或方法？",
					},
				},
			},
		}
	default:
		return questionBank{
			AssessmentPoint: "行为证据与复盘能力",
			Variants: []DraftQuestion{
				{
					Text: "请讲述一次你在该能力上做出关键贡献的具体经历。当时的情境、你的行动和结果分别是什么？",
					FollowUps: []string{
						"哪些行动是你亲自推动的，而不是团队共同完成的？",
						"你遇到过什么阻力，如何调整？",
						"这件事让你后来改变了什么做法？",
					},
				},
				{
					Text: "请分享一次你在这项能力上判断失误或结果不理想的经历。你如何面对并修正？",
					FollowUps: []string{
						"你最早在什么时候意识到判断有问题？",
						"你向谁承认了问题，如何承担影响？",
						"如果没有这次经历，你后来可能重复什么错误？",
					},
				},
				{
					Text: "请举一个别人对你的这项能力评价与自我认知不一致的例子。你如何验证并调整？",
					FollowUps: []string{
						"你收集了哪些不同视角的反馈？",
						"哪个反馈最出乎意料，为什么？",
						"你如何判断改进是否真的发生？",
					},
				},
			},
		}
	}
}

func containsAny(text string, values ...string) bool {
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

func experienceFollowUp(experience string) string {
	snippet := compactExcerpt(experience, 54)
	if snippet == "" {
		return ""
	}
	experience = strings.ToLower(experience)
	switch {
	case containsAny(experience, "失败", "挫折", "没有达到", "不理想"):
		return "回到你提到的「" + snippet + "」：当时最关键的失误是什么？你如何避免类似问题再次发生？"
	case containsAny(experience, "数据", "指标", "实验", "增长"):
		return "结合你提到的「" + snippet + "」：你当时依据哪些指标做判断，结果是否支持原假设？"
	case containsAny(experience, "协作", "跨部门", "团队"):
		return "结合你提到的「" + snippet + "」：你在其中具体影响了谁、做了哪些关键动作？"
	default:
		return "结合你提到的「" + snippet + "」：请说明当时你本人承担的角色、关键动作和最终结果。"
	}
}

func compactExcerpt(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}

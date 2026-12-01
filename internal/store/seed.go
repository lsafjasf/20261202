package store

import (
	"time"

	"contentapproval/internal/ai"
	"contentapproval/internal/model"
)

// SeedDB 构造开箱即用的演示库：
//   - art-demo-001：已退回，含两条跨版本段落锚点意见，编辑已在退回后修改正文；
//   - art-demo-002：待审阅，已生成 Mock AI 摘要/修改清单/问题位置；
//   - art-demo-003：已通过，完整保留 补充→修改→再提交→通过 的版本链。
func SeedDB() *model.DB {
	return &model.DB{Seq: 100, Articles: []*model.Article{seedReturnedArticle(), seedSubmittedArticle(), seedApprovedArticle()}}
}

func seedP(id, text string) model.Paragraph { return model.Paragraph{ID: id, Text: text} }

func seedTime(hoursAgo float64) time.Time {
	return time.Now().Add(-time.Duration(hoursAgo * float64(time.Hour)))
}

func seedVersion(no, rev int, kind, author, note string, hoursAgo float64, title string, ps []model.Paragraph, basedOn ...int) model.Version {
	v := model.Version{
		No: no, Revision: int64(rev), Kind: kind, Title: title,
		Paragraphs: ps, Note: note, Author: author, CreatedAt: seedTime(hoursAgo),
	}
	if len(basedOn) > 0 {
		v.BasedOn = basedOn[0]
	}
	return v
}

func seedReturnedArticle() *model.Article {
	title := "一刻钟便民生活圈：从“有没有”到“好不好”"
	p1 := seedP("p1", "一刻钟便民生活圈，指的是居民步行一刻钟范围内，能够满足日常购物、餐饮、维修、家政等基本生活需求的社区服务网络。近年来，商务部等部门先后公布多批试点城市，推动便民商业设施进社区。")
	p2Now := seedP("p2", "在试点城市，连锁便利店、社区食堂、智慧菜场等业态加快布局。不少街道通过盘活闲置用房，引入修鞋、配钥匙、裁缝等“小修小补”点位，社区服务的可达性明显提升。")
	p2Old := seedP("p2", "在试点城市，连锁便利店、社区食堂、智慧菜场等业态加快布局，社区服务的可达性明显提升。")
	p3Old := seedP("p3", "但部分社区便民网点数量不足，居民反映买菜难、修鞋难等问题依然存在，服务质量参差不齐。")
	p3V3 := seedP("p3", "但调研中也发现，部分老旧小区的服务设施仍有短板：便民网点数量不足、业态分布不均，居民“买菜难、修鞋难”的反映仍然集中。部分点位营业时间与上班族作息不匹配，夜间服务供给偏少。")
	p3Now := seedP("p3", "但调研中也发现，部分老旧小区的服务设施仍有短板：便民网点数量不足、业态分布不均，居民“买菜难、修鞋难”的反映仍然存在。部分点位营业时间与上班族作息不匹配，夜间服务供给偏少。")
	p4Old := seedP("p4", "部分社区已经探索出一些好的做法，具体案例和数据待补充。")
	p4Now := seedP("p4", "案例方面，杭州市拱墅区某社区引入社区食堂后，日均服务老人超过 300 人次；成都市武侯区通过“一盘棋”统筹，新增便民点位 47 个。更多社区案例与数据待补充。")
	p5Old := seedP("p5", "下一步，建议加强统筹，完善便民设施布局。")
	p5Now := seedP("p5", "下一步，建议以社区为单位开展需求摸排，建立“一社区一清单”；同时通过租金补贴、流量扶持等方式，稳定便民业态经营预期，鼓励连锁企业与个体商户共同参与。")
	p6 := seedP("p6", "便民生活圈建设的核心，不是简单增加网点数量，而是让服务真正嵌入居民日常。唯有以需求为导向、以数据为依据，才能把“一刻钟”做成群众满意的“幸福圈”。")

	v1 := seedVersion(1, 1, model.VersionCreate, "林岚", "创建初稿", 72, title,
		[]model.Paragraph{p1, p2Old, p3Old, p4Old, p5Old, p6})
	v2 := seedVersion(2, 2, model.VersionSave, "林岚", "补充业态细节与对策建议", 48, title,
		[]model.Paragraph{p1, p2Now, p3Old, p4Old, p5Now, p6})
	v3 := seedVersion(3, 3, model.VersionSubmit, "林岚", "提交审阅", 24, title,
		[]model.Paragraph{p1, p2Now, p3V3, p4Now, p5Now, p6})
	v4 := seedVersion(4, 5, model.VersionSave, "林岚", "根据退回意见调整第 3 段表述（调研数据仍在补充）", 2, title,
		[]model.Paragraph{p1, p2Now, p3Now, p4Now, p5Now, p6})

	analysisV3 := ai.Analyze(v3, &v2)

	review := model.Review{
		ID: "rev-demo-001", Action: model.ActionReturn, Reviewer: "周明",
		Comment:   "选题有现实意义，AI 摘要与修改清单清晰。但第 3 段对问题的判断缺少调研数据支撑，第 4 段案例数量不足且仍有“待补充”占位。请补充样本量、覆盖率等数据与至少一个完整案例后重新提交；旧版本与本条意见都会保留。",
		VersionNo: 3, Revision: 4, CreatedAt: seedTime(20),
		Anchors: []model.Anchor{
			{ID: "anc-demo-001a", ParagraphID: "p3", Quote: "买菜难、修鞋难",
				Note: "此处结论需要数据支撑：请补充调研社区数量、访谈样本量或网点覆盖率。", CreatedAt: seedTime(20)},
			{ID: "anc-demo-001b", ParagraphID: "p4", Quote: "更多社区案例与数据待补充",
				Note: "占位内容不能随稿提交：请替换为完整案例、发生时间与数据来源。", CreatedAt: seedTime(20)},
		},
	}

	return &model.Article{
		ID: "art-demo-001", Title: title,
		Paragraphs: []model.Paragraph{p1, p2Now, p3Now, p4Now, p5Now, p6},
		Status:     model.StatusReturned, Owner: "林岚",
		Revision: 5, VersionNo: 4,
		Versions:  []model.Version{v1, v2, v3, v4},
		Reviews:   []model.Review{review},
		Analyses:  map[string]model.Analysis{"3": analysisV3},
		CreatedAt: seedTime(72), UpdatedAt: seedTime(2),
	}
}

func seedSubmittedArticle() *model.Article {
	title := "社区食堂运营现状调查：可持续性仍是关键考题"
	q1Old := seedP("q1", "社区食堂是面向居民的餐饮设施，近年来发展很快，很多地方都在建设。")
	q2Old := seedP("q2", "我们走访了一些社区食堂，发现它们普遍依靠补贴运营。")
	q3Old := seedP("q3", "社区食堂运营压力较大。")
	q4Old := seedP("q4", "部分社区食堂探索了新的经营模式。")
	q5Old := seedP("q5", "社区食堂需要持续改进。")

	q1 := seedP("q1", "社区食堂是面向居民尤其是老年群体的普惠餐饮设施。据公开报道，全国已有大量社区食堂投入运营，成为养老服务体系的重要组成部分。")
	q2 := seedP("q2", "我们走访了 3 个街道的 6 家社区食堂，发现多数食堂依靠租金减免和政府补贴维持运营。某食堂负责人表示，目前每餐补贴标准为【待核实】，具体金额需要向街道确认。")
	q3 := seedP("q3", "运营端的压力首先来自成本结构。社区食堂的食材采购、人工、水电和燃气支出刚性较强，而餐费定价受普惠定位限制，难以随成本同步上调。多数食堂早餐品类少、毛利薄，午餐依赖老年助餐补贴，晚餐需求不稳定；为控制成本，部分食堂压缩了厨师团队或减少菜品频次，反而影响就餐体验，形成“越省越没人来”的循环。此外，场地多为街道闲置用房，租金减免政策通常一年一签，经营者对长期投入仍有顾虑。")
	q4 := seedP("q4", "在杭州、上海等地，部分社区食堂通过“中央厨房+社区配送”模式降低成本，也有食堂尝试叠加老年助餐、亲子餐等业态。但盈利仍是普遍难题，TODO 补充具体盈亏平衡数据与典型门店财务样本。")
	q5V2 := seedP("q5", "社区食堂要走得远，需要在补贴机制、菜品定价、服务时段和运营主体之间找到平衡。建议建立定期评估机制，让补贴精准流向真正需要助餐服务的人群，同时鼓励社会力量参与运营。")
	q5V3 := seedP("q5", "社区食堂要走得远，需要在补贴机制、菜品定价、服务时段和运营主体之间找到平衡。建议建立定期评估机制，公开补贴与就餐数据，让补贴精准流向真正需要助餐服务的人群，同时鼓励社会力量参与运营。")

	v1 := seedVersion(1, 1, model.VersionCreate, "陈默", "创建初稿", 30, title,
		[]model.Paragraph{q1Old, q2Old, q3Old, q4Old, q5Old})
	v2 := seedVersion(2, 2, model.VersionSave, "陈默", "补充走访情况与运营细节", 12, title,
		[]model.Paragraph{q1, q2, q3, q4, q5V2})
	v3 := seedVersion(3, 3, model.VersionSubmit, "陈默", "提交审阅", 1, title,
		[]model.Paragraph{q1, q2, q3, q4, q5V3})

	analysisV3 := ai.Analyze(v3, &v2)
	return &model.Article{
		ID: "art-demo-002", Title: title,
		Paragraphs: []model.Paragraph{q1, q2, q3, q4, q5V3},
		Status:     model.StatusSubmitted, Owner: "陈默",
		Revision: 3, VersionNo: 3,
		Versions:  []model.Version{v1, v2, v3},
		Reviews:   []model.Review{},
		Analyses:  map[string]model.Analysis{"3": analysisV3},
		CreatedAt: seedTime(30), UpdatedAt: seedTime(1),
	}
}

func seedApprovedArticle() *model.Article {
	title := "数字遗产：账号、数据与“身后事”的法律边界"
	r1 := seedP("r1", "随着互联网服务深度嵌入生活，个人账号、照片、聊天记录与虚拟财产在用户身故后的处理，成为无法回避的法律与伦理问题。")
	r2V2 := seedP("r2", "各平台服务协议通常约定账号仅限本人使用、不得继承，但对身故后家属如何申请查阅或注销，规则宽严不一。账号继承的约定并不一致，需要结合平台条款与法律规定具体分析。")
	r2V4 := seedP("r2", "各平台服务协议通常约定账号仅限本人使用、不得继承，但对身故后家属如何申请查阅或注销，规则宽严不一。我们对比了微信、支付宝、苹果等平台的公开规则：有的支持家属凭死亡证明与亲属关系证明申请账号注销或数据导出，有的仅提供有限的 memorial 账号处理。账号继承的约定并不一致，需要结合平台条款与《个人信息保护法》关于死者个人信息保护的规定具体分析。")
	r3 := seedP("r3", "从法律性质看，账号本身的使用权与账号承载的数据、虚拟财产应区分讨论：前者受服务协议约束，后者可能包含人格利益与财产权益，可由继承人依法主张。")
	r4V2 := seedP("r4", "对用户而言，提前梳理账号清单、妥善保管重要数据的备份方式，并通过遗嘱或可信联系人安排数字遗产，是当下可行的风险防范手段。")
	r4V4 := seedP("r4", "对用户而言，提前梳理账号清单、妥善保管重要数据的备份方式，并通过遗嘱或可信联系人安排数字遗产，是当下可行的风险防范手段。建议平台以更透明的方式公开身故处理流程，降低家属的举证与沟通成本。")

	v1 := seedVersion(1, 1, model.VersionCreate, "苏晴", "创建初稿", 90, title,
		[]model.Paragraph{r1, seedP("r2", "平台协议对账号继承多有保留，具体规则尚不清晰。"), r3, r4V2})
	v2 := seedVersion(2, 2, model.VersionSubmit, "苏晴", "提交审阅", 70, title,
		[]model.Paragraph{r1, r2V2, r3, r4V2})
	v3 := seedVersion(3, 4, model.VersionSave, "苏晴", "按补充意见整理平台规则对比", 40, title,
		[]model.Paragraph{r1, r2V4, r3, r4V2})
	v4 := seedVersion(4, 5, model.VersionSubmit, "苏晴", "补充法律依据后重新提交", 30, title,
		[]model.Paragraph{r1, r2V4, r3, r4V4})

	analysisV2 := ai.Analyze(v2, &v1)
	analysisV4 := ai.Analyze(v4, &v3)

	review1 := model.Review{
		ID: "rev-demo-003a", Action: model.ActionSupplement, Reviewer: "周明",
		Comment:   "选题有价值，但平台协议部分只写了原则，缺少主流平台条款的具体对比。请补充微信、支付宝、苹果等账号的继承/注销规则对照表，并注明法律依据。",
		VersionNo: 2, Revision: 3, CreatedAt: seedTime(66),
		Anchors: []model.Anchor{{
			ID: "anc-demo-003a", ParagraphID: "r2", Quote: "账号继承的约定并不一致",
			Note: "这里需要平台规则对照表支撑，不能只做概括表述。", CreatedAt: seedTime(66),
		}},
	}
	review2 := model.Review{
		ID: "rev-demo-003b", Action: model.ActionApprove, Reviewer: "周明",
		Comment:   "已补充主流平台规则对照与《个人信息保护法》相关依据，上一轮锚点意见均已回应，版本链完整，同意通过。",
		VersionNo: 4, Revision: 6, CreatedAt: seedTime(28), Anchors: []model.Anchor{},
	}

	return &model.Article{
		ID: "art-demo-003", Title: title,
		Paragraphs: []model.Paragraph{r1, r2V4, r3, r4V4},
		Status:     model.StatusApproved, Owner: "苏晴",
		Revision: 6, VersionNo: 4,
		Versions:  []model.Version{v1, v2, v3, v4},
		Reviews:   []model.Review{review1, review2},
		Analyses:  map[string]model.Analysis{"2": analysisV2, "4": analysisV4},
		CreatedAt: seedTime(90), UpdatedAt: seedTime(28),
	}
}

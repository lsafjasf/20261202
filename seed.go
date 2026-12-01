package main

import "time"

// seedStore 首次启动时生成示例题目与默认评分规则。
func seedStore() Store {
	questions := []Question{
		{
			ID:     "q1",
			Title:  "光合作用",
			Prompt: "请简述光合作用的主要过程，并说明其发生的场所。",
			ReferenceAnswer: "光合作用分为光反应和暗反应两个阶段。光反应在类囊体薄膜上进行，" +
				"将光能转化为 ATP 和 NADPH；暗反应在叶绿体基质中进行，利用 CO2 合成有机物。",
			WrongPhrases: []string{"线粒体", "呼吸作用产生氧气"},
			KeyPoints: []KeyPoint{
				{
					ID:       "kp1",
					Text:     "说明光反应阶段及场所（类囊体薄膜）",
					Keywords: []string{"光反应", "类囊体"},
					Hint:     "想一想：光能被捕获的第一步发生在哪里？涉及哪种膜结构？",
					Section:  "必修一 第5章第4节 ·「光反应阶段」",
				},
				{
					ID:       "kp2",
					Text:     "说明暗反应阶段及场所（叶绿体基质）",
					Keywords: []string{"暗反应", "基质"},
					Hint:     "CO2 是在哪里被固定并合成有机物的？",
					Section:  "必修一 第5章第4节 ·「暗反应阶段」",
				},
				{
					ID:       "kp3",
					Text:     "提到能量或物质的转化产物（ATP / NADPH / 有机物）",
					Keywords: []string{"atp", "nadph", "有机物"},
					Hint:     "光反应的产物有哪些？它们如何被暗反应利用？",
					Section:  "必修一 第5章第4节 ·「能量转化」",
				},
			},
		},
		{
			ID:     "q2",
			Title:  "牛顿第二定律",
			Prompt: "写出牛顿第二定律的表达式，并说明各物理量的含义。",
			ReferenceAnswer: "F = ma。F 表示物体所受合外力，m 表示物体质量，a 表示加速度，" +
				"加速度方向与合外力方向相同。",
			WrongPhrases: []string{"f=mv", "速度与力成正比"},
			KeyPoints: []KeyPoint{
				{
					ID:       "kp1",
					Text:     "写出表达式 F = ma",
					Keywords: []string{"f=ma", "f = ma"},
					Hint:     "合外力、质量、加速度三者之间是什么关系？",
					Section:  "必修一 第4章第3节 ·「牛顿第二定律表达式」",
				},
				{
					ID:       "kp2",
					Text:     "说明 F 是合外力",
					Keywords: []string{"合外力", "合力"},
					Hint:     "F 指的是某一个力，还是所有力的矢量和？",
					Section:  "必修一 第4章第3节 ·「合外力的含义」",
				},
				{
					ID:       "kp3",
					Text:     "说明加速度方向与合外力方向一致",
					Keywords: []string{"方向"},
					Hint:     "加速度的方向由什么决定？",
					Section:  "必修一 第4章第3节 ·「矢量性」",
				},
			},
		},
	}
	rules := map[string]ScoringRule{}
	for _, q := range questions {
		points := make([]RulePoint, 0, len(q.KeyPoints))
		for _, kp := range q.KeyPoints {
			points = append(points, RulePoint{KeyPointID: kp.ID, Weight: 10})
		}
		rules[q.ID] = ScoringRule{
			QuestionID: q.ID,
			Version:    1,
			Points:     points,
			UpdatedAt:  time.Now(),
		}
	}
	return Store{
		Questions:   questions,
		Rules:       rules,
		Submissions: []Submission{},
		Feedbacks:   []Feedback{},
	}
}

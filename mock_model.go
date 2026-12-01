package main

import (
	"fmt"
	"regexp"
	"strings"
)

type mockModel struct{}

func (m mockModel) Generate(input JobInput, versionID, versionName string) []*Section {
	sections := make([]*Section, 0, len(input.Responsibilities)+len(input.Skills)+3)
	locale := input.Locale
	if locale == "" {
		locale = "zh-CN"
	}
	zh := locale != "en-US"
	title := input.Title
	team := trimSpace(input.TeamBackground)
	if team == "" {
		if zh {
			team = "产品研发团队"
		} else {
			team = "the product engineering team"
		}
	}

	summary := fmt.Sprintf("%s 将加入%s。该岗位围绕核心业务目标交付可衡量的结果，并与产品、设计和工程伙伴紧密协作。", title, team)
	if !zh {
		summary = fmt.Sprintf("As %s, you will join %s. You will deliver measurable outcomes for core business goals and work closely with product, design, and engineering partners.", withArticle(title), team)
	}
	sections = append(sections, generatedSection("summary", "summary", heading("summary", zh), summary, versionID, versionName, "岗位与团队背景"))

	for i, responsibility := range input.Responsibilities {
		text := responsibilityText(responsibility, zh)
		sectionID := fmt.Sprintf("resp-%d", i+1)
		sections = append(sections, generatedSection(sectionID, "responsibility", heading("responsibility", zh), text, versionID, versionName, fmt.Sprintf("输入职责 #%d", i+1)))
	}
	for i, skill := range input.Skills {
		text := skillText(skill, zh)
		sectionID := fmt.Sprintf("skill-%d", i+1)
		sections = append(sections, generatedSection(sectionID, "skill", heading("skill", zh), text, versionID, versionName, fmt.Sprintf("输入技能 #%d", i+1)))
	}
	sections = append(sections, generatedSection("team", "team", heading("team", zh), team, versionID, versionName, "团队背景"))
	return sections
}

func generatedSection(id, sectionType, headingText, text, versionID, versionName, inputLabel string) *Section {
	timestamp := now()
	return &Section{
		ID:      id,
		Type:    sectionType,
		Heading: headingText,
		Text:    text,
		Source: Source{
			Kind:  kindMock,
			Ref:   inputLabel,
			Label: "本地 mock 生成",
		},
		Provenance: []Provenance{{
			VersionID:   versionID,
			VersionName: versionName,
			ClauseID:    id,
			Kind:        kindMock,
			Label:       inputLabel,
			At:          timestamp,
		}},
	}
}

func heading(kind string, zh bool) string {
	if zh {
		switch kind {
		case "summary":
			return "岗位概述"
		case "responsibility":
			return "岗位职责"
		case "skill":
			return "任职要求"
		case "team":
			return "团队背景"
		}
		return "岗位说明"
	}
	switch kind {
	case "summary":
		return "Role overview"
	case "responsibility":
		return "Responsibilities"
	case "skill":
		return "Requirements"
	case "team":
		return "Team context"
	}
	return "Job description"
}

func responsibilityText(value string, zh bool) string {
	value = trimSpace(value)
	if !zh {
		return localizeText(value)
	}
	prefixes := []string{"负责", "参与", "推动", "设计", "开发", "维护", "搭建", "构建", "主导", "协同", "制定", "交付", "组织", "优化"}
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return value
		}
	}
	return "负责" + value
}

func skillText(value string, zh bool) string {
	value = trimSpace(value)
	if !zh {
		return localizeText(value)
	}
	prefixes := []string{"熟悉", "掌握", "了解", "精通", "具备", "能够", "有", "擅长", "本科", "硕士", "3", "5", "8"}
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return value
		}
	}
	return "熟悉" + value
}

func withArticle(value string) string {
	value = trimSpace(value)
	if value == "" {
		return "the role"
	}
	first := strings.ToLower(value[:1])
	if strings.Contains("aeiou", first) {
		return "an " + value
	}
	return "a " + value
}

var localizePairs = []struct {
	zh string
	en string
}{
	{"岗位概述", "Role overview"},
	{"岗位职责", "Responsibilities"},
	{"任职要求", "Requirements"},
	{"团队背景", "Team context"},
	{"高级后端工程师", "Senior Backend Engineer"},
	{"资深", "Staff "},
	{"高级", "Senior "},
	{"后端", "Backend "},
	{"前端", "Frontend "},
	{"工程师", "Engineer"},
	{"经理", "Manager"},
	{"核心交易服务", "core trading services"},
	{"交易服务", "trading services"},
	{"支付平台研发团队", "the payment platform engineering team"},
	{"面向全球商户的清算与结算能力", "clearing and settlement capabilities for global merchants"},
	{"跨团队技术方案评审并推动落地", "cross-team technical reviews and drive execution"},
	{"架构设计与开发", "architecture design and development"},
	{"系统稳定性和性能", "system stability and performance"},
	{"稳定性和性能", "stability and performance"},
	{"系统性能和稳定性", "system performance and stability"},
	{"持续开发与优化", "continuous development and optimization"},
	{"消息队列", "message queues"},
	{"工程实践", "engineering practices"},
	{"团队协作能力", "team collaboration skills"},
	{"服务开发", "service development"},
	{"等相关技术", "and related technologies"},
	{"并与产品、设计和工程伙伴紧密协作", "and collaborate closely with product, design, and engineering partners"},
	{"，保障", ", ensuring "},
	{"，提升", ", improving "},
	{"清算与结算", "clearing and settlement"},
	{"全球商户", "global merchants"},
	{"，负责", ", responsible for "},
	{"稳定性", "stability"},
	{"性能", "performance"},
	{"持续", "continuous "},
	{"保障", "ensuring "},
	{"提升", "improving "},
	{"将加入", " will join "},
	{"该岗位围绕", "The role focuses on "},
	{"核心业务目标交付可衡量的结果", "delivering measurable outcomes for core business goals"},
	{"负责", "Own "},
	{"参与", "Contribute to "},
	{"推动", "Drive "},
	{"搭建", "Build "},
	{"构建", "Build "},
	{"设计", "Design "},
	{"开发", "Develop "},
	{"维护", "Maintain "},
	{"优化", "Improve "},
	{"协同", "Coordinate "},
	{"交付", "Deliver "},
	{"熟悉", "Working knowledge of "},
	{"掌握", "Hands-on experience with "},
	{"了解", "Understanding of "},
	{"精通", "Deep expertise in "},
	{"具备", "Demonstrated "},
	{"能够", "Ability to "},
	{"擅长", "Strong at "},
	{"良好的", "Strong "},
	{"优秀的", "Excellent "},
	{"较强的", "Solid "},
	{"沟通能力", "communication skills"},
	{"协作能力", "collaboration skills"},
	{"工作经验", "work experience"},
	{"开发经验", "development experience"},
	{"服务", "services"},
	{"系统", "systems"},
	{"平台", "platforms"},
	{"数据", "data"},
	{"性能", "performance"},
	{"质量", "quality"},
	{"需求", "requirements"},
	{"用户", "users"},
	{"团队", "team"},
	{"项目", "projects"},
	{"优先", "is a plus"},
	{"和", " and "},
	{"的", " "},
	{"以及", "and"},
	{"并且", "and"},
	{"相关", "related "},
	{"等", " and similar areas"},
	{"。", ". "},
	{"，", ", "},
	{"、", ", "},
}

func localizeText(value string) string {
	result := trimSpace(value)
	if result == "" {
		return ""
	}
	if !regexp.MustCompile(`[\p{Han}]`).MatchString(result) {
		return result
	}
	for _, pair := range localizePairs {
		result = strings.ReplaceAll(result, pair.zh, pair.en)
	}
	result = strings.Join(strings.Fields(result), " ")
	result = strings.TrimSpace(result)
	if result != "" && result[0] >= 'a' && result[0] <= 'z' {
		result = strings.ToUpper(result[:1]) + result[1:]
	}
	return result
}

func seedJob() *Job {
	input := JobInput{
		Title: "高级后端工程师",
		Responsibilities: []string{
			"负责核心交易服务的架构设计与开发，保障系统稳定性和性能",
			"负责交易服务的持续开发与优化，提升系统性能和稳定性",
			"参与跨团队技术方案评审并推动落地",
		},
		Skills: []string{
			"熟悉 Go、MySQL 和消息队列，具备良好的工程实践",
			"良好的沟通能力和团队协作能力",
			"熟悉 Go 服务开发，了解 Kubernetes 等相关技术",
		},
		TeamBackground: "支付平台研发团队，负责面向全球商户的清算与结算能力。",
		Locale:         "zh-CN",
	}
	timestamp := now()
	job := &Job{
		ID:               "job-demo",
		Title:            input.Title,
		Responsibilities: input.Responsibilities,
		Skills:           input.Skills,
		TeamBackground:   input.TeamBackground,
		Versions:         []*Version{},
		CreatedAt:        timestamp,
		UpdatedAt:        timestamp,
	}
	version := newGeneratedVersion(input, "初稿 · 高级后端工程师", "zh-CN", "")
	version.ID = "ver-demo"
	version.CreatedAt = timestamp
	for _, section := range version.Sections {
		for i := range section.Provenance {
			section.Provenance[i].VersionID = version.ID
			section.Provenance[i].VersionName = version.Name
		}
	}
	job.Versions = append(job.Versions, version)
	return job
}

func newGeneratedVersion(input JobInput, name, locale, basedOn string) *Version {
	if name == "" {
		name = "生成草稿 · " + input.Title
	}
	version := &Version{
		ID:       newID("ver"),
		Name:     name,
		Locale:   locale,
		Origin:   "generated",
		Revision: 1,
		BasedOn:  basedOn,
	}
	input.Locale = locale
	version.Sections = (mockModel{}).Generate(input, version.ID, version.Name)
	version.Quality = analyzeQuality(version.Sections)
	version.Conflicts = []ConflictRecord{}
	prepareVersion(version)
	return version
}

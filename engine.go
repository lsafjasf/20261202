package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

type rawItem struct {
	text       string
	person     string
	timezone   string
	date       string
	submission string
	reportedAt time.Time
	kind       string
}

type rawBlocker struct {
	title      string
	owner      string
	status     string
	note       string
	person     string
	timezone   string
	date       string
	submission string
	reportedAt time.Time
}

type itemBucket struct {
	text    string
	person  string
	kind    string
	sources []SourceRef
	latest  time.Time
}

func buildSummary(date string, submissions []Submission, existing []Summary, now time.Time) Summary {
	eligible := eligibleSubmissions(date, submissions)
	items, blockers := collectRaw(eligible, date)
	progressBuckets := mergeProgress(items)
	blockerPoints, blockerSources := mergeBlockers(blockers)

	sections := make([]TopicSection, 0, 6)
	for _, topic := range []string{"摘要工作流", "工程与接口", "产品体验", "发布与质量", "团队协作"} {
		points := pointsForTopic(topic, progressBuckets)
		if len(points) == 0 {
			continue
		}
		sections = append(sections, TopicSection{
			ID:      stableID("topic", topic),
			Topic:   topic,
			Summary: sectionSummary(topic, points),
			Owners:  sectionOwners(points),
			Points:  points,
		})
	}
	if len(blockerPoints) > 0 {
		sections = append(sections, TopicSection{
			ID:      stableID("topic", "阻塞与依赖"),
			Topic:   "阻塞与依赖",
			Summary: blockerSummary(blockerPoints),
			Owners:  sectionOwners(blockerPoints),
			Points:  blockerPoints,
		})
	}

	sources := uniqueSources(append(bucketSources(progressBuckets), blockerSources...))
	merged := len(items) + len(blockers) - countPoints(sections)
	if merged < 0 {
		merged = 0
	}
	people := sourcePeople(sources)
	timezones := sourceTimezones(sources)
	intro := fmt.Sprintf("已汇总 %d 位成员、%d 个时区的 %d 份汇报，合并 %d 条重复内容，按 %d 个主题整理。",
		len(people), len(timezones), len(sources), merged, len(sections))
	if merged == 0 {
		intro = fmt.Sprintf("已汇总 %d 位成员、%d 个时区的 %d 份汇报，按 %d 个主题整理。",
			len(people), len(timezones), len(sources), len(sections))
	}
	summary := Summary{
		ID:          stableID("summary", date),
		Date:        date,
		Title:       displayDate(date) + " · 站会摘要",
		Intro:       intro,
		Sections:    sections,
		Sources:     sources,
		MergedCount: merged,
		Status:      "generated",
		CreatedAt:   now,
		UpdatedAt:   now,
		GeneratedAt: now,
	}
	for _, old := range existing {
		if old.Date == date && old.ID == summary.ID {
			summary.CreatedAt = old.CreatedAt
		}
	}
	return summary
}

func eligibleSubmissions(date string, all []Submission) []Submission {
	prev := previousDate(date)
	out := make([]Submission, 0)
	for _, sub := range all {
		if sub.Date == date || (prev != "" && sub.Date == prev) {
			out = append(out, sub)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReportedAt.Before(out[j].ReportedAt) })
	return out
}

func collectRaw(submissions []Submission, date string) ([]rawItem, []rawBlocker) {
	items := make([]rawItem, 0)
	blockers := make([]rawBlocker, 0)
	prev := previousDate(date)
	for _, sub := range submissions {
		texts := append([]string{}, sub.Yesterday...)
		kind := "progress"
		if sub.Date == prev {
			texts = append([]string{}, sub.Today...)
			kind = "carryover"
		} else {
			texts = append(texts, sub.Today...)
		}
		for _, text := range texts {
			text = strings.TrimSpace(text)
			if text == "" {
				continue
			}
			items = append(items, rawItem{
				text:       text,
				person:     sub.Person,
				timezone:   sub.Timezone,
				date:       sub.Date,
				submission: sub.ID,
				reportedAt: sub.ReportedAt,
				kind:       kind,
			})
		}
		if sub.Date == prev {
			continue
		}
		for _, blocker := range sub.Blockers {
			if strings.TrimSpace(blocker.Title) == "" {
				continue
			}
			blockers = append(blockers, rawBlocker{
				title:      strings.TrimSpace(blocker.Title),
				owner:      strings.TrimSpace(blocker.Owner),
				status:     normalizeStatus(blocker.Status),
				note:       strings.TrimSpace(blocker.Note),
				person:     sub.Person,
				timezone:   sub.Timezone,
				date:       sub.Date,
				submission: sub.ID,
				reportedAt: sub.ReportedAt,
			})
		}
	}
	return items, blockers
}

func mergeProgress(items []rawItem) []itemBucket {
	buckets := map[string]*itemBucket{}
	for _, item := range items {
		topic := classifyTopic(item.text)
		key := topic + "|" + normalizeText(item.text)
		source := SourceRef{
			Person:       item.person,
			Timezone:     item.timezone,
			Date:         item.date,
			SubmissionID: item.submission,
		}
		bucket, ok := buckets[key]
		if !ok {
			buckets[key] = &itemBucket{
				text:    item.text,
				person:  item.person,
				kind:    topic,
				sources: []SourceRef{source},
				latest:  item.reportedAt,
			}
			continue
		}
		bucket.sources = append(bucket.sources, source)
		if item.reportedAt.After(bucket.latest) {
			bucket.latest = item.reportedAt
			bucket.text = item.text
			bucket.person = item.person
		}
	}
	out := make([]itemBucket, 0, len(buckets))
	for _, bucket := range buckets {
		bucket.sources = uniqueSources(bucket.sources)
		out = append(out, *bucket)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return topicRank(out[i].kind) < topicRank(out[j].kind)
		}
		return out[i].latest.After(out[j].latest)
	})
	return out
}

func mergeBlockers(blockers []rawBlocker) ([]SummaryPoint, []SourceRef) {
	type group struct {
		title    string
		events   []BlockerEvent
		sources  []SourceRef
		latest   time.Time
		ownerSeq []string
	}
	groups := map[string]*group{}
	for _, blocker := range blockers {
		key := normalizeText(blocker.title)
		g, ok := groups[key]
		if !ok {
			g = &group{title: blocker.title}
			groups[key] = g
		}
		owner := blocker.owner
		if owner == "" {
			owner = blocker.person
		}
		g.events = append(g.events, BlockerEvent{
			At:     blocker.reportedAt,
			Status: blocker.status,
			Owner:  owner,
			Note:   blocker.note,
			Person: blocker.person,
		})
		g.sources = append(g.sources, SourceRef{
			Person:       blocker.person,
			Timezone:     blocker.timezone,
			Date:         blocker.date,
			SubmissionID: blocker.submission,
		})
		g.ownerSeq = append(g.ownerSeq, owner)
		if blocker.reportedAt.After(g.latest) {
			g.latest = blocker.reportedAt
			g.title = blocker.title
		}
	}
	points := make([]SummaryPoint, 0, len(groups))
	allSources := make([]SourceRef, 0)
	for _, g := range groups {
		sort.SliceStable(g.events, func(i, j int) bool { return g.events[i].At.Before(g.events[j].At) })
		allSources = append(allSources, g.sources...)
		status := "open"
		owners := uniqueStrings(g.ownerSeq)
		if len(g.events) > 0 {
			status = g.events[len(g.events)-1].Status
			owners = ownerHistory(g.events)
		}
		points = append(points, SummaryPoint{
			ID:       stableID("blocker", normalizeText(g.title)),
			Text:     g.title,
			Owners:   owners,
			Sources:  uniqueSources(g.sources),
			Status:   status,
			Timeline: g.events,
		})
	}
	sort.Slice(points, func(i, j int) bool {
		return statusRank(points[i].Status) < statusRank(points[j].Status)
	})
	return points, uniqueSources(allSources)
}

func pointsForTopic(topic string, buckets []itemBucket) []SummaryPoint {
	points := make([]SummaryPoint, 0)
	for _, bucket := range buckets {
		if bucket.kind != topic {
			continue
		}
		points = append(points, SummaryPoint{
			ID:      stableID("point", topic+"|"+normalizeText(bucket.text)),
			Text:    bucket.text,
			Owners:  []string{bucket.person},
			Sources: bucket.sources,
		})
	}
	return points
}

func sectionSummary(topic string, points []SummaryPoint) string {
	owners := sectionOwners(points)
	ownerText := "待认领"
	if len(owners) > 0 {
		ownerText = strings.Join(owners, "、")
	}
	verbs := map[string]string{
		"摘要工作流": "围绕生成、编辑与保存链路",
		"工程与接口": "围绕接口与数据持久化",
		"产品体验":  "围绕页面体验与响应式细节",
		"发布与质量": "围绕测试、回归与发布",
		"团队协作":  "围绕跨时区协同",
	}
	verb := verbs[topic]
	if verb == "" {
		verb = "围绕相关事项"
	}
	return fmt.Sprintf("合并 %d 条同主题汇报，%s推进，当前由 %s 负责。", len(points), verb, ownerText)
}

func blockerSummary(points []SummaryPoint) string {
	pending := 0
	for _, point := range points {
		if point.Status != "resolved" {
			pending++
		}
	}
	if pending == 0 {
		return fmt.Sprintf("共 %d 项阻塞，均已解除；责任人变更与处理记录完整保留。", len(points))
	}
	return fmt.Sprintf("共 %d 项阻塞，%d 项仍需跟进；更新时间线保留原责任人与处理记录。", len(points), pending)
}

func sectionOwners(points []SummaryPoint) []string {
	var owners []string
	for _, point := range points {
		owners = append(owners, point.Owners...)
	}
	return uniqueStrings(owners)
}

func ownerHistory(events []BlockerEvent) []string {
	owners := make([]string, 0, len(events))
	for i := len(events) - 1; i >= 0; i-- {
		owners = append(owners, events[i].Owner)
	}
	return uniqueStrings(owners)
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func bucketSources(buckets []itemBucket) []SourceRef {
	sources := make([]SourceRef, 0)
	for _, bucket := range buckets {
		sources = append(sources, bucket.sources...)
	}
	return sources
}

func uniqueSources(sources []SourceRef) []SourceRef {
	seen := map[string]bool{}
	out := make([]SourceRef, 0, len(sources))
	for _, source := range sources {
		key := source.SubmissionID
		if key == "" {
			key = source.Person + "|" + source.Date + "|" + source.Timezone
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, source)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Person < out[j].Person
	})
	return out
}

func sourcePeople(sources []SourceRef) []string {
	people := make([]string, 0)
	for _, source := range sources {
		people = append(people, source.Person)
	}
	return uniqueStrings(people)
}

func sourceTimezones(sources []SourceRef) []string {
	zones := make([]string, 0)
	for _, source := range sources {
		zones = append(zones, source.Timezone)
	}
	return uniqueStrings(zones)
}

func countPoints(sections []TopicSection) int {
	count := 0
	for _, section := range sections {
		count += len(section.Points)
	}
	return count
}

func classifyTopic(text string) string {
	lower := strings.ToLower(text)
	rules := []struct {
		topic    string
		keywords []string
	}{
		{"工程与接口", []string{"接口", "api", "json", "持久化", "mock", "联调", "后端", "幂等", "字段", "逻辑", "服务端"}},
		{"摘要工作流", []string{"摘要", "草稿", "编辑", "复制", "合并", "去重", "生成", "保存", "标签", "负责人"}},
		{"发布与质量", []string{"测试", "回归", "发布", "上线", "部署", "质量", "bug", "修复", "验收"}},
		{"产品体验", []string{"设计", "交互", "高保真", "视觉", "布局", "样式", "页面", "移动端", "空状态", "文案", "响应式", "窄屏"}},
		{"团队协作", []string{"时区", "汇报", "日报", "排序", "跨团队", "协同", "同步"}},
	}
	for _, rule := range rules {
		for _, keyword := range rule.keywords {
			if strings.Contains(lower, keyword) {
				return rule.topic
			}
		}
	}
	return "团队协作"
}

func topicRank(topic string) int {
	for i, name := range []string{"摘要工作流", "工程与接口", "产品体验", "发布与质量", "团队协作", "阻塞与依赖"} {
		if topic == name {
			return i
		}
	}
	return 99
}

func normalizeStatus(status string) string {
	value := strings.ToLower(strings.TrimSpace(status))
	switch value {
	case "done", "resolved", "closed", "已完成", "已解决", "已解除":
		return "resolved"
	case "in_progress", "in progress", "progress", "处理中", "跟进中":
		return "in_progress"
	case "blocked", "阻塞中", "待处理":
		return "open"
	}
	if value == "" {
		return "open"
	}
	return value
}

func statusRank(status string) int {
	switch status {
	case "open":
		return 0
	case "in_progress":
		return 1
	case "resolved":
		return 2
	default:
		return 1
	}
}

func normalizeText(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func stableID(prefix, value string) string {
	sum := sha1.Sum([]byte(value))
	return prefix + "_" + hex.EncodeToString(sum[:5])
}

func displayDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
}

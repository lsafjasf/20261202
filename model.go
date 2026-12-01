package main

import "time"

// Target 是术语的一种译法；Context 为指示该译法适用场景的上下文关键词。
type Target struct {
	Text    string   `json:"text"`
	Context []string `json:"context"`
}

// Term 是术语表中的一条术语，支持一对多译法。
type Term struct {
	ID      string   `json:"id"`
	Source  string   `json:"source"`
	Targets []Target `json:"targets"`
	Note    string   `json:"note,omitempty"`
}

// GlossaryVersion 是术语表的一个不可变版本快照。
type GlossaryVersion struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	Terms     []Term    `json:"terms"`
}

// Glossary 是带版本历史的术语表。
type Glossary struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Versions []GlossaryVersion `json:"versions"`
}

func (g *Glossary) version(v int) *GlossaryVersion {
	for i := range g.Versions {
		if g.Versions[i].Version == v {
			return &g.Versions[i]
		}
	}
	return nil
}

func (g *Glossary) latestVersion() int {
	if len(g.Versions) == 0 {
		return 0
	}
	return g.Versions[len(g.Versions)-1].Version
}

// Segment 是一对对齐的原文/译稿段落。
type Segment struct {
	ID          string `json:"id"`
	Index       int    `json:"index"`
	Source      string `json:"source"`
	Translation string `json:"translation"`
	// Affected 标记该段是否受最近一次术语表版本切换影响。
	Affected bool `json:"affected"`
}

// Issue 表示一处未采用指定译法的位置。
type Issue struct {
	ID        string `json:"id"`
	SegmentID string `json:"segmentId"`
	TermID    string `json:"termId"`
	Source    string `json:"source"`   // 术语原文
	Expected  string `json:"expected"` // 经消歧后的指定译法
	Found     string `json:"found"`    // 译稿中实际出现的其他译法，空表示缺失
	Reason    string `json:"reason"`   // 消歧依据
	Resolved  bool   `json:"resolved"`
}

// Project 是一次术语统一任务。
type Project struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	GlossaryID      string    `json:"glossaryId"`
	GlossaryVersion int       `json:"glossaryVersion"`
	Segments        []Segment `json:"segments"`
	Issues          []Issue   `json:"issues"`
	CreatedAt       time.Time `json:"createdAt"`
}

// HistoryEntry 记录一次修改历史。
type HistoryEntry struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	SegmentID string    `json:"segmentId,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Action    string    `json:"action"` // replace | edit | version_switch | glossary_update
	Before    string    `json:"before,omitempty"`
	After     string    `json:"after,omitempty"`
	Detail    string    `json:"detail,omitempty"`
}

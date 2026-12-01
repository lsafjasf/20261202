package model

// Article 是已发布的文章。文章本身是只读素材，可被多个栏目引用。
type Article struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Topic     string `json:"topic"`
	Summary   string `json:"summary"`
	URL       string `json:"url"`
	Published string `json:"published"`
}

// Ref 是文章在某个栏目中的一次“引用”。
// 同一文章进入不同栏目会产生不同 Ref，拥有独立的标题/摘要与锁定状态。
type Ref struct {
	ID               string `json:"id"`
	ArticleID        string `json:"articleId"`
	SectionID        string `json:"sectionId"`
	Position         int    `json:"position"`
	GeneratedTitle   string `json:"generatedTitle"`
	GeneratedSummary string `json:"generatedSummary"`
	TitleLocked      bool   `json:"titleLocked"`
	SummaryLocked    bool   `json:"summaryLocked"`
}

// Section 是简报中的一个栏目，栏目内文章顺序由 Refs 的 Position 决定。
type Section struct {
	ID       string `json:"id"`
	Topic    string `json:"topic"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// Briefing 是正在编排的邮件简报（单实例）。
type Briefing struct {
	ID                 string    `json:"id"`
	Title              string    `json:"title"`
	Intro              string    `json:"intro"`
	Date               string    `json:"date"`
	TitleLocked        bool      `json:"titleLocked"`
	IntroLocked        bool      `json:"introLocked"`
	Sections           []Section `json:"sections"`
	Refs               []Ref     `json:"refs"`
	SelectedArticleIDs []string  `json:"selectedArticleIds"`
}

// StoreFile 是落盘 JSON 的根结构。
type StoreFile struct {
	Articles []Article `json:"articles"`
	Briefing *Briefing `json:"briefing,omitempty"`
}

package main

import "time"

// QuestionType 支持的题型：单选、多选、判断。
type QuestionType string

const (
	QTypeSingle   QuestionType = "single"
	QTypeMultiple QuestionType = "multiple"
	QTypeJudge    QuestionType = "judge"
)

func validQuestionType(t QuestionType) bool {
	switch t {
	case QTypeSingle, QTypeMultiple, QTypeJudge:
		return true
	default:
		return false
	}
}

// Chapter 课程章节，内容每次更新都会自增版本号。
type Chapter struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Course 课程由若干章节组成。
type Course struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Chapters  []*Chapter `json:"chapters"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Question 题目与答案绑定生成时的章节版本。
type Question struct {
	ID             string       `json:"id"`
	CourseID       string       `json:"courseId"`
	ChapterID      string       `json:"chapterId"`
	ChapterVersion int          `json:"chapterVersion"`
	Type           QuestionType `json:"type"`
	Stem           string       `json:"stem"`
	Options        []string     `json:"options"`
	Answer         []int        `json:"answer"`
	Explanation    string       `json:"explanation"`
	Evidence       string       `json:"evidence"`
	Hash           string       `json:"hash"`
	Valid          bool         `json:"valid"`
	InvalidReason  string       `json:"invalidReason,omitempty"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
}

// Paper 试卷是题目的快照集合，章节版本漂移后会被标记为 stale。
type Paper struct {
	ID              string         `json:"id"`
	CourseID        string         `json:"courseId"`
	Title           string         `json:"title"`
	QuestionIDs     []string       `json:"questionIds"`
	ChapterVersions map[string]int `json:"chapterVersions"`
	Stale           bool           `json:"stale"`
	StaleReasons    []string       `json:"staleReasons,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

// stateFile 是落盘 JSON 的根结构，使用切片保证列表顺序稳定。
type stateFile struct {
	Courses   []*Course   `json:"courses"`
	Questions []*Question `json:"questions"`
	Papers    []*Paper    `json:"papers"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

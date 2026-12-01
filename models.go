package main

import "time"

type Store struct {
	Courses []Course `json:"courses"`
	People  []Person `json:"people"`
	Reviews []Review `json:"reviews"`
	Tasks   []Task   `json:"tasks"`
}

type Person struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Avatar     string `json:"avatar"`
	Department string `json:"department"`
}

type Course struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Code        string    `json:"code"`
	OwnerID     string    `json:"ownerId"`
	Versions    []Version `json:"versions"`
}

type Version struct {
	ID         string            `json:"id"`
	Label      string            `json:"label"`
	Note       string            `json:"note"`
	ReleasedAt string            `json:"releasedAt"`
	Status     string            `json:"status"`
	Chapters   []Chapter         `json:"chapters"`
	Cohorts    []Cohort          `json:"cohorts"`
	Progress   []LearnerProgress `json:"progress"`
}

type Chapter struct {
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	Summary       string     `json:"summary"`
	Objectives    []string   `json:"objectives"`
	ContentHash   string     `json:"contentHash"`
	OwnerID       string     `json:"ownerId"`
	Duration      int        `json:"duration"`
	Prerequisites []string   `json:"prerequisites"`
	Materials     []Material `json:"materials"`
	Lessons       []Lesson   `json:"lessons"`
	Practices     []Practice `json:"practices"`
}

type Material struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Status string `json:"status"`
	URL    string `json:"url"`
}

type Lesson struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Date     string `json:"date"`
	Time     string `json:"time"`
	Duration int    `json:"duration"`
	OwnerID  string `json:"ownerId"`
	Status   string `json:"status"`
}

type Practice struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Due     string `json:"due"`
	OwnerID string `json:"ownerId"`
	Status  string `json:"status"`
}

type Cohort struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	OwnerID     string   `json:"ownerId"`
	Learners    int      `json:"learners"`
	Schedule    string   `json:"schedule"`
	Status      string   `json:"status"`
	ChapterKeys []string `json:"chapterKeys"`
}

type LearnerProgress struct {
	ID          string `json:"id"`
	CohortID    string `json:"cohortId"`
	Learner     string `json:"learner"`
	ChapterKey  string `json:"chapterKey"`
	CompletedAt string `json:"completedAt"`
	Status      string `json:"status"`
}

type Review struct {
	ID          string      `json:"id"`
	CourseID    string      `json:"courseId"`
	FromVersion string      `json:"fromVersion"`
	ToVersion   string      `json:"toVersion"`
	Status      string      `json:"status"`
	Exclusions  []Exclusion `json:"exclusions"`
	ConfirmedAt *time.Time  `json:"confirmedAt,omitempty"`
	GeneratedAt *time.Time  `json:"generatedAt,omitempty"`
	TaskIDs     []string    `json:"taskIds"`
	History     []Action    `json:"history"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

type Exclusion struct {
	ChapterKey string    `json:"chapterKey"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

type Action struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Message        string         `json:"message"`
	CreatedAt      time.Time      `json:"createdAt"`
	Undone         bool           `json:"undone"`
	Snapshot       ReviewSnapshot `json:"snapshot"`
	CreatedTaskIDs []string       `json:"createdTaskIds,omitempty"`
}

type ReviewSnapshot struct {
	Status      string      `json:"status"`
	Exclusions  []Exclusion `json:"exclusions"`
	ConfirmedAt *time.Time  `json:"confirmedAt,omitempty"`
	GeneratedAt *time.Time  `json:"generatedAt,omitempty"`
	TaskIDs     []string    `json:"taskIds"`
}

type Task struct {
	ID               string         `json:"id"`
	ReviewID         string         `json:"reviewId"`
	CourseID         string         `json:"courseId"`
	ChapterKey       string         `json:"chapterKey"`
	Title            string         `json:"title"`
	Kind             string         `json:"kind"`
	AssigneeID       string         `json:"assigneeId"`
	Status           string         `json:"status"`
	Due              string         `json:"due"`
	Items            TaskItems      `json:"items"`
	RetainedLearners []RetainedInfo `json:"retainedLearners"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}

type TaskItems struct {
	Lessons            int `json:"lessons"`
	Practices          int `json:"practices"`
	Arrangements       int `json:"arrangements"`
	MaterialIssues     int `json:"materialIssues"`
	PropagatedChapters int `json:"propagatedChapters"`
}

type RetainedInfo struct {
	CohortID     string   `json:"cohortId"`
	CohortName   string   `json:"cohortName"`
	Learners     int      `json:"learners"`
	LearnerNames []string `json:"learnerNames"`
	ChapterKey   string   `json:"chapterKey"`
	Note         string   `json:"note"`
}

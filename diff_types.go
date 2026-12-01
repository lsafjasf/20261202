package main

type VersionMeta struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Note       string `json:"note"`
	ReleasedAt string `json:"releasedAt"`
	Status     string `json:"status"`
}

type Comparison struct {
	CourseID      string          `json:"courseId"`
	CourseTitle   string          `json:"courseTitle"`
	CourseCode    string          `json:"courseCode"`
	From          VersionMeta     `json:"from"`
	To            VersionMeta     `json:"to"`
	Review        Review          `json:"review"`
	Chapters      []ChapterChange `json:"chapters"`
	DirectCounts  DirectCounts    `json:"directCounts"`
	ImpactSummary ImpactSummary   `json:"impactSummary"`
	Model         ModelInfo       `json:"model"`
	Tasks         []Task          `json:"tasks"`
	GeneratedAt   string          `json:"generatedAt"`
}

type DirectCounts struct {
	Added     int `json:"added"`
	Deleted   int `json:"deleted"`
	Rewritten int `json:"rewritten"`
	Unchanged int `json:"unchanged"`
}

type ImpactSummary struct {
	AffectedChapters   int `json:"affectedChapters"`
	ExcludedChapters   int `json:"excludedChapters"`
	Lessons            int `json:"lessons"`
	Practices          int `json:"practices"`
	Arrangements       int `json:"arrangements"`
	Owners             int `json:"owners"`
	MaterialIssues     int `json:"materialIssues"`
	RetainedLearners   int `json:"retainedLearners"`
	PropagatedChapters int `json:"propagatedChapters"`
}

type ChapterChange struct {
	ID              string        `json:"id"`
	Key             string        `json:"key"`
	Kind            string        `json:"kind"`
	Title           string        `json:"title"`
	OldTitle        string        `json:"oldTitle,omitempty"`
	NewTitle        string        `json:"newTitle,omitempty"`
	Reason          string        `json:"reason"`
	ChangedFields   []string      `json:"changedFields,omitempty"`
	PropagationPath []string      `json:"propagationPath,omitempty"`
	Excluded        bool          `json:"excluded"`
	ExclusionReason string        `json:"exclusionReason,omitempty"`
	Old             *Chapter      `json:"old,omitempty"`
	New             *Chapter      `json:"new,omitempty"`
	Impact          ChapterImpact `json:"impact"`
}

type ChapterImpact struct {
	Lessons        []AffectedLesson      `json:"lessons"`
	Practices      []AffectedPractice    `json:"practices"`
	Arrangements   []AffectedArrangement `json:"arrangements"`
	Owners         []Person              `json:"owners"`
	MaterialIssues []MaterialIssue       `json:"materialIssues"`
	Retained       []RetainedInfo        `json:"retained"`
}

type AffectedLesson struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Date         string `json:"date"`
	Time         string `json:"time"`
	Duration     int    `json:"duration"`
	Status       string `json:"status"`
	OwnerID      string `json:"ownerId"`
	Version      string `json:"version"`
	VersionLabel string `json:"versionLabel"`
}

type AffectedPractice struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Type         string `json:"type"`
	Due          string `json:"due"`
	Status       string `json:"status"`
	OwnerID      string `json:"ownerId"`
	Version      string `json:"version"`
	VersionLabel string `json:"versionLabel"`
}

type AffectedArrangement struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Learners     int    `json:"learners"`
	Schedule     string `json:"schedule"`
	Status       string `json:"status"`
	OwnerID      string `json:"ownerId"`
	Version      string `json:"version"`
	VersionLabel string `json:"versionLabel"`
}

type MaterialIssue struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Type         string     `json:"type"`
	Reason       string     `json:"reason"`
	Version      string     `json:"version,omitempty"`
	VersionLabel string     `json:"versionLabel,omitempty"`
	Substitute   Substitute `json:"substitute"`
}

type Substitute struct {
	Title   string   `json:"title"`
	Format  string   `json:"format"`
	Summary string   `json:"summary"`
	Steps   []string `json:"steps"`
	Source  string   `json:"source"`
}

type ModelInfo struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Status   string `json:"status"`
}

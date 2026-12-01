package main

import "time"

const (
	DependencyFinishToStart = "finish_to_start"
	DependencyArtifact      = "artifact"
	DependencyReview        = "review"
	DependencySoft          = "soft"
)

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Task struct {
	ID       string   `json:"id"`
	Code     string   `json:"code"`
	Title    string   `json:"title"`
	Stage    string   `json:"stage"`
	Module   string   `json:"module"`
	Owner    string   `json:"owner"`
	Summary  string   `json:"summary"`
	Position Position `json:"position"`
}

type Dependency struct {
	ID    string `json:"id"`
	From  string `json:"from"`
	To    string `json:"to"`
	Type  string `json:"type"`
	Label string `json:"label"`
}

type Graph struct {
	Tasks        []Task       `json:"tasks"`
	Dependencies []Dependency `json:"dependencies"`
}

type SourceInput struct {
	Requirement string `json:"requirement"`
	TaskList    string `json:"taskList"`
	Documents   string `json:"documents"`
}

type Project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Revision struct {
	ID        string      `json:"id"`
	Version   int         `json:"version"`
	Label     string      `json:"label"`
	ParentID  string      `json:"parentId,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	Summary   string      `json:"summary"`
	Source    SourceInput `json:"source"`
	Graph     Graph       `json:"graph"`
}

type ExtractionRun struct {
	ID        string      `json:"id"`
	Model     string      `json:"model"`
	CreatedAt time.Time   `json:"createdAt"`
	Duration  int64       `json:"durationMs"`
	Warnings  []string    `json:"warnings,omitempty"`
	Source    SourceInput `json:"source"`
}

type StoreData struct {
	Project         Project         `json:"project"`
	CurrentRevision string          `json:"currentRevisionId"`
	Draft           *Graph          `json:"draft,omitempty"`
	Inputs          SourceInput     `json:"inputs"`
	Revisions       []Revision      `json:"revisions"`
	ExtractionRuns  []ExtractionRun `json:"extractionRuns,omitempty"`
	UpdatedAt       time.Time       `json:"updatedAt"`
}

type TaskRef struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Title string `json:"title"`
}

type TaskChange struct {
	ID     string   `json:"id"`
	Code   string   `json:"code"`
	Before TaskRef  `json:"before"`
	After  TaskRef  `json:"after"`
	Fields []string `json:"fields"`
}

type DependencyRef struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Type  string `json:"type"`
	Label string `json:"label"`
}

type DependencyChange struct {
	Before DependencyRef `json:"before"`
	After  DependencyRef `json:"after"`
	Fields []string      `json:"fields"`
}

type Diff struct {
	FromLabel           string             `json:"fromLabel"`
	ToLabel             string             `json:"toLabel"`
	TasksAdded          []TaskRef          `json:"tasksAdded"`
	TasksRemoved        []TaskRef          `json:"tasksRemoved"`
	TasksChanged        []TaskChange       `json:"tasksChanged"`
	DependenciesAdded   []DependencyRef    `json:"dependenciesAdded"`
	DependenciesRemoved []DependencyRef    `json:"dependenciesRemoved"`
	DependenciesChanged []DependencyChange `json:"dependenciesChanged"`
	LayoutChanged       bool               `json:"layoutChanged"`
}

type Blocker struct {
	Type         string    `json:"type"`
	Message      string    `json:"message"`
	Cycle        []string  `json:"cycle,omitempty"`
	CycleEdges   []string  `json:"cycleEdges,omitempty"`
	AddedTasks   []TaskRef `json:"addedTasks,omitempty"`
	RemovedTasks []TaskRef `json:"removedTasks,omitempty"`
	ChangedTasks []TaskRef `json:"changedTasks,omitempty"`
}

type RevisionSummary struct {
	ID          string    `json:"id"`
	Version     int       `json:"version"`
	Label       string    `json:"label"`
	ParentID    string    `json:"parentId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	Summary     string    `json:"summary"`
	TaskCount   int       `json:"taskCount"`
	EdgeCount   int       `json:"edgeCount"`
	Requirement string    `json:"requirement"`
}

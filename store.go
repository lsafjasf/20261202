package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type App struct {
	mu   sync.RWMutex
	path string
	data Store
}

type AppError struct {
	Status  int
	Message string
}

func (e *AppError) Error() string { return e.Message }

func NewApp(path string) (*App, error) {
	app := &App{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	bytes, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		app.data = seedStore()
		if err := app.saveLocked(); err != nil {
			return nil, err
		}
		return app, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(bytes, &app.data); err != nil {
		return nil, fmt.Errorf("读取数据文件失败: %w", err)
	}
	return app, nil
}

func (a *App) saveLocked() error {
	bytes, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	temp := a.path + ".tmp"
	if err := os.WriteFile(temp, bytes, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, a.path)
}

func (a *App) course(id string) (Course, bool) {
	for _, course := range a.data.Courses {
		if course.ID == id {
			return course, true
		}
	}
	return Course{}, false
}

func (a *App) version(course Course, id string) (Version, bool) {
	for _, version := range course.Versions {
		if version.ID == id {
			return version, true
		}
	}
	return Version{}, false
}

func (a *App) review(id string) (Review, bool) {
	for i := range a.data.Reviews {
		if a.data.Reviews[i].ID == id {
			return a.data.Reviews[i], true
		}
	}
	return Review{}, false
}

func cloneExclusions(items []Exclusion) []Exclusion {
	if len(items) == 0 {
		return []Exclusion{}
	}
	return append([]Exclusion{}, items...)
}

func cloneTasks(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	return append([]string{}, items...)
}

func snapshotReview(review Review) ReviewSnapshot {
	return ReviewSnapshot{
		Status:      review.Status,
		Exclusions:  cloneExclusions(review.Exclusions),
		ConfirmedAt: review.ConfirmedAt,
		GeneratedAt: review.GeneratedAt,
		TaskIDs:     cloneTasks(review.TaskIDs),
	}
}

func restoreReview(review *Review, snapshot ReviewSnapshot) {
	review.Status = snapshot.Status
	review.Exclusions = cloneExclusions(snapshot.Exclusions)
	review.ConfirmedAt = snapshot.ConfirmedAt
	review.GeneratedAt = snapshot.GeneratedAt
	review.TaskIDs = cloneTasks(snapshot.TaskIDs)
}

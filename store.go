package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Message struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Title        string   `json:"title"`
	Sender       string   `json:"sender"`
	SenderRole   string   `json:"sender_role"`
	Participants []string `json:"participants,omitempty"`
	OccurredAt   string   `json:"occurred_at"`
	Body         string   `json:"body"`
	Unread       bool     `json:"unread"`
	Labels       []string `json:"labels,omitempty"`
}

type SourceRef struct {
	MessageID  string `json:"message_id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Sender     string `json:"sender"`
	OccurredAt string `json:"occurred_at"`
	Quote      string `json:"quote"`
	URL        string `json:"url"`
	Deleted    bool   `json:"deleted"`
	DeletedAt  string `json:"deleted_at,omitempty"`
}

type Evidence struct {
	MessageID string `json:"message_id"`
	Quote     string `json:"quote"`
	Label     string `json:"label"`
}

type MergeRecord struct {
	TaskIDs  []string `json:"task_ids"`
	MergedAt string   `json:"merged_at"`
}

type Task struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	DueAt        string        `json:"due_at"`
	Background   string        `json:"background"`
	Priority     string        `json:"priority"`
	Status       string        `json:"status"`
	Sources      []SourceRef   `json:"sources"`
	Evidence     []Evidence    `json:"evidence"`
	Model        string        `json:"model"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
	Revision     int           `json:"revision"`
	MergeHistory []MergeRecord `json:"merge_history,omitempty"`
}

type StoreData struct {
	Version  int       `json:"version"`
	Messages []Message `json:"messages"`
	Tasks    []Task    `json:"tasks"`
}

type store struct {
	path string
	data StoreData
}

func loadStore(path string) (*store, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data StoreData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Version == 0 {
		data.Version = 1
	}
	return &store{path: path, data: data}, nil
}

func (s *store) save(data StoreData) error {
	if data.Version == 0 {
		data.Version = 1
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".store-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return err
	}
	s.data = data
	return nil
}

func (s *store) message(id string) (Message, int, bool) {
	for i, message := range s.data.Messages {
		if message.ID == id {
			return message, i, true
		}
	}
	return Message{}, -1, false
}

func (s *store) task(id string) (Task, int, bool) {
	for i, task := range s.data.Tasks {
		if task.ID == id {
			return task, i, true
		}
	}
	return Task{}, -1, false
}

func removeAt[T any](items []T, index int) []T {
	return append(items[:index], items[index+1:]...)
}

var errNotFound = errors.New("not found")

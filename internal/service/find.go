package service

import (
	"briefgen/internal/model"
	"briefgen/internal/store"
)

func findBriefing(db *store.DB, id string) *model.Briefing {
	for i := range db.Briefings {
		if db.Briefings[i].ID == id {
			return &db.Briefings[i]
		}
	}
	return nil
}

func findMaterial(db *store.DB, id string) *model.Material {
	for i := range db.Materials {
		if db.Materials[i].ID == id {
			return &db.Materials[i]
		}
	}
	return nil
}

func findTask(db *store.DB, id string) *model.Task {
	for i := range db.Tasks {
		if db.Tasks[i].ID == id {
			return &db.Tasks[i]
		}
	}
	return nil
}

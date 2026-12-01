package notes

func buildView(state *State) StateView {
	view := StateView{
		SchemaVersion:   state.SchemaVersion,
		Course:          state.Course,
		Imports:         state.Imports,
		Concepts:        state.Concepts,
		Materials:       state.Materials,
		ReviewChecklist: []ReviewEntry{},
		UpdatedAt:       state.UpdatedAt,
		SavedAt:         state.UpdatedAt,
	}
	view.Stats.Imports = len(state.Imports)
	view.Stats.Concepts = len(state.Concepts)
	for _, concept := range state.Concepts {
		if concept.Highlighted {
			view.Stats.Highlights++
		}
		for _, conflict := range concept.Conflicts {
			if conflict.AcknowledgedAt == nil {
				view.Stats.OpenConflicts++
			}
		}
		view.Stats.Sources += len(concept.Sources)
		for _, link := range concept.MaterialLinks {
			if link.Active {
				view.Stats.Sources++
			}
		}
		for _, item := range concept.Checklist {
			view.Stats.ReviewTotal++
			if item.Done {
				view.Stats.ReviewDone++
			}
			view.ReviewChecklist = append(view.ReviewChecklist, ReviewEntry{
				ID:           item.ID,
				ConceptID:    concept.ID,
				ConceptTitle: concept.Title,
				Chapter:      concept.Chapter,
				Text:         item.Text,
				Done:         item.Done,
			})
		}
	}
	return view
}

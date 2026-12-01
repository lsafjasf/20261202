package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type Pair struct {
	InputID         string
	LeftResponseID  string
	RightResponseID string
}

type Library struct {
	dataset   Dataset
	models    map[string]Model
	inputs    map[string]Input
	responses map[string]MockResponse
	pairs     []Pair
}

func LoadLibrary(path string) (*Library, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dataset: %w", err)
	}
	var dataset Dataset
	if err := json.Unmarshal(data, &dataset); err != nil {
		return nil, fmt.Errorf("decode dataset: %w", err)
	}
	if dataset.Version == "" {
		return nil, fmt.Errorf("dataset version is required")
	}
	lib := &Library{
		dataset:   dataset,
		models:    make(map[string]Model, len(dataset.Models)),
		inputs:    make(map[string]Input, len(dataset.Inputs)),
		responses: make(map[string]MockResponse, len(dataset.Responses)),
	}
	for _, model := range dataset.Models {
		if model.ID == "" || model.Alias == "" {
			return nil, fmt.Errorf("model id and alias are required")
		}
		if _, exists := lib.models[model.ID]; exists {
			return nil, fmt.Errorf("duplicate model %q", model.ID)
		}
		lib.models[model.ID] = model
	}
	for _, input := range dataset.Inputs {
		if input.ID == "" || input.Prompt == "" {
			return nil, fmt.Errorf("input id and prompt are required")
		}
		if _, exists := lib.inputs[input.ID]; exists {
			return nil, fmt.Errorf("duplicate input %q", input.ID)
		}
		lib.inputs[input.ID] = input
	}
	byInput := make(map[string][]string)
	for _, response := range dataset.Responses {
		if response.ID == "" || response.InputID == "" || response.ModelID == "" {
			return nil, fmt.Errorf("response id, input_id and model_id are required")
		}
		if _, exists := lib.inputs[response.InputID]; !exists {
			return nil, fmt.Errorf("response %q references unknown input", response.ID)
		}
		if _, exists := lib.models[response.ModelID]; !exists {
			return nil, fmt.Errorf("response %q references unknown model", response.ID)
		}
		if _, exists := lib.responses[response.ID]; exists {
			return nil, fmt.Errorf("duplicate response %q", response.ID)
		}
		lib.responses[response.ID] = response
		byInput[response.InputID] = append(byInput[response.InputID], response.ID)
	}
	for inputID := range lib.inputs {
		ids := byInput[inputID]
		sort.Strings(ids)
		if len(ids) < 2 {
			return nil, fmt.Errorf("input %q needs at least two responses", inputID)
		}
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				left := lib.responses[ids[i]]
				right := lib.responses[ids[j]]
				if left.ModelID == right.ModelID {
					continue
				}
				lib.pairs = append(lib.pairs, Pair{
					InputID:         inputID,
					LeftResponseID:  ids[i],
					RightResponseID: ids[j],
				})
			}
		}
	}
	sort.Slice(lib.pairs, func(i, j int) bool {
		left, right := lib.pairs[i], lib.pairs[j]
		if left.InputID != right.InputID {
			return left.InputID < right.InputID
		}
		return left.LeftResponseID+left.RightResponseID < right.LeftResponseID+right.RightResponseID
	})
	if len(lib.pairs) == 0 {
		return nil, fmt.Errorf("dataset has no model comparisons")
	}
	return lib, nil
}

func (l *Library) Task(taskRef TaskRef) Task {
	input := l.inputs[taskRef.InputID]
	left := l.responses[taskRef.LeftResponseID]
	right := l.responses[taskRef.RightResponseID]
	dims := make([]DimensionDTO, 0, len(dimensionOrder))
	for _, key := range dimensionOrder {
		meta := dimensionMeta[key]
		dims = append(dims, DimensionDTO{Key: key, Label: meta.Label, Description: meta.Description})
	}
	return Task{
		TaskID: encodeTaskRef(taskRef),
		Input: TaskInput{
			ID:           input.ID,
			Title:        input.Title,
			Domain:       input.Domain,
			Prompt:       input.Prompt,
			Context:      input.Context,
			Requirements: input.Requirements,
		},
		Left:       TaskResponse{Text: left.Text, Citations: left.Citations},
		Right:      TaskResponse{Text: right.Text, Citations: right.Citations},
		Dataset:    l.dataset.Version,
		Dimensions: dims,
	}
}

func (l *Library) Pair(ref TaskRef) (Pair, bool) {
	if _, ok := l.inputs[ref.InputID]; !ok {
		return Pair{}, false
	}
	left, ok := l.responses[ref.LeftResponseID]
	if !ok || left.InputID != ref.InputID {
		return Pair{}, false
	}
	right, ok := l.responses[ref.RightResponseID]
	if !ok || right.InputID != ref.InputID || right.ModelID == left.ModelID {
		return Pair{}, false
	}
	return Pair{
		InputID:         ref.InputID,
		LeftResponseID:  ref.LeftResponseID,
		RightResponseID: ref.RightResponseID,
	}, true
}

func (l *Library) AllPairs() []Pair {
	return append([]Pair(nil), l.pairs...)
}

func (l *Library) ResponseModel(responseID string) (Model, bool) {
	response, ok := l.responses[responseID]
	if !ok {
		return Model{}, false
	}
	model, ok := l.models[response.ModelID]
	return model, ok
}

func (l *Library) Input(inputID string) (Input, bool) {
	input, ok := l.inputs[inputID]
	return input, ok
}

func (l *Library) DatasetVersion() string {
	return l.dataset.Version
}

func encodeTaskRef(ref TaskRef) string {
	raw := ref.InputID + "\x00" + ref.LeftResponseID + "\x00" + ref.RightResponseID
	sum := sha256.Sum256([]byte(raw))
	payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
	return payload + "." + hex.EncodeToString(sum[:8])
}

func decodeTaskRef(value string) (TaskRef, error) {
	for i := len(value) - 1; i >= 0; i-- {
		if value[i] != '.' {
			continue
		}
		payload, signature := value[:i], value[i+1:]
		raw, err := base64.RawURLEncoding.DecodeString(payload)
		if err != nil {
			return TaskRef{}, fmt.Errorf("invalid task id")
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:8]) != signature {
			return TaskRef{}, fmt.Errorf("invalid task id")
		}
		parts := splitNUL(string(raw))
		if len(parts) != 3 {
			return TaskRef{}, fmt.Errorf("invalid task id")
		}
		return TaskRef{InputID: parts[0], LeftResponseID: parts[1], RightResponseID: parts[2]}, nil
	}
	return TaskRef{}, fmt.Errorf("invalid task id")
}

func splitNUL(value string) []string {
	var parts []string
	start := 0
	for i := range value {
		if value[i] == 0 {
			parts = append(parts, value[start:i])
			start = i + 1
		}
	}
	return append(parts, value[start:])
}

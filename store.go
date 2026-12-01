package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var errNotFound = errors.New("not found")

type Store struct {
	mu   sync.RWMutex
	path string
	Jobs []*Job `json:"jobs"`
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		s.Jobs = []*Job{seedJob()}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	}
	if s.Jobs == nil {
		s.Jobs = []*Job{}
	}
	return s, nil
}

func (s *Store) ListJobs() []*Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*Job, len(s.Jobs))
	for i, job := range s.Jobs {
		result[i] = cloneJob(job)
	}
	return result
}

func (s *Store) Job(id string) (*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.jobLocked(id)
	if job == nil {
		return nil, errNotFound
	}
	return cloneJob(job), nil
}

func (s *Store) CreateJob(input JobInput) (*Job, error) {
	input = normalizeInput(input)
	if err := validateInput(input); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	nowValue := now()
	job := &Job{
		ID:               newID("job"),
		Title:            input.Title,
		Responsibilities: input.Responsibilities,
		Skills:           input.Skills,
		TeamBackground:   input.TeamBackground,
		Versions:         []*Version{},
		CreatedAt:        nowValue,
		UpdatedAt:        nowValue,
	}
	s.Jobs = append([]*Job{job}, s.Jobs...)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneJob(job), nil
}

func (s *Store) UpdateInput(jobID string, input JobInput) (*Job, error) {
	input = normalizeInput(input)
	if err := validateInput(input); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobLocked(jobID)
	if job == nil {
		return nil, errNotFound
	}
	job.Title = input.Title
	job.Responsibilities = input.Responsibilities
	job.Skills = input.Skills
	job.TeamBackground = input.TeamBackground
	job.UpdatedAt = now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneJob(job), nil
}

func (s *Store) AddVersion(jobID string, version *Version) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobLocked(jobID)
	if job == nil {
		return nil, errNotFound
	}
	prepareVersion(version)
	job.Versions = append([]*Version{version}, job.Versions...)
	job.UpdatedAt = now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneJob(job), nil
}

func (s *Store) UpdateVersion(jobID string, version *Version) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobLocked(jobID)
	if job == nil {
		return nil, errNotFound
	}
	for i, existing := range job.Versions {
		if existing.ID == version.ID {
			job.Versions[i] = version
			job.UpdatedAt = now()
			if err := s.persistLocked(); err != nil {
				return nil, err
			}
			return cloneJob(job), nil
		}
	}
	return nil, errNotFound
}

func (s *Store) Mutate(jobID string, fn func(*Job) error) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobLocked(jobID)
	if job == nil {
		return nil, errNotFound
	}
	if err := fn(job); err != nil {
		return nil, err
	}
	job.UpdatedAt = now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneJob(job), nil
}

func (s *Store) jobLocked(id string) *Job {
	for _, job := range s.Jobs {
		if job.ID == id {
			return job
		}
	}
	return nil
}

func (s *Store) persistLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func findVersion(job *Job, versionID string) *Version {
	for _, version := range job.Versions {
		if version.ID == versionID {
			return version
		}
	}
	return nil
}

func cloneJob(job *Job) *Job {
	if job == nil {
		return nil
	}
	result := *job
	result.Responsibilities = append([]string{}, job.Responsibilities...)
	result.Skills = append([]string{}, job.Skills...)
	result.Versions = make([]*Version, 0, len(job.Versions))
	for _, version := range job.Versions {
		result.Versions = append(result.Versions, cloneVersion(version))
	}
	return &result
}

func findSection(version *Version, sectionID string) *Section {
	if version == nil {
		return nil
	}
	for _, section := range version.Sections {
		if section.ID == sectionID {
			return section
		}
	}
	return nil
}

func newID(prefix string) string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return prefix + "-" + timeNowNano()
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}

func timeNowNano() string {
	return time.Now().UTC().Format("20060102150405.000000000")
}

func normalizeInput(input JobInput) JobInput {
	input.Title = trimSpace(input.Title)
	input.TeamBackground = trimSpace(input.TeamBackground)
	input.Responsibilities = cleanList(input.Responsibilities)
	input.Skills = cleanList(input.Skills)
	if input.Locale == "" {
		input.Locale = "zh-CN"
	}
	return input
}

func cleanList(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value = trimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func validateInput(input JobInput) error {
	if input.Title == "" {
		return errors.New("岗位名称不能为空")
	}
	if len(input.Responsibilities) == 0 {
		return errors.New("至少填写一条岗位职责")
	}
	if len(input.Skills) == 0 {
		return errors.New("至少填写一条技能要求")
	}
	return nil
}

func prepareVersion(version *Version) {
	timestamp := now()
	if version.ID == "" {
		version.ID = newID("ver")
	}
	if version.Locale == "" {
		version.Locale = "zh-CN"
	}
	if version.CreatedAt == "" {
		version.CreatedAt = timestamp
	}
	version.UpdatedAt = timestamp
	if version.Revision < 1 {
		version.Revision = 1
	}
	if version.Sections == nil {
		version.Sections = []*Section{}
	}
	if version.Quality == nil {
		version.Quality = []QualityFlag{}
	}
	if version.Conflicts == nil {
		version.Conflicts = []ConflictRecord{}
	}
	for _, section := range version.Sections {
		if section.Provenance == nil {
			section.Provenance = []Provenance{}
		}
	}
}

func sortVersionsNewestFirst(job *Job) {
	sort.SliceStable(job.Versions, func(i, j int) bool {
		return job.Versions[i].CreatedAt > job.Versions[j].CreatedAt
	})
}

func trimSpace(value string) string {
	return strings.TrimSpace(value)
}

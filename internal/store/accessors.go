package store

import "strings"

// ListCandidates 返回全部候选人。
func (s *Store) ListCandidates() []Candidate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Candidate, len(s.candidates))
	copy(out, s.candidates)
	return out
}

// GetCandidate 按 ID 查找候选人。
func (s *Store) GetCandidate(id string) (Candidate, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.candidates {
		if c.ID == id {
			return c, true
		}
	}
	return Candidate{}, false
}

// ListJobs 返回全部岗位。
func (s *Store) ListJobs() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Job, len(s.jobs))
	copy(out, s.jobs)
	return out
}

// GetJob 按 ID 查找岗位。
func (s *Store) GetJob(id string) (Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, j := range s.jobs {
		if j.ID == id {
			return j, true
		}
	}
	return Job{}, false
}

// ListMatches 返回全部匹配线程（浅拷贝）。
func (s *Store) ListMatches() []MatchRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MatchRecord, len(s.matches.Records))
	copy(out, s.matches.Records)
	return out
}

// GetMatch 按候选人与岗位查找匹配线程。
func (s *Store) GetMatch(candidateID, jobID string) (MatchRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.findMatch(candidateID, jobID)
}

func (s *Store) findMatch(candidateID, jobID string) (MatchRecord, bool) {
	for _, m := range s.matches.Records {
		if m.CandidateID == candidateID && m.JobID == jobID {
			return m, true
		}
	}
	return MatchRecord{}, false
}

// UpsertMatch 插入或整体替换匹配线程并持久化。
func (s *Store) UpsertMatch(rec MatchRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.matches.Records {
		if s.matches.Records[i].CandidateID == rec.CandidateID &&
			s.matches.Records[i].JobID == rec.JobID {
			s.matches.Records[i] = rec
			return s.saveMatches()
		}
	}
	s.matches.Records = append(s.matches.Records, rec)
	return s.saveMatches()
}

// UpdateJob 替换岗位（调用方负责构造历史与新版本）并持久化。
func (s *Store) UpdateJob(job Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].ID == job.ID {
			s.jobs[i] = job
			return s.saveJobs()
		}
	}
	return ErrNotFound
}

// MatchesForCandidate 返回某候选人的全部匹配线程。
func (s *Store) MatchesForCandidate(candidateID string) []MatchRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []MatchRecord
	for _, m := range s.matches.Records {
		if m.CandidateID == candidateID {
			out = append(out, m)
		}
	}
	return out
}

// Normalize 统一大小写与空白，便于本地 mock 匹配。
func Normalize(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

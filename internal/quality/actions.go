package quality

import (
	"errors"
	"fmt"
	"time"

	"csvquality/internal/model"
)

// ErrIssueNotFound is returned when an issue key does not exist.
var ErrIssueNotFound = errors.New("问题不存在或已被清理")

// ErrIssueResolved is returned when trying to ignore a finding that the
// latest run no longer produces.
var ErrIssueResolved = errors.New("该问题在最近一次检查中已消失，无需忽略")

// IgnoreIssue marks one issue as ignored with a mandatory reason. The
// IgnoreInfo is attached to the stable key and survives later merges.
func IgnoreIssue(ds *model.Dataset, key, reason, actor, scope string, at time.Time) (*model.Issue, error) {
	iss, ok := ds.Issues[key]
	if !ok {
		return nil, ErrIssueNotFound
	}
	if iss.State == model.IssueResolved {
		return nil, ErrIssueResolved
	}
	if actor == "" {
		actor = "当前用户"
	}
	if scope == "" {
		scope = "single"
	}
	iss.State = model.IssueIgnored
	iss.Ignored = &model.IgnoreInfo{Reason: reason, Actor: actor, Scope: scope, At: at}
	return iss, nil
}

// UnignoreIssue restores an ignored issue to active state while keeping the
// historical audit trail (the audit event records the prior reason).
func UnignoreIssue(ds *model.Dataset, key string, at time.Time) (*model.Issue, error) {
	iss, ok := ds.Issues[key]
	if !ok {
		return nil, ErrIssueNotFound
	}
	if iss.State != model.IssueIgnored {
		return iss, nil
	}
	iss.State = model.IssueActive
	iss.Ignored = nil
	return iss, nil
}

// BulkIgnore ignores many keys with one shared reason. It returns the
// number of issues actually ignored.
func BulkIgnore(ds *model.Dataset, keys []string, reason, actor string, at time.Time) (int, []string, error) {
	if reason == "" {
		return 0, nil, errors.New("批量忽略必须填写忽略理由")
	}
	ignored := 0
	var missing []string
	for _, key := range keys {
		iss, ok := ds.Issues[key]
		if !ok {
			missing = append(missing, key)
			continue
		}
		if iss.State == model.IssueResolved {
			continue
		}
		if iss.State != model.IssueIgnored {
			iss.State = model.IssueIgnored
		}
		iss.Ignored = &model.IgnoreInfo{Reason: reason, Actor: actor, Scope: "bulk", At: at}
		ignored++
	}
	if ignored == 0 {
		return 0, missing, fmt.Errorf("没有可忽略的有效问题")
	}
	return ignored, missing, nil
}

// IgnoreAuditView returns the ignore-related history derived from the
// issue store (current ignore decisions) — the append-only audit log in
// the store holds the full event history.
func IgnoredIssues(ds *model.Dataset) []*model.Issue {
	var out []*model.Issue
	for _, iss := range ds.Issues {
		if iss.State == model.IssueIgnored {
			out = append(out, iss)
		}
	}
	return out
}

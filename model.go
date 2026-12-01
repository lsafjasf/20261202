package main

import "time"

// Priority levels, ordered high > medium > low.
type Priority string

const (
	PriorityHigh   Priority = "high"
	PriorityMedium Priority = "medium"
	PriorityLow    Priority = "low"
)

func priorityRank(p Priority) int {
	switch p {
	case PriorityHigh:
		return 3
	case PriorityMedium:
		return 2
	default:
		return 1
	}
}

// Message is a single email. MessageID is the RFC822 Message-ID used for
// exact dedupe when the same mail is reported by multiple accounts.
type Message struct {
	ID        string    `json:"id"`
	MessageID string    `json:"messageId"`
	Account   string    `json:"account"`
	From      string    `json:"from"`
	To        []string  `json:"to"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	Date      time.Time `json:"date"`
}

// Override records a manual priority adjustment. It is never overwritten by
// the mock model; re-scoring only touches AutoPriority.
type Override struct {
	Priority Priority  `json:"priority"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}

// PriorityChange is an audit entry: every time the effective priority
// changes we keep the source message and the manual override reason (if any).
type PriorityChange struct {
	At             time.Time `json:"at"`
	From           Priority  `json:"from"`
	To             Priority  `json:"to"`
	SourceMessage  string    `json:"sourceMessage"` // message ID that triggered the change
	SourceAccount  string    `json:"sourceAccount"` // account that reported the source message
	OverrideReason string    `json:"overrideReason,omitempty"`
}

// Thread is a merged conversation. The same thread reported by several
// accounts is deduped/merged into one Thread with all source accounts kept.
type Thread struct {
	ID           string           `json:"id"`
	Key          string           `json:"key"` // normalized subject, merge key
	Subject      string           `json:"subject"`
	Accounts     []string         `json:"accounts"` // source accounts that reported this thread
	Messages     []Message        `json:"messages"`
	AutoPriority Priority         `json:"autoPriority"`
	Reasons      []string         `json:"reasons"`
	Override     *Override        `json:"override,omitempty"`
	History      []PriorityChange `json:"history,omitempty"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// EffectivePriority is what sorting uses: manual override wins.
func (t *Thread) EffectivePriority() Priority {
	if t.Override != nil {
		return t.Override.Priority
	}
	return t.AutoPriority
}

func (t *Thread) latestMessage() *Message {
	if len(t.Messages) == 0 {
		return nil
	}
	return &t.Messages[len(t.Messages)-1]
}

func (t *Thread) hasAccount(account string) bool {
	for _, a := range t.Accounts {
		if a == account {
			return true
		}
	}
	return false
}

func (t *Thread) hasMessageID(messageID string) bool {
	if messageID == "" {
		return false
	}
	for _, m := range t.Messages {
		if m.MessageID == messageID {
			return true
		}
	}
	return false
}

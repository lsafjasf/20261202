package main

// Attachment describes a file attached to a message. Present=false means the
// attachment was referenced but its content is missing (info gap).
type Attachment struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
}

// Message is a single mail in a thread. Arrival is the order the message
// entered the system; SentAt is the timestamp claimed by the sender. The two
// can disagree when mail arrives out of order.
type Message struct {
	ID          string       `json:"id"`
	ThreadID    string       `json:"threadId"`
	From        string       `json:"from"`
	To          []string     `json:"to"`
	Subject     string       `json:"subject"`
	Body        string       `json:"body"`
	SentAt      string       `json:"sentAt"` // RFC3339
	Arrival     int          `json:"arrival"`
	Attachments []Attachment `json:"attachments,omitempty"`
	// CopyOf, when non-empty, marks this message as a duplicate copy of
	// another message ID. Copies are kept, not merged, so locators to the
	// original stay valid.
	CopyOf string `json:"copyOf,omitempty"`
}

// Thread is an ordered (by arrival) collection of messages.
type Thread struct {
	ID       string    `json:"id"`
	Subject  string    `json:"subject"`
	Messages []Message `json:"messages"`
}

// Ref locates the origin of a summary sentence: a message plus the index of
// the sentence inside that message body (0-based).
type Ref struct {
	MessageID string `json:"messageId"`
	Sentence  int    `json:"sentence"`
}

// Item is one summary sentence with its source locators.
type Item struct {
	Text string `json:"text"`
	Refs []Ref  `json:"refs,omitempty"`
}

// Section is a named, individually lockable part of the summary.
type Section struct {
	Key    string `json:"key"` // background | conclusion | todo | gaps
	Title  string `json:"title"`
	Locked bool   `json:"locked"`
	Items  []Item `json:"items"`
}

// Summary is the persisted state for one thread.
type Summary struct {
	ThreadID     string    `json:"threadId"`
	UpdatedAt    string    `json:"updatedAt"`
	BasedOnCount int       `json:"basedOnCount"` // messages included when generated
	Sections     []Section `json:"sections"`
}

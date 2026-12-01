// Package mockmodel is the local stand-in for a hosted agenda model.
// It never touches the network: generation and recalculation run the
// deterministic planner in package agenda and record each "model call".
package mockmodel

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"meeting-agenda/internal/agenda"
)

// Call is a recorded mock-model invocation.
type Call struct {
	ID          string    `json:"id"`
	At          time.Time `json:"at"`
	Kind        string    `json:"kind"` // generate | recalculate
	GoalID      string    `json:"goalId"`
	AttendeeN   int       `json:"attendees"`
	MaterialN   int       `json:"materials"`
	InputItemN  int       `json:"inputItems,omitempty"`
	OutputItemN int       `json:"outputItems"`
	DurationMS  int64     `json:"durationMs"`
	Model       string    `json:"model"`
}

// Client is the local mock model.
type Client struct {
	logger  *slog.Logger
	latency time.Duration

	mu    sync.Mutex
	calls []Call
	seq   int
}

// New creates a mock client with a small simulated inference latency.
func New(logger *slog.Logger, latency time.Duration) *Client {
	if latency <= 0 {
		latency = 200 * time.Millisecond
	}
	return &Client{logger: logger, latency: latency}
}

func (c *Client) wait(ctx context.Context) {
	timer := time.NewTimer(c.latency)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (c *Client) record(call Call) Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	call.ID = "mockcall_" + itoa(c.seq)
	c.calls = append(c.calls, call)
	if len(c.calls) > 50 {
		c.calls = c.calls[len(c.calls)-50:]
	}
	return call
}

// Calls returns the most recent recorded invocations (newest first).
func (c *Client) Calls() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Call, len(c.calls))
	copy(out, c.calls)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// Generate invokes the mock model for a fresh agenda.
func (c *Client) Generate(ctx context.Context, req agenda.GenerateRequest) (*agenda.Agenda, error) {
	start := time.Now()
	c.wait(ctx)
	a, err := agenda.Generate(req)
	elapsed := time.Since(start)
	if err != nil {
		c.logger.Warn("mock model generate failed", "goal", req.GoalID, "err", err)
		return nil, err
	}
	call := c.record(Call{
		At: time.Now(), Kind: "generate", GoalID: req.GoalID,
		AttendeeN: len(req.Attendees), MaterialN: len(req.Materials),
		OutputItemN: len(a.Items), DurationMS: elapsed.Milliseconds(),
		Model: agenda.MockModelName,
	})
	c.logger.Info("mock model call", "call", call.ID, "kind", call.Kind,
		"items", call.OutputItemN, "ms", call.DurationMS)
	return a, nil
}

// Recalculate invokes the mock model to merge current edits with new inputs.
func (c *Client) Recalculate(ctx context.Context, req agenda.RecalcRequest) (*agenda.Agenda, error) {
	start := time.Now()
	c.wait(ctx)
	a, err := agenda.Recalculate(req)
	elapsed := time.Since(start)
	if err != nil {
		c.logger.Warn("mock model recalculate failed", "goal", req.GoalID, "err", err)
		return nil, err
	}
	call := c.record(Call{
		At: time.Now(), Kind: "recalculate", GoalID: req.GoalID,
		AttendeeN: len(req.Attendees), MaterialN: len(req.Materials),
		InputItemN: len(req.Items), OutputItemN: len(a.Items),
		DurationMS: elapsed.Milliseconds(), Model: agenda.MockModelName,
	})
	c.logger.Info("mock model call", "call", call.ID, "kind", call.Kind,
		"inputItems", call.InputItemN, "outputItems", call.OutputItemN, "ms", call.DurationMS)
	return a, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

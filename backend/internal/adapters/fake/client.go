// Package fake is a test/e2e-only LLM provider. It reads a scripted event
// sequence from a JSON file and streams those events back to the agent loop
// with optional realistic per-event delays. Activated via
// PLANTRY_AI_PROVIDER=fake + PLANTRY_AI_FAKE_SCRIPT=<path>.
package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
)

// Script is the file-backed scenario the fake provider replays. Each call to
// Stream consumes one Turn; additional calls beyond len(Turns) return an
// error.
type Script struct {
	Turns []Turn `json:"turns"`
	// Capabilities is what the client reports through llm.Capabilities.
	Capabilities ScriptedCapabilities `json:"capabilities"`
}

// ScriptedCapabilities is the script-level capability switch (D21).
type ScriptedCapabilities struct {
	WebSearch bool `json:"web_search"`
}

// Turn is a single assistant turn in the script.
//
// MatchUser and ForTool split the script into sequences, each with its own
// cursor. A turn with neither belongs to the default sequence (the old
// rules). MatchUser turns replay only when the conversation's latest user
// text contains the value (case-insensitive); ForTool turns replay only for a
// request whose ToolChoice names that tool, without touching the chat cursor.
type Turn struct {
	MatchUser  string          `json:"match_user,omitempty"`
	ForTool    string          `json:"for_tool,omitempty"`
	Events     []ScriptedEvent `json:"events"`
	StopReason string          `json:"stop_reason"` // "end_turn" | "tool_use" | ...
	// Message is the assembled final assistant message for this turn. Its
	// content blocks are what the loop will see; events are for UI only.
	Message ScriptedMessage `json:"message"`
	Usage   ScriptedUsage   `json:"usage"`
	// SearchResults and WebSearchRequests simulate a server-side web search:
	// the pages it returned and the searches billed (also in Usage). A
	// stop_reason of "pause_turn" simulates a paused long server-tool turn.
	SearchResults     []llm.SearchResult `json:"search_results,omitempty"`
	WebSearchRequests int                `json:"web_search_requests,omitempty"`
	// ContainerID and ContainerExpiresAt simulate the code execution
	// container of a programmatic tool calling turn.
	ContainerID        string    `json:"container_id,omitempty"`
	ContainerExpiresAt time.Time `json:"container_expires_at,omitempty"`
}

// ScriptedEvent is one canonical Event to emit, with optional pre-delay.
type ScriptedEvent struct {
	DelayMs int `json:"delay_ms"`
	// HoldUntilFile blocks the event until that file exists (the test creates
	// it to release the turn). Bounded by maxHold and the request context.
	HoldUntilFile string          `json:"hold_until_file,omitempty"`
	Type          string          `json:"type"`
	Payload       json.RawMessage `json:"payload"`
}

// ScriptedMessage is the assembled assistant message the loop will treat as
// the turn's result.
type ScriptedMessage struct {
	Content []ScriptedBlock `json:"content"`
}

// ScriptedBlock mirrors llm.ContentBlock with convenient field names.
type ScriptedBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	ToolName  string          `json:"tool_name,omitempty"`
	ToolInput json.RawMessage `json:"tool_input,omitempty"`
	// Raw is a "server" block's provider JSON (D2), replayed verbatim.
	Raw json.RawMessage `json:"raw,omitempty"`
	// Caller marks a tool_use made from code (programmatic tool calling).
	Caller *llm.Caller `json:"caller,omitempty"`
}

// ScriptedUsage matches llm.Usage.
type ScriptedUsage struct {
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
}

// Client implements llm.Client backed by a scripted file.
//
// Turn selection is per-invocation: a tool-use turn advances to the next turn
// on the next Stream() call, and the very last turn is reused indefinitely.
// This keeps chat sessions self-terminating (so a test doesn't hang) while
// allowing later chat requests in the same process to replay the script.
// A request that ends in a plain user message always restarts at turn 0.
type Client struct {
	path   string
	script *Script
	// cursors holds one position per sequence (see sequence).
	cursors map[string]int
	// requests records every request received, in call order.
	requests []llm.Request
	mu       sync.Mutex
}

// New loads the script and returns a Client. Returns an error if the file
// can't be read or parsed.
func New(path string) (*Client, error) {
	c := &Client{path: path}
	if err := c.reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// NewFromScript creates a Client from an already-loaded Script. Handy for tests.
func NewFromScript(s *Script) *Client { return &Client{script: s} }

// Requests returns a copy of every request received by Stream and Complete,
// in call order. The copy is shallow: slices inside each Request are shared.
func (c *Client) Requests() []llm.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]llm.Request(nil), c.requests...)
}

func (c *Client) reload() error {
	data, err := os.ReadFile(c.path)
	if err != nil {
		return fmt.Errorf("fake: read script: %w", err)
	}
	var s Script
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("fake: parse script: %w", err)
	}
	c.script = &s
	return nil
}

// WebSearch implements llm.Capabilities from the script's capabilities.
func (c *Client) WebSearch(context.Context, string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.script != nil && c.script.Capabilities.WebSearch, nil
}

// Complete implements llm.Client.Complete. It delegates to Stream, which
// records the request.
func (c *Client) Complete(ctx context.Context, req llm.Request) (string, error) {
	events := make(chan llm.Event, 16)
	done := make(chan struct{})
	go func() {
		for range events {
		}
		close(done)
	}()
	resp, err := c.Stream(ctx, req, events)
	<-done
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", fmt.Errorf("fake: nil response")
	}
	var sb strings.Builder
	for _, block := range resp.Message.Content {
		if block.Type == llm.ContentTypeText {
			sb.WriteString(block.Text)
		}
	}
	return sb.String(), nil
}

// Stream replays the next scripted turn. The final turn is reused for any
// subsequent calls, so later chat sessions still see a valid terminal turn
// without needing to reload the script.
func (c *Client) Stream(ctx context.Context, req llm.Request, out chan<- llm.Event) (*llm.Response, error) {
	defer close(out)
	c.mu.Lock()
	c.requests = append(c.requests, req)
	if c.script == nil || len(c.script.Turns) == 0 {
		c.mu.Unlock()
		return nil, fmt.Errorf("fake: empty script")
	}
	key, turns := c.sequence(req)
	if len(turns) == 0 {
		c.mu.Unlock()
		return nil, fmt.Errorf("fake: no scripted turns for %q", key)
	}
	if c.cursors == nil {
		c.cursors = map[string]int{}
	}
	// A request whose last message is a plain user message starts a new
	// user turn, so it begins at turn 0 of its sequence regardless of any
	// abandoned session.
	if startsNewTurn(req) {
		c.cursors[key] = 0
	}
	idx := c.cursors[key]
	if idx >= len(turns) {
		idx = len(turns) - 1
	}
	turn := turns[idx]
	// Advance to the next turn for subsequent calls.
	if c.cursors[key] < len(turns) {
		c.cursors[key]++
	}
	// A terminal turn (end_turn / empty stop_reason) resets the sequence so the
	// next chat session starts fresh. tool_use turns keep advancing.
	if turn.StopReason == "" || turn.StopReason == "end_turn" {
		c.cursors[key] = 0
	}
	call := c.cursors[key]
	c.mu.Unlock()

	for _, e := range turn.Events {
		if e.HoldUntilFile != "" {
			if err := holdUntilFile(ctx, e.HoldUntilFile); err != nil {
				return nil, err
			}
		}
		if e.DelayMs > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(e.DelayMs) * time.Millisecond):
			}
		}
		payload, err := decodePayload(e.Type, e.Payload)
		if err != nil {
			return nil, fmt.Errorf("fake: event %d %s: %w", call, e.Type, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case out <- llm.Event{Type: llm.EventType(e.Type), Payload: payload}:
		}
	}
	return &llm.Response{
		Message:    assembleMessage(turn.Message),
		StopReason: mapStopReason(turn.StopReason),
		Usage: llm.Usage{
			InputTokens: turn.Usage.InputTokens, OutputTokens: turn.Usage.OutputTokens,
			CacheReadTokens: turn.Usage.CacheReadTokens, CacheWriteTokens: turn.Usage.CacheWriteTokens,
			WebSearchRequests: turn.WebSearchRequests,
		},
		SearchResults:      turn.SearchResults,
		ContainerID:        turn.ContainerID,
		ContainerExpiresAt: turn.ContainerExpiresAt,
	}, nil
}

// maxHold bounds a held event so a test that dies without releasing it cannot
// hang the run forever.
var maxHold = 2 * time.Minute

// holdUntilFile blocks until path exists, ctx ends or maxHold passes.
func holdUntilFile(ctx context.Context, path string) error {
	deadline := time.NewTimer(maxHold)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("fake: hold on %s not released within %s", path, maxHold)
		case <-tick.C:
		}
	}
}

// sequence picks the turns a request replays and the cursor key for them: the
// for_tool turns when the request forces (or, with auto choice, offers) that tool, else the first match_user
// sequence whose value the latest user text contains, else the default turns.
func (c *Client) sequence(req llm.Request) (string, []Turn) {
	pick := func(key string, ok func(Turn) bool) (string, []Turn) {
		var turns []Turn
		for _, t := range c.script.Turns {
			if ok(t) {
				turns = append(turns, t)
			}
		}
		return key, turns
	}
	if req.ToolChoice != nil && req.ToolChoice.Name != "" {
		name := req.ToolChoice.Name
		if k, turns := pick("tool:"+name, func(t Turn) bool { return t.ForTool == name }); len(turns) > 0 {
			return k, turns
		}
	}
	if req.ToolChoice == nil {
		// Auto tool choice: a for_tool turn also serves a request that
		// offers that tool (the planner offers evaluate_plan and submit_plan).
		for _, tl := range req.Tools {
			name := tl.Name
			if k, turns := pick("tool:"+name, func(t Turn) bool { return t.ForTool == name }); len(turns) > 0 {
				return k, turns
			}
		}
	}
	text := strings.ToLower(latestUserText(req))
	for _, t := range c.script.Turns {
		if t.ForTool == "" && t.MatchUser != "" && strings.Contains(text, strings.ToLower(t.MatchUser)) {
			m := t.MatchUser
			return pick("user:"+m, func(t Turn) bool { return t.ForTool == "" && t.MatchUser == m })
		}
	}
	return pick("", func(t Turn) bool { return t.ForTool == "" && t.MatchUser == "" })
}

// latestUserText is the text of the conversation's last user message that
// carries text (tool_result carriers have none).
func latestUserText(req llm.Request) string {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role != llm.RoleUser {
			continue
		}
		var sb strings.Builder
		for _, b := range m.Content {
			if b.Type == llm.ContentTypeText {
				sb.WriteString(b.Text)
			}
		}
		if sb.Len() > 0 {
			return sb.String()
		}
	}
	return ""
}

// startsNewTurn reports whether a chat request (one that carries tools) ends in
// a user message that is not a tool_result carrier. Tool-less one-shot calls
// (Complete) script sequential turns and keep the cursor as-is.
func startsNewTurn(req llm.Request) bool {
	if len(req.Tools) == 0 || len(req.Messages) == 0 {
		return false
	}
	last := req.Messages[len(req.Messages)-1]
	if last.Role != llm.RoleUser {
		return false
	}
	for _, b := range last.Content {
		if b.Type == llm.ContentTypeToolResult {
			return false
		}
	}
	return true
}

func decodePayload(evtType string, raw json.RawMessage) (any, error) {
	// Decode based on event type so downstream consumers can type-assert cleanly.
	switch llm.EventType(evtType) {
	case llm.EventMessageStart:
		var p llm.MessageStartPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		return p, nil
	case llm.EventAssistantDelta:
		var p llm.AssistantDeltaPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		return p, nil
	case llm.EventToolCallStart:
		var p llm.ToolCallStartPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		return p, nil
	case llm.EventToolCallDelta:
		var p llm.ToolCallDeltaPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		return p, nil
	default:
		// Unknown types flow through with the raw payload for forward compat.
		return raw, nil
	}
}

func assembleMessage(m ScriptedMessage) llm.Message {
	content := make([]llm.ContentBlock, len(m.Content))
	for i, b := range m.Content {
		switch b.Type {
		case "tool_use":
			input := b.ToolInput
			if len(input) == 0 {
				input = json.RawMessage("{}")
			}
			content[i] = llm.ContentBlock{
				Type: llm.ContentTypeToolUse, ToolUseID: b.ToolUseID,
				ToolUseName: b.ToolName, ToolUseInput: input, Caller: b.Caller,
			}
		case "server":
			content[i] = llm.ContentBlock{Type: llm.ContentTypeServer, Raw: b.Raw}
		default:
			content[i] = llm.ContentBlock{Type: llm.ContentTypeText, Text: b.Text}
		}
	}
	return llm.Message{Role: llm.RoleAssistant, Content: content}
}

func mapStopReason(s string) llm.StopReason {
	switch s {
	case "tool_use":
		return llm.StopReasonToolUse
	case "max_tokens":
		return llm.StopReasonMaxTokens
	case "refusal":
		return llm.StopReasonRefusal
	case "pause_turn":
		return llm.StopReasonPauseTurn
	default:
		return llm.StopReasonEndTurn
	}
}

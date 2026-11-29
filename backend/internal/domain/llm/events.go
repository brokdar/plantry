package llm

import "encoding/json"

// EventType identifies a canonical streaming event produced by an LLM adapter
// or the agent loop. This vocabulary is vendor-neutral: adapters translate
// provider-specific wire events into these types.
type EventType string

const (
	// Emitted once at the start of a chat session after the conversation row
	// has been resolved or created, so the client can capture the id for
	// subsequent turns.
	EventConversationReady EventType = "conversation_ready"

	// Emitted once at the start of a new assistant turn.
	EventMessageStart EventType = "message_start"

	// Incremental text chunk from the assistant.
	EventAssistantDelta EventType = "assistant_delta"

	// First signal that the assistant is emitting a tool call (carries id + name).
	EventToolCallStart EventType = "tool_call_start"

	// Incremental JSON chunk for a tool call's input arguments.
	EventToolCallDelta EventType = "tool_call_delta"

	// Agent-loop-side: a tool is about to execute.
	EventToolExecStart EventType = "tool_exec_start"

	// Agent-loop-side: tool execution finished with ok|error status.
	EventToolExecEnd EventType = "tool_exec_end"

	// Agent-loop-side: the tool result payload, ready to feed back to the model.
	EventToolResult EventType = "tool_result"

	// Agent-loop-side: a tool call changed the plan; the change line (with
	// its Undo) and the cue to reload the plan views (Phase 4 D13, D16).
	EventChange EventType = "change"

	// Agent-loop-side: an unlock tool call previewed confirmed rows; the
	// user's yes in a later message lets the agent unlock them (D6).
	EventUnlockRequest EventType = "unlock_request"

	// Terminal success event.
	EventDone EventType = "done"

	// Terminal error event.
	EventError EventType = "error"
)

// Event is a single streaming event emitted to the agent loop or SSE client.
// Exactly one of the typed Payload fields on the receiver side must be read
// based on Type — see the payload struct types below.
type Event struct {
	Type    EventType
	Payload any
}

// ConversationReadyPayload accompanies EventConversationReady.
type ConversationReadyPayload struct {
	ConversationID int64 `json:"conversation_id"`
}

// MessageStartPayload accompanies EventMessageStart.
type MessageStartPayload struct {
	Model string `json:"model"`
}

// AssistantDeltaPayload accompanies EventAssistantDelta.
type AssistantDeltaPayload struct {
	Text string `json:"text"`
}

// ToolCallStartPayload accompanies EventToolCallStart.
type ToolCallStartPayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ToolCallDeltaPayload accompanies EventToolCallDelta.
type ToolCallDeltaPayload struct {
	ID       string `json:"id"`
	ArgsJSON string `json:"args_json"`
}

// ToolExecStartPayload accompanies EventToolExecStart.
type ToolExecStartPayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ToolExecStatus reports success/failure of a tool run.
type ToolExecStatus string

const (
	ToolExecStatusOK    ToolExecStatus = "ok"
	ToolExecStatusError ToolExecStatus = "error"
)

// ToolExecEndPayload accompanies EventToolExecEnd.
type ToolExecEndPayload struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Status     ToolExecStatus `json:"status"`
	DurationMs int64          `json:"duration_ms"`
}

// ToolResultPayload accompanies EventToolResult.
type ToolResultPayload struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Output  json.RawMessage `json:"output"`
	IsError bool            `json:"is_error"`
}

// ChangePayload accompanies EventChange: one plan-writing tool call. The
// client renders assistant.change.<text_key> with params (display names and
// dates) and offers Undo when undoable.
type ChangePayload struct {
	ID         int64          `json:"id"`
	RunID      int64          `json:"run_id"`
	Tool       string         `json:"tool"`
	TextKey    string         `json:"text_key"`
	Params     map[string]any `json:"params"`
	Dates      []string       `json:"dates"`
	PlateIDs   []int64        `json:"plate_ids"`
	SessionIDs []int64        `json:"session_ids"`
	Undoable   bool           `json:"undoable"`
	// UndoBlocked is "confirmed" when a plate or session of the change is
	// confirmed now (undo would be refused with error.ai.change_confirmed),
	// else null.
	UndoBlocked *string `json:"undo_blocked"`
	// Recorded is false when the change was made but could not be saved: it
	// has no id and cannot be undone (the tool result carries
	// warning "change_not_recorded").
	Recorded bool `json:"recorded"`
	// Cells are the cells the change touched, each with what it held before
	// and after and the state of its undo group; [] when it touched none.
	Cells []ChangeCell `json:"cells"`
}

// ChangeCell is one cell a change touched (assistant traceability).
// Group is the undo group index within the change: cells that share a plate
// or a cook session are undone together. State is applied, undone, stale or
// confirmed.
type ChangeCell struct {
	Key     string          `json:"key"`
	Date    string          `json:"date"`
	SlotID  int64           `json:"slot_id"`
	SlotKey string          `json:"slot_key"`
	Group   int             `json:"group"`
	Before  ChangeCellState `json:"before"`
	After   ChangeCellState `json:"after"`
	State   string          `json:"state"`
}

// Cell kinds and states of a ChangeCell.
const (
	CellKindPlate   = "plate"
	CellKindEmpty   = "empty"
	CellKindNoPlate = "no_plate"

	CellStateApplied   = "applied"
	CellStateUndone    = "undone"
	CellStateStale     = "stale"
	CellStateConfirmed = "confirmed"
)

// ChangeCellState is a cell's content at one point: the plate's foods, its
// eaters and, for a cook cell, the batch's portions and frozen portions
// (null when the cell is no cook cell). From is the cell a moved plate came
// from.
type ChangeCellState struct {
	Kind     string           `json:"kind"`
	Foods    []ChangeCellFood `json:"foods"`
	Eaters   *float64         `json:"eaters"`
	Portions *float64         `json:"portions"`
	Frozen   *float64         `json:"frozen"`
	From     string           `json:"from,omitempty"`
}

// ChangeCellFood is one food on a plate with its position (main, side, extra).
type ChangeCellFood struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// UnlockRequestPayload accompanies EventUnlockRequest: the rows the unlock
// would return to draft.
type UnlockRequestPayload struct {
	Rows []UnlockRow `json:"rows"`
}

// UnlockRow is one cell of an unlock request and the food names on it.
type UnlockRow struct {
	Date   string   `json:"date"`
	SlotID int64    `json:"slot_id"`
	Names  []string `json:"names"`
}

// DonePayload accompanies EventDone.
type DonePayload struct {
	StopReason     StopReason `json:"stop_reason"`
	Usage          Usage      `json:"usage"`
	IterationCount int        `json:"iteration_count"`
}

// StreamErrorPayload accompanies EventError.
type StreamErrorPayload struct {
	MessageKey string `json:"message_key"`
	Message    string `json:"message"`
}

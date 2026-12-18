// Canonical assistant streaming event vocabulary — mirrors Go's internal/domain/llm/events.go.
// Every SSE frame from /api/ai/chat carries one of these event types and a
// matching payload shape.

export type ChatEventType =
  | "conversation_ready"
  | "run_started"
  | "message_start"
  | "assistant_delta"
  | "tool_call_start"
  | "tool_call_delta"
  | "tool_exec_start"
  | "tool_exec_end"
  | "tool_result"
  | "change"
  | "unlock_request"
  | "done"
  | "error"

export interface ConversationReadyPayload {
  conversation_id: number
}
/** Sent once the turn's AI run exists. */
export interface RunStartedPayload {
  run_id: number
}
export interface MessageStartPayload {
  model: string
}
export interface AssistantDeltaPayload {
  text: string
}
export interface ToolCallStartPayload {
  id: string
  name: string
}
export interface ToolCallDeltaPayload {
  id: string
  args_json: string
}
export interface ToolExecStartPayload {
  id: string
  name: string
}
export interface ToolExecEndPayload {
  id: string
  name: string
  status: "ok" | "error"
  duration_ms: number
  /** What the call did, in parts to translate (absent from older servers). */
  step?: StepFact
}
export type StepKind = "read" | "check" | "write" | "other"
export type StepStatus = "ok" | "partial" | "error" | "preview"
/** A checker issue as a write's step carries it (no fix options). */
export interface StepIssue {
  rule: string
  code: string
  severity: string
  date?: string
  slot_id?: number
  params?: Record<string, string | number>
}
/** One tool call told in parts: `assistant.step.<text_key>` with `params`,
 *  the plan checks a write ran, and the `error.*` key of a failure. */
export interface StepFact {
  run_id: number
  seq: number
  tool_use_id: string
  tool: string
  kind: StepKind
  text_key: string
  params: Record<string, string | number>
  status: StepStatus
  message_key?: string
  issues?: { new: StepIssue[]; resolved: StepIssue[] }
  change_id?: number
  duration_ms: number
}
export interface ToolResultPayload {
  id: string
  name: string
  /** A JSON object result carries `change_id` (see ToolResultChange) when the
   *  call made a recorded change, success or error alike. */
  output: unknown
  is_error: boolean
}
/** What a tool result's JSON object adds when the call made a change. */
export interface ToolResultChange {
  /** The id of the recorded change the call made. */
  change_id?: number
  /** `change_not_recorded`: the change was made but could not be saved. */
  warning?: string
}
/** One applied agent write: a display line plus what undo needs (Phase 4 §3.1).
 *  `params` carry display names and dates, never ids only. */
/** One food on a changed cell's plate. */
export interface ChangeCellFood {
  name: string
  role: string
}
/** A cell's content before or after a change. `portions`/`frozen` are set
 *  for a cook cell; `from` is the cell a moved plate came from. */
export interface ChangeCellState {
  kind: "plate" | "empty" | "no_plate"
  foods: ChangeCellFood[]
  eaters: number | null
  portions: number | null
  frozen: number | null
  from?: string
}
/** A cell a change touched, with the state of its undo group. */
export interface ChangeCell {
  key: string
  date: string
  slot_id: number
  slot_key: string
  group: number
  before: ChangeCellState
  after: ChangeCellState
  state: "applied" | "undone" | "stale" | "confirmed"
}
export interface Change {
  id: number
  run_id: number
  tool: string
  text_key: string
  params: Record<
    string,
    string | number | boolean | null | Record<string, unknown>[]
  >
  dates: string[]
  plate_ids: number[]
  session_ids: number[]
  undoable: boolean
  /** `confirmed`: a plate or session of the change is confirmed now, so
   *  undo is refused; null otherwise. */
  undo_blocked: "confirmed" | null
  /** false: the change was made but not saved (`id` 0, not undoable). */
  recorded: boolean
  /** The cells the change touched (absent on a payload from before). */
  cells?: ChangeCell[]
}
export type ChangePayload = Change
export interface UnlockRequestRow {
  date: string
  slot_id: number
  names: string[]
}
export interface UnlockRequestPayload {
  rows: UnlockRequestRow[]
}
export interface DonePayload {
  stop_reason: string
  usage?: {
    input_tokens?: number
    output_tokens?: number
    cache_read_tokens?: number
  }
  iteration_count: number
}
export interface StreamErrorPayload {
  message_key: string
  message: string
}

export type ChatEvent =
  | { type: "conversation_ready"; data: ConversationReadyPayload }
  | { type: "run_started"; data: RunStartedPayload }
  | { type: "message_start"; data: MessageStartPayload }
  | { type: "assistant_delta"; data: AssistantDeltaPayload }
  | { type: "tool_call_start"; data: ToolCallStartPayload }
  | { type: "tool_call_delta"; data: ToolCallDeltaPayload }
  | { type: "tool_exec_start"; data: ToolExecStartPayload }
  | { type: "tool_exec_end"; data: ToolExecEndPayload }
  | { type: "tool_result"; data: ToolResultPayload }
  | { type: "change"; data: ChangePayload }
  | { type: "unlock_request"; data: UnlockRequestPayload }
  | { type: "done"; data: DonePayload }
  | { type: "error"; data: StreamErrorPayload }

export interface ChatRequest {
  conversation_id?: number
  message: string
  /** The browser's date (YYYY-MM-DD). */
  today: string
  /** Start of the planning window the board shows (YYYY-MM-DD). */
  start: string
  /** The meal (date and slot) or day (date only) the assistant was opened
   *  from (plan redesign D18). */
  focus?: ChatFocus
}

export interface ChatFocus {
  date: string
  slot_id?: number
}

export interface ConversationSummary {
  id: number
  title?: string
  created_at: string
  updated_at: string
}

export interface ConversationMessage {
  id: number
  role: "system" | "user" | "assistant" | "tool" | "error"
  content: unknown
  created_at: string
}

/** A change as stored on the conversation: `undone_at` is set once undone. */
export interface ConversationChange extends Change {
  undone_at: string | null
}

export interface ConversationDetail extends ConversationSummary {
  messages: ConversationMessage[]
  changes: ConversationChange[]
  /** The facts of the tool calls, by run then seq (absent on an older
   *  server). */
  steps?: StepFact[]
}

export interface UndoChangeResult {
  plate_ids: number[]
  session_ids: number[]
  /** Keys of the cells the call undid. */
  cells?: string[]
}

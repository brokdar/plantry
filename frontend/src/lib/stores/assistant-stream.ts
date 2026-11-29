// External store for the assistant: the in-flight turn (text, status line),
// the changes the agent applied, a pending unlock request and the
// per-line undo state. Bypasses TanStack Query so per-token deltas don't cause
// a re-render storm; read via useSyncExternalStore. Server data (conversations)
// stays in TanStack Query. Open/closed lives in the URL (D15), not here.

import { useSyncExternalStore } from "react"

import type { Step } from "../assistant/steps"
import type { ToolFailure } from "../assistant/transcript"
import type {
  Change,
  StepFact,
  UnlockRequestPayload,
} from "../domain/assistantEvents"

/** State of one change line: `undoing` while the request runs, `undone` once
 *  reverted, `stale` when later edits make the revert unsafe, `confirmed` when
 *  its rows were accepted since, `nothing_to_undo` when the change altered
 *  nothing. */
export type ChangeLineState =
  | "undoing"
  | "undone"
  | "stale"
  | "confirmed"
  | "nothing_to_undo"

export interface AssistantStreamState {
  text: string
  /** Name of the tool currently executing, or null. */
  status: string | null
  changes: Change[]
  /** Tool calls of the turn in flight that failed. */
  failures: ToolFailure[]
  /** The tool calls of the turn in flight, in order. */
  steps: Step[]
  /** The AI run of the turn in flight, for the Insights link. */
  runId: number | null
  /** The turn ended with an `error` event: the stream itself ended
   *  normally, so this is what keeps "Reply ready" from being announced. */
  errored: boolean
  unlockRequest: UnlockRequestPayload | null
  lineStates: Record<number, ChangeLineState>
  conversationId: number | null
  draft: string
  /** The message just sent, shown at once; `userCount` is how many user
   *  messages the loaded conversation held at send time. Dropped once the
   *  refetched conversation holds one more. */
  pendingUser: { text: string; userCount: number } | null
  /** The send failed before streaming began: the text and the error's
   *  message key, shown as an error bubble with Retry. */
  sendError: { text: string; messageKey: string } | null
}

const initial: AssistantStreamState = {
  text: "",
  status: null,
  changes: [],
  failures: [],
  steps: [],
  runId: null,
  errored: false,
  unlockRequest: null,
  lineStates: {},
  conversationId: null,
  draft: "",
  pendingUser: null,
  sendError: null,
}

let state: AssistantStreamState = initial
const listeners = new Set<() => void>()

function set(patch: Partial<AssistantStreamState>) {
  state = { ...state, ...patch }
  for (const l of listeners) l()
}

export const assistantStream = {
  get(): AssistantStreamState {
    return state
  },
  subscribe(l: () => void) {
    listeners.add(l)
    return () => listeners.delete(l)
  },
  /** Start of a new run: clears the turn, keeps conversation, draft and the
   *  change lines' states (a stale line must not offer Undo again). */
  reset() {
    set({
      text: "",
      status: null,
      changes: [],
      failures: [],
      steps: [],
      runId: null,
      errored: false,
      unlockRequest: null,
      pendingUser: null,
      sendError: null,
    })
  },
  setPendingUser(pending: { text: string; userCount: number } | null) {
    set({ pendingUser: pending })
  },
  setSendError(err: { text: string; messageKey: string } | null) {
    set({ sendError: err })
  },
  /** Clears the in-flight text only (each message_start) so earlier
   *  changes of the same run stay visible. */
  resetText() {
    set({ text: "" })
  },
  appendText(delta: string) {
    set({ text: state.text + delta })
  },
  setStatus(status: string | null) {
    set({ status })
  },
  addChange(change: Change) {
    // Unrecorded changes all have id 0: each one is its own line.
    if (change.recorded && state.changes.some((c) => c.id === change.id)) return
    set({ changes: [...state.changes, change] })
  },
  addFailure(failure: ToolFailure) {
    if (state.failures.some((f) => f.id === failure.id)) return
    set({ failures: [...state.failures, failure] })
  },
  setRunId(runId: number) {
    set({ runId })
  },
  /** A tool call began: its step runs until `tool_exec_end`. */
  startStep(id: string, tool: string) {
    if (state.steps.some((x) => x.id === id && x.phase === "running")) return
    set({ steps: [...state.steps, { id, tool, phase: "running" }] })
  },
  /** The tool call ended; its fact (when the server sent one) words it. */
  endStep(id: string, failed: boolean, fact?: StepFact) {
    let at = -1
    state.steps.forEach((x, i) => {
      if (x.id === id && x.phase === "running") at = i
    })
    if (at < 0) return
    const next = [...state.steps]
    const bad = failed || fact?.status === "error"
    next[at] = { ...next[at], phase: bad ? "error" : "done", fact }
    set({ steps: next })
  },
  /** The turn ended early (an `error` event, a Stop, a dropped stream): the
   *  step still running shows "Stopped". */
  stopRunning() {
    if (!state.steps.some((x) => x.phase === "running")) return
    set({
      steps: state.steps.map((x) =>
        x.phase === "running" ? { ...x, phase: "stopped" } : x
      ),
    })
  },
  setErrored(errored: boolean) {
    set({ errored })
  },
  setUnlockRequest(req: UnlockRequestPayload | null) {
    set({ unlockRequest: req })
  },
  setLineState(id: number, line: ChangeLineState | null) {
    const next = { ...state.lineStates }
    if (line === null) delete next[id]
    else next[id] = line
    set({ lineStates: next })
  },
  setConversation(id: number | null) {
    set({ conversationId: id })
  },
  setDraft(draft: string) {
    set({ draft })
  },
  /** Back to the empty assistant (tests, new conversation). */
  clear() {
    state = initial
    for (const l of listeners) l()
  },
}

export function useAssistantStreamState(): AssistantStreamState {
  return useSyncExternalStore(assistantStream.subscribe, assistantStream.get)
}

const noChange = null

/** The newest change of the current turn (the board pulses its cells, D17). */
export function useLastChange(): Change | null {
  return useSyncExternalStore(assistantStream.subscribe, () => {
    return state.changes.at(-1) ?? noChange
  })
}

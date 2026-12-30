import type { FoodEventUndo } from "@/lib/api/foods"
import type { FoodRuleOffer } from "@/lib/api/food-rules"
import type { Statement } from "@/lib/api/taste"
import type {
  ConversationChange,
  ConversationMessage,
  ToolResultChange,
  UnlockRequestPayload,
} from "@/lib/domain/assistantEvents"

interface Block {
  type?: string
  text?: string
  tool_use_id?: string
  tool_use_name?: string
  tool_result_id?: string
  tool_result_is_error?: boolean
  tool_result_content?: unknown
}

function blocksOf(m: ConversationMessage): Block[] {
  return Array.isArray(m.content) ? (m.content as Block[]) : []
}

export interface TranscriptTurn {
  message: ConversationMessage
  /** The turn's prose; tool calls and results never appear (D16). */
  text: string
  /** Changes made by the tool calls of this turn. */
  changes: ConversationChange[]
  /** Failed tool calls of the whole user turn (every assistant message up
   *  to the next user message), one failure line each; held by the message
   *  of the turn's last change, or its last message when it made none. */
  failures: ToolFailure[]
  /** The user turn also applied a change, so its failures read muted. */
  partial: boolean
  /** Recipe changes the tool calls of this turn saved, each with its Undo
   *  token (create_variant, edit_recipe, set_recipe_attributes). */
  recipeChanges: RecipeChange[]
  /** Taste or health statements the turn's record_preference calls
   *  proposed; each shows [Always] / [Just this week] chips (TASTE-8). Also
   *  the food rules offer_food_rule offers. Held by the user turn's last
   *  message. */
  statements: StatementProposal[]
}

/** A statement waiting for the user's tap. */
export interface StatementProposal {
  /** The tool call's id. */
  id: string
  statement: Statement | FoodRuleOffer
}

const RECIPE_TOOLS = ["create_variant", "edit_recipe", "set_recipe_attributes"]

/** A saved recipe change of the chat: what the call was and how to undo it. */
export interface RecipeChange {
  /** The tool call's id. */
  id: string
  tool: string
  recipeId?: number
  undo: FoodEventUndo
}

/** A tool call that did not do what was asked: an error result, or a run
 *  that ended neither ok nor partial. */
export interface ToolFailure {
  /** The tool call's id. */
  id: string
  tool: string
}

export interface Transcript {
  turns: TranscriptTurn[]
  /** Changes no turn's tool call could be matched to; shown last. */
  rest: ConversationChange[]
  /** The unlock the assistant asked about and the user has not answered. */
  pendingUnlock: UnlockRequestPayload | null
}

/** A tool result's content as an object: the backend stores it as JSON,
 *  possibly still as text. */
function parsedResult(content: unknown): Record<string, unknown> | null {
  let v = content
  if (typeof v === "string") {
    try {
      v = JSON.parse(v)
    } catch {
      return null
    }
  }
  return v && typeof v === "object" ? (v as Record<string, unknown>) : null
}

const PREVIEW = "needs_user_confirmation"
const NOT_RECORDED = "change_not_recorded"

/** Whether a tool result is a failure: an error, or a run (regenerate) that
 *  ended in neither ok nor partial. An unlock preview is neither. */
export function toolFailed(isError: boolean, content: unknown): boolean {
  if (isError) return true
  const result = parsedResult(content)
  // A refused write (not a dry run) reports saved:false.
  if (result?.saved === false && result.dry_run !== true) return true
  const status = result?.status
  // A run status is one word (`error`, `timeout`); apply_changes' `status`
  // is a sentence ("Saved: the change is in the plan"), not a verdict.
  return (
    typeof status === "string" &&
    /^[a-z_]+$/.test(status) &&
    status !== PREVIEW &&
    status !== "ok" &&
    status !== "partial"
  )
}

/** A change's tool is its call's name, or the call's name plus the kind it
 *  acted on (`regenerate` makes `regenerate_side`). Only the fallback for
 *  results that carry no `change_id`. */
function sameTool(change: string, call: string | undefined): boolean {
  return (
    call !== undefined && (change === call || change.startsWith(call + "_"))
  )
}

/** The rows of an unlock preview result, or null for any other result. */
function previewRows(b: Block): UnlockRequestPayload | null {
  const r = parsedResult(b.tool_result_content)
  if (r?.status !== PREVIEW) return null
  return {
    rows: (Array.isArray(r.rows) ? r.rows : []) as UnlockRequestPayload["rows"],
  }
}

/**
 * The persisted conversation as the panel shows it: text turns, each
 * followed by the change lines its tool calls made. A tool result names the
 * change its call made (`change_id`), success or error alike; that is how
 * a change finds its call. Results without a `change_id` (stored before
 * the backend wrote it) fall back to matching the remaining changes
 * (ascending id) to the calls in order by tool name.
 */
export function buildTranscript(
  messages: ConversationMessage[],
  changes: ConversationChange[]
): Transcript {
  // Per call: the change its result names, whether it failed, and whether
  // it can have made a change the result does not name. A call is keyed by
  // its position, not its id: a result belongs to the latest call with that
  // id before it, so ids reused across turns stay apart.
  const keyOf = new Map<Block, string>()
  const latest = new Map<string, string>()
  const changeOf = new Map<string, number>()
  const noChange = new Set<string>()
  const failed = new Set<string>()
  const recipeUndo = new Map<string, FoodEventUndo>()
  const recipeIdOf = new Map<string, number>()
  const statementOf = new Map<string, StatementProposal["statement"]>()
  let pendingUnlock: UnlockRequestPayload | null = null
  let n = 0
  for (const m of messages) {
    if (m.role === "user") pendingUnlock = null
    for (const b of blocksOf(m)) {
      if (b.type === "tool_use") {
        const key = `call-${n++}`
        keyOf.set(b, key)
        latest.set(b.tool_use_id ?? "", key)
        continue
      }
      if (b.type !== "tool_result" || !b.tool_result_id) continue
      const key = latest.get(b.tool_result_id) ?? `result-${n++}`
      const result = parsedResult(b.tool_result_content) as
        | (Record<string, unknown> & ToolResultChange)
        | null
      const changeId = result?.change_id
      if (typeof changeId === "number") changeOf.set(key, changeId)
      const undo = result?.undo as FoodEventUndo | undefined
      if (
        undo &&
        typeof undo.first_event_id === "number" &&
        undo.first_event_id > 0 &&
        !b.tool_result_is_error
      ) {
        recipeUndo.set(key, undo)
        if (typeof result?.recipe_id === "number")
          recipeIdOf.set(key, result.recipe_id)
      }
      const proposed = result?.statement as
        | StatementProposal["statement"]
        | undefined
      if (proposed?.kind && !b.tool_result_is_error)
        statementOf.set(key, proposed)
      const preview = previewRows(b)
      if (preview) {
        noChange.add(key)
        pendingUnlock = preview
        continue
      }
      if (toolFailed(!!b.tool_result_is_error, b.tool_result_content)) {
        failed.add(key)
        noChange.add(key)
      }
      // A change that was made but not saved has no change to show.
      if (result?.warning === NOT_RECORDED) noChange.add(key)
    }
  }
  const byId = new Map(changes.map((c) => [c.id, c]))
  const claimed = new Set(changeOf.values())
  const queue = [...changes]
    .filter((c) => !claimed.has(c.id))
    .sort((a, b) => a.id - b.id)
  const placed = new Set<number>()
  const turns: TranscriptTurn[] = []
  // The user turn (count of user messages so far) of each shown turn.
  const userTurnOf: number[] = []
  let userTurn = 0
  for (const m of messages) {
    if (m.role === "user") userTurn++
    if (m.role === "tool") continue
    const blocks = blocksOf(m)
    const text = blocks
      .filter((b) => b.type === "text")
      .map((b) => b.text ?? "")
      .filter(Boolean)
      .join("\n\n")
    const own: ConversationChange[] = []
    const failures: ToolFailure[] = []
    const recipeChanges: RecipeChange[] = []
    const statements: StatementProposal[] = []
    if (m.role === "assistant") {
      for (const b of blocks) {
        if (b.type !== "tool_use") continue
        const key = keyOf.get(b) ?? ""
        const undo = recipeUndo.get(key)
        if (undo && RECIPE_TOOLS.includes(b.tool_use_name ?? "")) {
          recipeChanges.push({
            id: b.tool_use_id ?? "",
            tool: b.tool_use_name ?? "",
            recipeId: recipeIdOf.get(key),
            undo,
          })
        }
        const statement = statementOf.get(key)
        if (statement) statements.push({ id: b.tool_use_id ?? "", statement })
        if (failed.has(key)) {
          failures.push({
            id: b.tool_use_id ?? "",
            tool: b.tool_use_name ?? "",
          })
        }
        const named = byId.get(changeOf.get(key) ?? -1)
        if (named) {
          own.push(named)
          placed.add(named.id)
          continue
        }
        if (noChange.has(key) || changeOf.has(key)) continue
        const at = queue.findIndex((c) => sameTool(c.tool, b.tool_use_name))
        if (at >= 0) own.push(...queue.splice(at, 1))
      }
    }
    if (
      text === "" &&
      own.length === 0 &&
      failures.length === 0 &&
      recipeChanges.length === 0 &&
      statements.length === 0
    )
      continue
    turns.push({
      message: m,
      text,
      changes: own,
      failures,
      partial: false,
      recipeChanges,
      statements,
    })
    userTurnOf.push(userTurn)
  }
  groupByUserTurn(turns, userTurnOf)
  // A message whose only content was a failure or a statement that moved on shows nothing.
  const shown = turns.filter(
    (t) =>
      t.text !== "" ||
      t.changes.length > 0 ||
      t.failures.length > 0 ||
      t.recipeChanges.length > 0 ||
      t.statements.length > 0
  )
  // Named by a result whose call is not in the conversation: shown last.
  for (const c of changes) {
    if (claimed.has(c.id) && !placed.has(c.id)) queue.push(c)
  }
  queue.sort((a, b) => a.id - b.id)
  return { turns: shown, rest: queue, pendingUnlock }
}

/** Moves each user turn's failures to one message of that turn: the last
 *  with a change, else the last; and sets `partial` on it. A failure and the
 *  change that fixed it sit in different assistant messages, and the failure
 *  line must not come first. Statements go to the last message: they wait for
 *  a tap, so they stand under the reply, however long it is. */
function groupByUserTurn(turns: TranscriptTurn[], userTurnOf: number[]) {
  const byUserTurn = new Map<number, TranscriptTurn[]>()
  turns.forEach((turn, i) => {
    const list = byUserTurn.get(userTurnOf[i]) ?? []
    list.push(turn)
    byUserTurn.set(userTurnOf[i], list)
  })
  for (const list of byUserTurn.values()) {
    const statements = list.flatMap((t) => t.statements)
    for (const t of list) t.statements = []
    list[list.length - 1].statements = statements
    const failures = list.flatMap((t) => t.failures)
    if (failures.length === 0) continue
    const made = (t: TranscriptTurn) =>
      t.changes.length + t.recipeChanges.length > 0
    const holder = [...list].reverse().find(made) ?? list[list.length - 1]
    for (const t of list) t.failures = []
    holder.failures = failures
    holder.partial = list.some(made)
  }
}

const TITLE_MAX = 48

/** A conversation's first user message, collapsed to one line and cut to
 *  a short title; "" while it has none. */
export function firstUserText(messages: ConversationMessage[]): string {
  const first = messages.find((m) => m.role === "user")
  if (!first) return ""
  const text = blocksOf(first)
    .filter((b) => b.type === "text")
    .map((b) => b.text ?? "")
    .join(" ")
    .replace(/\s+/g, " ")
    .trim()
  return text.length > TITLE_MAX
    ? `${text.slice(0, TITLE_MAX - 1).trimEnd()}…`
    : text
}

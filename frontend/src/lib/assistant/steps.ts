import type { TFunction } from "i18next"

import type {
  Change,
  ConversationMessage,
  StepFact,
  StepIssue,
} from "@/lib/domain/assistantEvents"
import { dayHint } from "@/lib/plan/ledger"
import { formatDate, type Formatter } from "@/lib/plan/format"

/** A tool call of the assistant's turn. `running` and `stopped` have no
 *  fact yet; a turn stored before facts existed has none at all (legacy). */
export interface Step {
  /** The tool call's id. */
  id: string
  tool: string
  phase: "running" | "done" | "error" | "stopped"
  fact?: StepFact
  /** A legacy failed step's `error.*` key, read from its stored result. */
  messageKey?: string
}

/** The tool names the client can word without a fact (a running step, a
 *  legacy turn), mapped to the fact's text key. Anything else is `other`. */
const TOOL_KEYS: Record<string, string> = {
  get_plan: "read_plan",
  find_foods: "find_foods",
  find_recipe: "find_recipe",
  find_alternatives: "find_alternatives",
  find_ways: "find_ways",
  get_profile: "read_settings",
  list_slots: "read_settings",
  list_presets: "read_settings",
  get_preset: "read_settings",
  apply_changes: "apply_changes",
  regenerate: "regenerate",
  confirm: "confirm",
  unlock: "unlock",
  record_preference: "record_preference",
  create_variant: "recipe",
  edit_recipe: "recipe",
  set_recipe_attributes: "recipe",
  create_preset_from_plates: "preset",
  update_preset: "preset",
  delete_preset: "preset",
  apply_preset: "preset",
  set_week_theme: "set_week_theme",
  undo_last_change: "undo_last_change",
}

const READ_KEYS = new Set([
  "read_plan",
  "find_foods",
  "find_recipe",
  "find_alternatives",
  "find_ways",
  "read_settings",
])

/** The text key of a step: the fact's, else the tool's, else `other`. */
export function stepKey(step: Pick<Step, "tool" | "fact">): string {
  return step.fact?.text_key ?? TOOL_KEYS[step.tool] ?? "other"
}

/** Whether a step only looked at things (no fact: by its tool). */
function isRead(step: Step): boolean {
  return step.fact ? step.fact.kind === "read" : READ_KEYS.has(stepKey(step))
}

/** The reason a failed step gives: its `error.*` key's text. */
export function failureReason(
  step: Pick<Step, "fact" | "messageKey">,
  t: TFunction
): string {
  return t(step.fact?.message_key ?? step.messageKey ?? "error.server", {
    defaultValue: t("error.server"),
  })
}

function shortDay(iso: unknown, f: Formatter): string {
  if (typeof iso !== "string" || iso === "") return ""
  // "Mon 24": the weekday first, whatever the locale's own order.
  return `${formatDate(iso, f, { weekday: "short" })} ${formatDate(iso, f, { day: "numeric" })}`
}

/** The step in one plain sentence. A running step says what it is doing; a
 *  finished one what it found; a failed one why it did not work; one
 *  without a fact (older reply) only what kind of step it was. */
export function stepText(step: Step, f: Formatter): string {
  const t = f.t
  const key = stepKey(step)
  if (step.phase === "error") {
    return t("assistant.failure.reason", { reason: failureReason(step, t) })
  }
  if (step.phase === "running" || step.phase === "stopped") {
    return t(`assistant.step.${key}.doing`, {
      defaultValue: t("assistant.step.other.doing"),
    })
  }
  const fact = step.fact
  if (!fact) {
    return t(`assistant.step.${key}.plain`, {
      defaultValue: t("assistant.step.other.done"),
    })
  }
  const p = fact.params ?? {}
  // A search without words reads "Looked through your recipes".
  if (key === "find_foods" && !p.query) {
    return t("assistant.step.find_foods.done_any", {
      count: Number(p.count ?? 0),
    })
  }
  if (key === "apply_changes" && fact.status === "preview") {
    return t("assistant.step.apply_changes_preview.done")
  }
  return t(`assistant.step.${key}.done`, {
    ...p,
    from: shortDay(p.from, f),
    to: shortDay(p.to, f),
    scope: scopeText(p, f),
    count: Number(p.count ?? 0),
    defaultValue: t("assistant.step.other.done"),
  })
}

/** What a regenerate planned: the week, a day (named), one meal or side. */
function scopeText(p: Record<string, string | number>, f: Formatter): string {
  if (p.scope === "day" && p.date) return shortDay(p.date, f)
  return f.t(`assistant.step.scope.${p.scope}`, { defaultValue: "" })
}

/** Steps shown in a list: the first two, a "N more" marker, the last three
 *  once a turn made more than six (programmatic calls can make dozens). */
export type StepRow = { step: Step } | { more: number }

const COLLAPSE_OVER = 6
const HEAD = 2
const TAIL = 3

export function collapse(steps: Step[]): StepRow[] {
  if (steps.length <= COLLAPSE_OVER) return steps.map((step) => ({ step }))
  return [
    ...steps.slice(0, HEAD).map((step) => ({ step })),
    { more: steps.length - HEAD - TAIL },
    ...steps.slice(-TAIL).map((step) => ({ step })),
  ]
}

/** One plan check line of a write: what is new, what got fixed, or that
 *  nothing new came up. */
export interface CheckLine {
  kind: "new" | "resolved" | "clean"
  text: string
  /** The rule's own text, for merging repeats. */
  rule?: string
}

/** The rule in words, from the checker's own issue (the same texts the
 *  board's hints use). */
export function issueText(issue: StepIssue, f: Formatter): string {
  const params = issue.params ?? {}
  if (issue.rule.startsWith("S")) {
    if (issue.date) {
      return dayHint(
        {
          rule: issue.rule as "S2",
          code: issue.code,
          severity: "soft",
          date: issue.date,
          params,
        },
        f
      )
    }
    return f.t(`plan.soft.${issue.code}`, {
      ...params,
      defaultValue: f.t(`plan.rule.${issue.code}`, {
        defaultValue: f.t("plan.issue.other"),
      }),
    })
  }
  return f.t(`plan.issue.${issue.code}`, {
    ...params,
    defaultValue: f.t(`plan.rule.${issue.code}`, {
      defaultValue: f.t("plan.issue.other"),
    }),
  })
}

/** The checks a write ran and their result; none for a step that made no
 *  checks (a read, a legacy step). */
export function checkLines(step: Step, f: Formatter): CheckLine[] {
  const issues = step.fact?.issues
  if (!issues) return []
  const lines: CheckLine[] = [
    ...issues.new.map((i) => ({
      kind: "new" as const,
      text: f.t("assistant.check.new", { rule: issueText(i, f) }),
      rule: issueText(i, f),
    })),
    ...issues.resolved.map((i) => ({
      kind: "resolved" as const,
      text: f.t("assistant.check.resolved", { rule: issueText(i, f) }),
      rule: issueText(i, f),
    })),
  ]
  if (lines.length === 0) {
    lines.push({ kind: "clean", text: f.t("assistant.check.clean") })
  }
  return lines
}

/** The "How I got here" content of a turn's steps. */
export interface DetailSections {
  read: string[]
  checked: CheckLine[]
  changed: { text: string; changeId?: number }[]
  failed: string[]
}

export function detailSections(
  steps: Step[],
  f: Formatter,
  /** Cells of each change by id: a linked change with cells reads like its
   *  header ("Changed 3 meals"), else the op count wording stays. */
  cellCounts?: ReadonlyMap<number, number>
): DetailSections {
  const out: DetailSections = { read: [], checked: [], changed: [], failed: [] }
  for (const step of steps) {
    if (step.phase === "error") {
      // The section title already says "Didn't work".
      out.failed.push(failureReason(step, f.t))
      continue
    }
    const text = stepText(step, f)
    if (step.phase !== "done") continue
    out.checked.push(...checkLines(step, f))
    if (isRead(step)) out.read.push(text)
    else if (step.fact?.kind === "check") out.read.push(text)
    else {
      const changeId = step.fact?.change_id
      const cells = changeId ? cellCounts?.get(changeId) : undefined
      out.changed.push({
        text:
          cells && stepKey(step) === "apply_changes"
            ? f.t("assistant.change.apply_changes_cells", { count: cells })
            : text,
        changeId,
      })
    }
  }
  out.checked = mergeRepeats(out.checked, f)
  out.read = mergeTexts(out.read, f)
  out.failed = mergeTexts(out.failed, f)
  out.changed = mergeChanged(out.changed, f)
  return out
}

/** One line per distinct text, with its count when it came more than once. */
function counted(text: string, n: number, f: Formatter): string {
  return n < 2 ? text : f.t("assistant.steps.times", { text, count: n })
}

function mergeTexts(texts: string[], f: Formatter): string[] {
  const n = new Map<string, number>()
  for (const t of texts) n.set(t, (n.get(t) ?? 0) + 1)
  return [...n].map(([text, count]) => counted(text, count, f))
}

/** Identical lines of one change (or of none) read once with their count. */
function mergeChanged(
  lines: DetailSections["changed"],
  f: Formatter
): DetailSections["changed"] {
  const merged: { line: DetailSections["changed"][number]; n: number }[] = []
  for (const line of lines) {
    const same = merged.find(
      (m) => m.line.text === line.text && m.line.changeId === line.changeId
    )
    if (same) same.n++
    else merged.push({ line, n: 1 })
  }
  return merged.map(({ line, n }) => ({
    ...line,
    text: counted(line.text, n, f),
  }))
}

/** The same check line several times (one rule broken on many days) reads
 *  once with its count. */
function mergeRepeats(lines: CheckLine[], f: Formatter): CheckLine[] {
  const merged: { line: CheckLine; n: number }[] = []
  for (const line of lines) {
    const same = merged.find(
      (m) => m.line.kind === line.kind && m.line.text === line.text
    )
    if (same) same.n++
    else merged.push({ line, n: 1 })
  }
  return merged.map(({ line, n }) => {
    if (n < 2 || line.rule === undefined) return line
    const key = line.kind === "new" ? "new_many" : "resolved_many"
    return {
      ...line,
      text: f.t(`assistant.check.${key}`, {
        rule: line.rule.replace(/\.$/, ""),
        count: n,
      }),
    }
  })
}

/** "under 1 s", "14 s", "1 min 5 s". */
export function durationText(seconds: number, t: TFunction): string {
  if (seconds < 1) return t("assistant.steps.duration_under")
  if (seconds < 60) return t("assistant.steps.duration_s", { s: seconds })
  return t("assistant.steps.duration_min", {
    m: Math.floor(seconds / 60),
    s: seconds % 60,
  })
}

/** Seconds the turn's calls took, from the facts; null for a turn without
 *  any (older reply). */
export function stepSeconds(steps: Step[]): number | null {
  const facts = steps.filter((s) => s.fact)
  if (facts.length === 0) return null
  return Math.round(
    facts.reduce((sum, s) => sum + (s.fact?.duration_ms ?? 0), 0) / 1000
  )
}

/** The steps of one user turn and where they belong. */
export interface TurnSteps {
  /** The turn's last assistant message: Details sit under it. */
  messageId: number
  steps: Step[]
  /** The run the facts came from, for the Insights link. */
  runId: number | null
  /** No facts were stored: the steps come from the tool calls only. */
  legacy: boolean
}

interface Block {
  type?: string
  tool_use_id?: string
  tool_use_name?: string
  tool_result_id?: string
  tool_result_is_error?: boolean
  tool_result_content?: unknown
}

/** What a stored tool result says: its error key and the change it made. */
function resultInfo(content: unknown): { key?: string; changeId?: number } {
  let v = content
  if (typeof v === "string") {
    try {
      v = JSON.parse(v)
    } catch {
      return {}
    }
  }
  if (!v || typeof v !== "object") return {}
  const r = v as Record<string, unknown>
  return {
    key: typeof r.message_key === "string" ? r.message_key : undefined,
    changeId: typeof r.change_id === "number" ? r.change_id : undefined,
  }
}

function blocksOf(m: ConversationMessage): Block[] {
  return Array.isArray(m.content) ? (m.content as Block[]) : []
}

/**
 * The steps of each user turn of a conversation: every assistant `tool_use`
 * block, in order, with the fact stored for it. A fact is matched by its
 * tool call's id, and an id used more than once (ids can repeat across
 * turns) takes the facts in stored order, the same positional rule the
 * transcript uses to match results to calls. A call without a fact (a turn
 * from before facts) stays a legacy step worded from its tool name; its
 * phase comes from its result block. A turn without tool calls has no
 * entry.
 */
export function stepsForTurns(
  messages: ConversationMessage[],
  facts: StepFact[] = [],
  /** The conversation's changes: a legacy turn's run comes from the change
   *  its results name. */
  changes: Pick<Change, "id" | "run_id">[] = []
): TurnSteps[] {
  const queues = new Map<string, StepFact[]>()
  for (const f of facts) {
    const q = queues.get(f.tool_use_id)
    if (q) q.push(f)
    else queues.set(f.tool_use_id, [f])
  }
  const runOf = new Map(changes.map((c) => [c.id, c.run_id]))
  const resultFailed = new Map<string, boolean>()
  const resultOf = new Map<string, ReturnType<typeof resultInfo>>()
  for (const m of messages) {
    for (const b of blocksOf(m)) {
      if (b.type === "tool_result" && b.tool_result_id) {
        resultFailed.set(b.tool_result_id, !!b.tool_result_is_error)
        resultOf.set(b.tool_result_id, resultInfo(b.tool_result_content))
      }
    }
  }
  const turns: TurnSteps[] = []
  let current: TurnSteps | null = null
  const flush = () => {
    if (current && current.steps.length > 0) turns.push(current)
    current = null
  }
  for (const m of messages) {
    if (m.role === "user") {
      flush()
      continue
    }
    if (m.role !== "assistant") continue
    current ??= { messageId: m.id, steps: [], runId: null, legacy: true }
    current.messageId = m.id
    for (const b of blocksOf(m)) {
      if (b.type !== "tool_use") continue
      const id = b.tool_use_id ?? ""
      const fact = queues.get(id)?.shift()
      const tool = b.tool_use_name ?? fact?.tool ?? ""
      if (fact) {
        current.legacy = false
        current.runId ??= fact.run_id
      }
      const failed = fact
        ? fact.status === "error"
        : (resultFailed.get(id) ?? false)
      const info = resultOf.get(id)
      if (!fact && info?.changeId !== undefined) {
        current.runId ??= runOf.get(info.changeId) ?? null
      }
      current.steps.push({
        id,
        tool,
        phase: failed ? "error" : "done",
        fact,
        messageKey: fact ? undefined : info?.key,
      })
    }
  }
  flush()
  return turns
}

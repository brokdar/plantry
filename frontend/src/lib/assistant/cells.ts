import type { i18n as I18n, TFunction } from "i18next"

import { slotInSentence } from "@/lib/assistant/change-text"
import type { Transcript } from "@/lib/assistant/transcript"
import type {
  Change,
  ChangeCell,
  ChangeCellState,
  ConversationChange,
} from "@/lib/domain/assistantEvents"
import { slotLabel } from "@/lib/slot-label"

/** What the text builders need: i18n and, to name the cell a plate moved
 *  from, the slot keys by id. */
export interface CellText {
  t: TFunction
  i18n: I18n
  slotKeys?: ReadonlyMap<number, string>
}

/** A changed cell of the review set: the cell and the change it came from. */
export interface ReviewCell extends ChangeCell {
  changeId: number
}

function parse(date: string): Date {
  const [y, m, d] = date.split("-").map(Number)
  return new Date(y, m - 1, d)
}

function fmt(
  date: string,
  language: string,
  opts: Intl.DateTimeFormatOptions
): string {
  return new Intl.DateTimeFormat(language, opts).format(parse(date))
}

const DAY_MS = 86_400_000

/** The start of the window (a week) that holds `date`, stepping from the
 *  shown window's own start so it keeps the user's week boundary. */
export function windowStartFor(
  date: string,
  window: { start: string }
): string {
  const diff = Math.round(
    (parse(date).getTime() - parse(window.start).getTime()) / DAY_MS
  )
  const shift = Math.floor(diff / 7) * 7
  const d = parse(window.start)
  d.setDate(d.getDate() + shift)
  const p = (n: number) => String(n).padStart(2, "0")
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** Whether `date` is inside the shown window. */
export function inWindow(
  date: string,
  window: { start: string; end: string }
): boolean {
  return date >= window.start && date <= window.end
}

function slotName(cell: { slot_key: string }, t: TFunction): string {
  return slotLabel(t, cell.slot_key)
}

/** `Tue 24 · Dinner`; outside the shown window the month joins the day
 *  (`Tue 2 Dec · Dinner`). */
export function cellChipText(
  cell: ChangeCell,
  window: { start: string; end: string },
  { t, i18n }: CellText
): string {
  const lang = i18n.language
  const part = (o: Intl.DateTimeFormatOptions) => fmt(cell.date, lang, o)
  // Weekday, day, and the month only outside the shown window; assembled by
  // hand so the order is the same in every language.
  const day = [
    part({ weekday: "short" }),
    part({ day: "numeric" }),
    inWindow(cell.date, window) ? "" : part({ month: "short" }),
  ]
    .filter(Boolean)
    .join(" ")
  return t("assistant.cell.chip", { day, slot: slotName(cell, t) })
}

/** `Tuesday dinner`, for accessible names and the live region. */
export function cellShortName(cell: ChangeCell, { t, i18n }: CellText): string {
  const lang = i18n.language
  return `${fmt(cell.date, lang, { weekday: "long" })} ${slotInSentence(slotName(cell, t), lang)}`
}

/** `Tuesday 24 November, dinner`, for the chip's accessible name. */
export function cellLongName(cell: ChangeCell, { t, i18n }: CellText): string {
  const lang = i18n.language
  return `${fmt(cell.date, lang, { weekday: "long", day: "numeric", month: "long" })}, ${slotInSentence(slotName(cell, t), lang)}`
}

const BATCH = "batch"

/** The plate's foods: a cook-only cell's batch is not on a plate. */
function plateFoods(s: ChangeCellState): ChangeCellState["foods"] {
  return s.foods.filter((f) => f.role !== BATCH)
}

function main(s: ChangeCellState): string {
  const foods = plateFoods(s)
  return (foods.find((f) => f.role === "main") ?? foods[0])?.name ?? ""
}

/** The foods beside the main: the main is the one with role main, else the
 *  first food. */
function sideNames(s: ChangeCellState): string[] {
  const foods = plateFoods(s)
  const at = Math.max(
    0,
    foods.findIndex((f) => f.role === "main")
  )
  return foods.filter((_, i) => i !== at).map((f) => f.name)
}

/** The food a cook-only cell cooks, or "". */
function cookFood(s: ChangeCellState): string {
  return s.foods.find((f) => f.role === BATCH)?.name ?? ""
}

/** `a` without the names of `b`, each name of `b` removing one of `a`. */
function without(a: string[], b: string[]): string[] {
  const rest = [...b]
  return a.filter((n) => {
    const i = rest.indexOf(n)
    if (i < 0) return true
    rest.splice(i, 1)
    return false
  })
}

function fromText(from: string, ctx: CellText): string {
  const [date, slot] = from.split("|")
  if (!date) return from
  const day = fmt(date, ctx.i18n.language, { weekday: "short" })
  const key = ctx.slotKeys?.get(Number(slot))
  return key
    ? `${day} ${slotInSentence(slotLabel(ctx.t, key), ctx.i18n.language)}`
    : day
}

/** One line: what the change did to the cell (names are the user's data and
 *  stay as they are); never empty. */
export function diffText(cell: ChangeCell, ctx: CellText): string {
  return diffLine(cell, ctx) || ctx.t("assistant.diff.cook_changed")
}

function portionsLine(
  food: string,
  before: ChangeCellState,
  after: ChangeCellState,
  t: TFunction
): string {
  let line = t("assistant.diff.portions", {
    food,
    before: before.portions,
    after: after.portions,
  })
  if (after.frozen) {
    line += `, ${t("assistant.diff.frozen", { count: after.frozen })}`
  }
  return line
}

function diffLine(cell: ChangeCell, ctx: CellText): string {
  const { t } = ctx
  const { before, after } = cell
  const was = main(before)
  const now = main(after)
  if (after.kind === "no_plate") {
    return was
      ? t("assistant.diff.no_plate", { before: was })
      : t("plan.cell.no_plate")
  }
  if (after.kind === "empty" || plateFoods(after).length === 0) {
    if (was) return t("assistant.diff.removed", { before: was })
    const cook = cookFood(after)
    if (!cook) return ""
    if (
      cookFood(before) &&
      before.portions !== null &&
      after.portions !== null &&
      (before.portions !== after.portions || before.frozen !== after.frozen)
    ) {
      return portionsLine(cook, before, after, t)
    }
    return after.portions !== null
      ? t("assistant.diff.cooks_portions", {
          food: cook,
          count: after.portions,
        })
      : t("assistant.diff.cooks", { food: cook })
  }
  if (before.kind !== "plate" || plateFoods(before).length === 0) {
    return after.from
      ? t("assistant.diff.moved", {
          after: now,
          from: fromText(after.from, ctx),
        })
      : t("assistant.diff.added", { after: now })
  }
  const facts: string[] = []
  if (was !== now) {
    facts.push(t("assistant.diff.replaced", { before: was, after: now }))
  } else {
    const added = without(sideNames(after), sideNames(before))
    const removed = without(sideNames(before), sideNames(after))
    if (added.length > 0 && removed.length > 0) {
      facts.push(
        t("assistant.diff.side_both", {
          main: now,
          removed: removed.join(", "),
          added: added.join(", "),
        })
      )
    } else if (added.length > 0) {
      facts.push(
        t("assistant.diff.side_added", { main: now, names: added.join(", ") })
      )
    } else if (removed.length > 0) {
      facts.push(
        t("assistant.diff.side_removed", {
          main: now,
          names: removed.join(", "),
        })
      )
    }
  }
  if (
    before.portions !== null &&
    after.portions !== null &&
    (before.portions !== after.portions || before.frozen !== after.frozen)
  ) {
    facts.push(portionsLine(now, before, after, t))
  }
  if (
    before.eaters !== null &&
    after.eaters !== null &&
    before.eaters !== after.eaters
  ) {
    facts.push(
      t("assistant.diff.eaters", { before: before.eaters, after: after.eaters })
    )
  }
  return facts.length > 0 ? facts.join("; ") : now
}

/** The short "was ..." text of the board: what the cell held before, or
 *  the food a cook-only cell cooks (kind "cook"). */
export interface CellMark {
  kind: "was" | "portions" | "new" | "removed" | "added" | "cook"
  before: string
}

export function cellMark(cell: ChangeCell): CellMark | null {
  const was = main(cell.before)
  if (cell.after.kind === "plate" && plateFoods(cell.after).length > 0) {
    if (cell.before.kind !== "plate" || !was) return { kind: "new", before: "" }
    if (was === main(cell.after)) {
      const b = cell.before
      if (b.portions !== null && cell.after.portions !== b.portions)
        return { kind: "portions", before: String(b.portions) }
      // The same dish: name only the side that went, or what came on.
      const added = without(sideNames(cell.after), sideNames(b))
      const removed = without(sideNames(b), sideNames(cell.after))
      if (removed.length > 0) return { kind: "was", before: removed.join(", ") }
      if (added.length > 0) return { kind: "added", before: added.join(", ") }
      return { kind: "was", before: was }
    }
    return { kind: "was", before: was }
  }
  if (!was) {
    // A cook-only cell: the food is cooked here, nothing was removed.
    const cook = cookFood(cell.after)
    return cook ? { kind: "cook", before: cook } : null
  }
  return { kind: "removed", before: was }
}

/** One undo group of a change: its cells, shown as one row block. */
export interface CellGroup {
  group: number
  cells: ChangeCell[]
  /** The group's state; one value per group (the server derives it). */
  state: ChangeCell["state"]
}

/** The change's cells by undo group, in first-cell order. */
export function groupRows(change: Pick<Change, "cells">): CellGroup[] {
  const out = new Map<number, CellGroup>()
  for (const c of change.cells ?? []) {
    const g = out.get(c.group)
    if (g) g.cells.push(c)
    else out.set(c.group, { group: c.group, cells: [c], state: c.state })
  }
  return [...out.values()]
}

/** The key under which the store keeps a kept cell. */
export function keptKey(cellKey: string, changeId: number): string {
  return `${cellKey}@${changeId}`
}

/** The key of a group's line state. */
export function groupKey(changeId: number, group: number): string {
  return `${changeId}:${group}`
}

/** The changes of the latest plan-changing turn: the turn in flight when it
 *  made changes, else the newest persisted turn that has changes with cells. */
export function latestTurnChanges(
  transcript: Transcript,
  liveChanges: Change[]
): Change[] {
  const live = liveChanges.filter((c) => (c.cells?.length ?? 0) > 0)
  if (live.length > 0) return live
  const groups: Change[][] = [
    transcript.rest,
    ...transcript.turns.map((turn) => turn.changes),
  ]
    .map((g) => g.filter((c) => (c.cells?.length ?? 0) > 0))
    .filter((g) => g.length > 0)
  const newest = (g: Change[]) => Math.max(...g.map((c) => c.id))
  // The turn holding the highest change id is the latest one.
  return groups.reduce<Change[]>(
    (best, g) => (best.length === 0 || newest(g) > newest(best) ? g : best),
    []
  )
}

/** The board's review set (C.4): the cells of the latest plan-changing turn
 *  that are still applied and not kept. A later change of the same cell wins. */
export function reviewSet(
  transcript: Transcript,
  liveChanges: Change[],
  kept: ReadonlySet<string>,
  states: {
    lines?: Readonly<Record<number, string>>
    groups?: Readonly<Record<string, string>>
  } = {}
): Map<string, ReviewCell> {
  const out = new Map<string, ReviewCell>()
  for (const change of latestTurnChanges(transcript, liveChanges)) {
    if ((change as ConversationChange).undone_at) continue
    if (states.lines?.[change.id]) continue
    for (const cell of change.cells ?? []) {
      if (cell.state !== "applied") continue
      if (states.groups?.[groupKey(change.id, cell.group)]) continue
      if (kept.has(keptKey(cell.key, change.id))) continue
      out.set(cell.key, { ...cell, changeId: change.id })
    }
  }
  return out
}

/** `Wed lunch`: a cell named briefly inside a button label. */
export function cellBrief(cell: ChangeCell, { t, i18n }: CellText): string {
  const lang = i18n.language
  return `${fmt(cell.date, lang, { weekday: "short" })} ${slotInSentence(slotName(cell, t), lang)}`
}

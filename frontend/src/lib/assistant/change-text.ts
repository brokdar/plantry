import type { i18n as I18n, TFunction } from "i18next"

import type { Change } from "@/lib/domain/assistantEvents"
import { slotLabel } from "@/lib/slot-label"

/** Every `text_key` the backend notes (agent `noteChange`), each with a line
 *  under `assistant.change.<key>` in en and de. */
export const CHANGE_TEXT_KEYS = [
  "apply_changes",
  "apply_preset",
  "set_session_portions",
  "set_plate_eaters",
  "set_availability_none",
  "set_availability_plan",
  "confirm",
  "unlock",
  "regenerate_window",
  "regenerate_day",
  "regenerate_plate",
  "regenerate_side",
  "regenerate_empty_cells",
  "create_plate",
  "add_food",
  "swap_food",
  "update_component",
  "remove_component",
  "delete_plate",
] as const

function weekday(date: unknown, language: string): string {
  if (typeof date !== "string") return ""
  const [y, m, d] = date.split("-").map(Number)
  if (!y || !m || !d) return ""
  return new Intl.DateTimeFormat(language, { weekday: "long" }).format(
    new Date(y, m - 1, d)
  )
}

/** A slot's name inside a sentence: lower-case, except in German where
 *  nouns keep their capital. */
export function slotInSentence(label: string, language: string): string {
  return language.startsWith("de") ? label : label.toLocaleLowerCase(language)
}

function text(v: unknown): string {
  return v === null || v === undefined ? "" : String(v)
}

/**
 * The change line's sentence (D16): `assistant.change.<text_key>` with the
 * change's params. Dates become weekdays, a slot key its display name.
 * `apply_changes` (one change per call: `count` ops, `ops` their structured
 * params, composed here; older lines stored a ready `summary`) plurals on the
 * count. The per-tool keys below it are what
 * older conversations stored. `set_session_portions` and `set_plate_eaters`
 * plural on the number; the portions line adds the frozen part only when
 * some are frozen.
 */
/** At most this many ops are spelled out in an apply_changes line. */
const MAX_OPS_IN_LINE = 3

/** One apply_changes op (structured params, written by the backend) as a
 *  short phrase in the user's language. */
function slotText(t: TFunction, key: unknown, language: string): string {
  return typeof key === "string"
    ? slotInSentence(slotLabel(t, key), language)
    : ""
}

/** The i18n key of one op: availability by mode, a move by what happened
 *  to the meal on the target cell, a copy by leftover or fresh. */
function opKey(op: Record<string, unknown>): string {
  const kind = text(op.op)
  if (kind === "set_availability") return `op_set_availability_${text(op.mode)}`
  if (kind === "move" && op.occupant) return `op_move_${text(op.occupant)}`
  if (kind === "copy") return `op_copy_${text(op.as)}`
  return `op_${kind}`
}

function opPhrase(
  t: TFunction,
  language: string,
  op: Record<string, unknown>
): string {
  const cells = Array.isArray(op.cells)
    ? (op.cells as Record<string, unknown>[])
        .map((c) =>
          `${weekday(c.date, language)} ${slotText(t, c.slot_key, language)}`.trim()
        )
        .join(", ")
    : ""
  const days = Array.isArray(op.dates)
    ? (op.dates as unknown[]).map((d) => weekday(d, language)).join(", ")
    : ""
  return t(`assistant.change.${opKey(op)}`, {
    food: text(op.food),
    to: text(op.to),
    other: text(op.other),
    day: weekday(op.date, language),
    slot: slotText(t, op.slot_key, language),
    toDay: weekday(op.to_date, language),
    toSlot: slotText(t, op.to_slot_key, language),
    fromDay: weekday(op.from_date, language),
    cells,
    days,
    portions: text(op.portions),
    eaters: text(op.eaters),
    defaultValue: t("assistant.change.fallback"),
  })
}

function opsSummary(
  t: TFunction,
  language: string,
  ops: Record<string, unknown>[],
  opts: ChangeSentenceOptions
): string {
  const max = opts.allOps ? ops.length : MAX_OPS_IN_LINE
  const shown = ops.slice(0, max).map((op) => opPhrase(t, language, op))
  if (ops.length > max && !opts.omitMore) {
    shown.push(t("assistant.change.op_more", { count: ops.length - max }))
  }
  return shown.join("; ")
}

/** The ops of an apply_changes change, empty for any other line. */
export function changeOps(
  change: Pick<Change, "params">
): Record<string, unknown>[] {
  const ops = change.params.ops
  return Array.isArray(ops) ? (ops as Record<string, unknown>[]) : []
}

/** How many ops an apply_changes line hides until it is expanded. */
export function hiddenOpCount(change: Pick<Change, "params">): number {
  return Math.max(0, changeOps(change).length - MAX_OPS_IN_LINE)
}

export interface ChangeSentenceOptions {
  /** Spell out every op instead of the first three. */
  allOps?: boolean
  /** Leave out the "+N more" tail (the change line shows a toggle). */
  omitMore?: boolean
  /** An apply_changes change with cells reads "Changed 3 meals" (the rows
   *  below say the rest). */
  short?: boolean
}

export function changeSentence(
  t: TFunction,
  i18n: Pick<I18n, "language">,
  change: Pick<Change, "text_key" | "params"> & Pick<Partial<Change>, "cells">,
  opts: ChangeSentenceOptions = {}
): string {
  const p = change.params
  if (
    opts.short &&
    change.text_key === "apply_changes" &&
    change.cells?.length
  ) {
    return t("assistant.change.apply_changes_cells", {
      count: change.cells.length,
    })
  }
  let key = change.text_key
  const values: Record<string, string | number> = {
    name: text(p.name),
    // Newer lines carry structured `ops`; older ones a ready `summary`.
    summary: Array.isArray(p.ops)
      ? opsSummary(t, i18n.language, p.ops as Record<string, unknown>[], opts)
      : text(p.summary),
    from: text(p.from),
    day: weekday(p.date, i18n.language),
    slot:
      typeof p.slot === "string"
        ? slotInSentence(slotLabel(t, p.slot), i18n.language)
        : "",
    frozen: Number(p.frozen ?? 0),
    count: Number(
      key === "set_session_portions"
        ? p.portions
        : key === "set_plate_eaters"
          ? p.eaters
          : (p.count ?? 0)
    ),
  }
  if (key === "set_session_portions" && Number(p.frozen ?? 0) > 0) {
    key = "set_session_portions_frozen"
  }
  return t(`assistant.change.${key}`, {
    ...values,
    defaultValue: t("assistant.change.fallback"),
  })
}

/** Tools that only read: the status line says "Reading your plan…". */
const READ_TOOLS = new Set([
  "get_plan",
  "get_profile",
  "get_preset",
  "find_foods",
  "list_presets",
  "list_slots",
  "find_alternatives",
])

/** The status line's key for the tool running (never the tool's own name). */
export function statusKey(tool: string): string {
  if (READ_TOOLS.has(tool)) return "assistant.status.reading"
  if (tool === "regenerate") return "assistant.status.regenerating"
  return "assistant.status.updating"
}

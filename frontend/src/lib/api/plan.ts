import { todayISO } from "@/lib/dates"

import type { AvailabilityMode, AvailabilitySource } from "./availability"
import { apiFetch } from "./client"
import type { Chooser } from "./generation"
import type { Undo } from "./meal"
import type { Plate, PlanSnapshot, RemovedResponse } from "./plates"
import type { Session } from "./sessions"
import type { SlotKind } from "./slots"

export interface PlanWindow {
  start: string
  end: string
  today: string
  is_current: boolean
  prev_start: string
  next_start: string
  /** 0 = Monday … 6 = Sunday. */
  shopping_day: number
}

export interface PlanSlot {
  id: number
  name_key: string
  icon: string
  sort_order: number
  /** A lunch or dinner ("meal") or a breakfast or snack ("light"). */
  kind: SlotKind
}

export interface PlanCell {
  date: string
  slot_id: number
  mode: AvailabilityMode
  source: AvailabilitySource
  preset_id: number | null
  preset_name: string | null
  note: string | null
  plate: Plate | null
  /** The plate's macros per eater (the tile's numbers, D7); null without a
   *  plate. */
  macros?: DayMacros | null
}

export interface DayMacros {
  kcal: number
  protein: number
  fat: number
  carbs: number
}

/** Per-eater nutrition for one day. */
export interface PlanDay {
  date: string
  macros: DayMacros
  complete: boolean
  missing: string[]
  /** The day's kcal target per eater after a light request; null without a
   *  kcal target. */
  target_kcal: number | null
  /** A light request on the day: the whole day or one meal. */
  light?: LightScope
  /** The lunch or dinner of a light meal (the slot's name without
   *  "slot."). */
  light_slot?: string
  /** "hearty" when the request asks for more instead of less. */
  light_level?: "hearty"
  /** Whether the day fits its targets; null for a day the checker does not
   *  judge (a meal still open, nutrition data missing, no kcal target). */
  verdict: Verdict | null
}

export type Quantity = "kcal" | "protein" | "carbs" | "fat"

/** One judged quantity of a day or of the week, per eater. `state` is the
 *  checker's: low or high exactly when it has an issue for the quantity. The
 *  screen renders it and never compares the numbers itself. */
export interface VerdictFigure {
  quantity: Quantity
  state: "ok" | "low" | "high"
  /** `value` against `target` in `unit`; `low` and `high` are the accepted
   *  range (absent: no bound on that side). A week figure is the average per
   *  day; "pct" is a share of the energy. */
  value: number
  target?: number
  low?: number
  high?: number
  unit: "kcal" | "g" | "pct"
  /** The gravest issue behind an off state. */
  code?: string
  /** A hard rule (the day's energy minimum). */
  hard?: boolean
  /** Off by so little that it reads as a near miss. */
  near?: boolean
  /** The user kept every issue behind it: it no longer counts. */
  kept?: boolean
}

/** fits: no open figure; near: only near misses are open; else off. A week
 *  is also off with an open break, and unjudged when nothing is open but it
 *  was not judged as a whole (no week figures, or a planned day not judged). */
export interface Verdict {
  state: "fits" | "near" | "off" | "unjudged"
  figures: VerdictFigure[]
}

/** The week's verdict: its averages as figures, and what its days add. */
export interface WeekVerdict extends Verdict {
  /** The days that were judged. */
  days: number
  /** Days with a plate that were not judged (a meal still empty, nutrition
   *  data missing). */
  unjudged_days: number
  kcal_days_off: number
  protein_days_low: number
  /** Kept figures of the week and its days. */
  kept: number
  /** Open breaks of the other hard rules (diet, cooking times, variety, a
   *  plate where nobody is home), and those the user kept. */
  breaks: number
  breaks_kept: number
}

export type LightScope = "meal" | "day"

interface PlanTargets {
  kcal: number
  protein_g: number
  fat_g: number
  carbs_g: number
}

export interface PlanStats {
  plates: number
  cook_days: number
  warnings: number
}

/** The hard rules of spec §6.4. */
export type IssueRule =
  | "H1"
  | "H2"
  | "H3"
  | "H4"
  | "H5"
  | "H6"
  | "H7"
  | "H8"
  | "H9"

/** The D22 codes the UI has copy for; H3/H4 reuse the session warning
 *  codes. */
export const KNOWN_ISSUE_CODES = [
  "missing_plate",
  "plate_in_none_cell",
  "too_many_cook_occasions",
  "no_cooking_day",
  "too_many_cook_days",
  "no_batch_meal",
  "diet_incompatible",
  "allergen",
  "never_food",
  "food_rule",
  "meat_days_exceeded",
  "diet_unknown",
  "variety_repeat",
  "variety_relaxed",
  "variety_repeat_week",
  "kcal_below_floor",
  "leftover_before_cook",
  "past_keep_days",
  "deficit",
  "frozen_deficit",
] as const

export type KnownIssueCode = (typeof KNOWN_ISSUE_CODES)[number]

/** A checker finding (D22). Message key `plan.issue.<code>` with `params`.
 *  `code` is open: run issues also carry the generator's structural codes
 *  (`extra_plate`, `unknown_food`, …), so callers need a fallback for codes
 *  outside KNOWN_ISSUE_CODES. */
export interface Issue {
  rule: IssueRule
  code: string
  severity: "violation" | "warning"
  date?: string
  slot_id?: number
  plate_id?: number
  session_id?: number
  params: Record<string, string | number>
  /** The user accepted this break and it did not get worse since: it stays
   *  visible and needs no attention. `GET /api/plan` always sends it; an
   *  edit's `issues` never do. */
  accepted?: boolean
}

/** What a hand edit did to the plan's rules: the issues the board shows
 *  (hard and soft, as `Plan.issues` and `Plan.soft`) that the edit opened
 *  (`new`) or made worse (`worsened`). The edit is saved either way.
 *  `checked` false: the plan could not be read around the edit, the lists
 *  are empty and say nothing. */
export interface EditIssues {
  new: (Issue | SoftIssue)[]
  worsened: (Issue | SoftIssue)[]
  checked: boolean
}

/** Every hand edit of the plan answers with the rules it broke; a dry run
 *  (`?dry_run=1`) with those it would break. */
export interface Edited {
  issues: EditIssues
}

/** The soft rules the board shows as hints (S2 to S9 and S13; S10 only
 *  reaches the assistant's steps). */
export type SoftRule =
  | "S2"
  | "S3"
  | "S4"
  | "S5"
  | "S6"
  | "S6b"
  | "S7"
  | "S8"
  | "S9"
  | "S10"
  | "S13"

/** POST /api/plan/issues/accept: the user keeps a break of a rule. `issue`
 *  is one of `Plan.issues`, `Plan.soft` or an edit's `issues`, as sent, and
 *  `start` its plan window. The break stays on the plan with `accepted` true
 *  until it gets worse or closes. 404 when it is not open (any more). */
export function acceptIssue(
  start: string,
  issue: Issue | SoftIssue,
  today?: string
): Promise<{ accepted: boolean }> {
  const qs = today ? `?${new URLSearchParams({ today })}` : ""
  return apiFetch(`/plan/issues/accept${qs}`, {
    method: "POST",
    body: JSON.stringify({ start, issue }),
  })
}

/** POST /api/plan/issues/unaccept: takes an accept back (its Undo). */
export function unacceptIssue(
  start: string,
  issue: Issue | SoftIssue
): Promise<{ accepted: boolean }> {
  return apiFetch("/plan/issues/unaccept", {
    method: "POST",
    body: JSON.stringify({ start, issue }),
  })
}

/** A soft finding, shown as a hint: never blocks saving. Its text is
 *  `hintText` (`lib/plan/hints.ts`). With `date` and `slot_id` it is about
 *  a meal, with `date` alone about a day, with neither about the week. */
export interface SoftIssue {
  rule: SoftRule
  code: string
  severity: "soft"
  date?: string
  slot_id?: number
  params: Record<string, string | number>
  /** As `Issue.accepted`. */
  accepted?: boolean
}

/** The weekly nutrition ledger per eater over the complete days of the
 *  window; the shares are percentages. */
export interface WeekLedger {
  days: number
  avg_kcal: number
  /** The average of the days' targets after light requests. */
  target_kcal: number
  normal_target_kcal?: number
  pct: number
  avg_protein_g: number
  target_protein_g?: number
  protein_pct?: number
  carbs_pct: number
  fat_pct: number
  /** Average per day; absent when any food lacks fibre data. */
  fiber_g?: number
  meat_g?: number
  fish_meals?: number
  legume_meals?: number
  produce_g_per_day?: number
}

export interface PlannerNote {
  run_id: number
  planned_at: string
  /** How many of the lines, the first ones, are about the user's wish. */
  wish_lines: number
  /** Plain text in the household's language. */
  lines: string[]
}

export interface Plan {
  window: PlanWindow
  slots: PlanSlot[]
  cells: PlanCell[]
  /** Sessions cooking in the window or linked to a plate in it. */
  sessions: Session[]
  days: PlanDay[]
  targets: PlanTargets | null
  stats: PlanStats
  /** H1, H2, H5 and H8 findings on the window (D21). */
  issues: Issue[]
  /** Soft hints (S2 to S9), apart from the hard issues. */
  soft: SoftIssue[]
  /** The weekly ledger; null without a kcal target or under 3 complete
   *  days. */
  week: WeekLedger | null
  /** Whether the week fits the targets, from the same issues as `issues`
   *  and `soft`; null without a kcal target. */
  verdict: WeekVerdict | null
  /** What the planner noted when it planned the week; null without a run
   *  that still has meals on it. */
  planner_note: PlannerNote | null
  /** The generation running for this window, if any (D9). */
  running_run_id: number | null
}

/** GET /api/plan?start&today. Without `start` the server opens the anchored
 *  window. */
export function getPlan(start?: string): Promise<Plan> {
  const qs = new URLSearchParams()
  if (start) qs.set("start", start)
  qs.set("today", todayISO())
  return apiFetch(`/plan?${qs}`)
}

/** DELETE /api/plan?from&to: clears the range. */
export function clearPlan(
  from: string,
  to: string
): Promise<RemovedResponse & Edited> {
  const qs = new URLSearchParams({ from, to })
  return apiFetch(`/plan?${qs}`, { method: "DELETE" })
}

/** POST /api/plan/restore: all or nothing; 409 if a cell is taken. */
export function restorePlan(
  snapshot: PlanSnapshot
): Promise<{ plate_ids: number[] }> {
  return apiFetch("/plan/restore", {
    method: "POST",
    body: JSON.stringify(snapshot),
  })
}

// ── Mid-week re-plan (§3.2) ───────────────────────────────────────────

/** A (date, slot) cell of the re-plan. */
export interface ReplanCell {
  date: string
  slot_id: number
}

export interface ReplanPreview {
  /** The No-plate cells (already, or asked for) that hold plates. */
  none_cells: ReplanCell[]
  confirmed_affected: {
    plate_id: number
    date: string
    slot_id: number
    food_name: string
  }[]
  spare: {
    session_id: number
    food_name: string
    portions: number
    freezable: boolean
    /** Not cooked and cooking from `from` on: the re-plan may freeze or
     *  shrink it; otherwise its spare stays unassigned. */
    mutable: boolean
    /** Portions a freezing re-plan leaves cooked but eaten by no plate. */
    unassigned: number
  }[]
  /** Plates outside the No-plate cells that lose a dropped batch (its cook
   *  plate goes and it cannot move); confirmed ones are also in
   *  `confirmed_affected`. */
  dropped: {
    session_id: number
    food_name: string
    plate_id: number
    date: string
    slot_id: number
    confirmed: boolean
  }[]
  /** Batches whose cook plate goes: they cook at this cell instead. */
  moved: {
    session_id: number
    food_name: string
    cook_date: string
    cook_slot_id: number
  }[]
}

export interface ReplanInput {
  from: string
  to: string
  /** Cells to mark No plate in the same step (their plates go too). */
  none_cells?: ReplanCell[]
  unlock_confirmed: boolean
  spare: "freeze" | "keep"
  regenerate: boolean
  /** Who fills the rest (D11); omitted: the LLM when one is configured. */
  chooser?: Chooser
  instruction?: string
}

export interface ReplanResponse extends RemovedResponse {
  /** Takes the re-plan back (`/plan/revert`); a run it started has its own
   *  Undo, reverted first. */
  undo: Undo
  /** The generation started for the remaining cells, if `regenerate`. */
  run_id: number | null
  /** Portions left cooked but eaten by no plate (not frozen, not removed). */
  unassigned: number
  /** Message key of why the requested run did not start (the removal
   *  stands); absent when it started or none was asked for. */
  regenerate_error?: string
}

/** GET /api/plan/replan/preview?from&to&none=date:slot…&today: `noneCells`
 *  are previewed as No plate on top of the cells that already are. */
export function getReplanPreview(
  from: string,
  to: string,
  noneCells: ReplanCell[] = []
): Promise<ReplanPreview> {
  const qs = new URLSearchParams({ from, to })
  for (const c of noneCells) qs.append("none", `${c.date}:${c.slot_id}`)
  qs.set("today", todayISO())
  return apiFetch(`/plan/replan/preview?${qs}`)
}

/** POST /api/plan/replan?today: 409 `error.plan.confirmed_affected` when
 *  confirmed plates are affected and `unlock_confirmed` is false. */
export function replan(input: ReplanInput): Promise<ReplanResponse> {
  return apiFetch(`/plan/replan?today=${todayISO()}`, {
    method: "POST",
    body: JSON.stringify(input),
  })
}

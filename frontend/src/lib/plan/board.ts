import type { AvailabilityMode } from "@/lib/api/availability"
import type {
  DayMacros,
  Issue,
  Plan,
  PlanCell,
  PlanDay,
  SoftIssue,
} from "@/lib/api/plan"
import type { PrepAhead } from "@/lib/api/foods"
import type {
  PlanState,
  Plate,
  PlateComponent,
  PlateReasonCode,
} from "@/lib/api/plates"
import type { PlateFeedbackStatus } from "@/lib/api/feedback"
import {
  colourBatches,
  type BatchColour,
  type ColouredBatch,
} from "@/lib/plan/batch-colours"
import {
  batchBadgeText,
  formatAmount,
  formatDate,
  type BatchBadgeContent,
  type Formatter,
} from "@/lib/plan/format"
import { cellMark, type CellMark, type ReviewCell } from "@/lib/assistant/cells"
import { isOpenHint, sortHints } from "@/lib/plan/hints"
import { isCookLimit, isDayWide } from "@/lib/plan/issues"
import { lightLabel } from "@/lib/plan/ledger"
import { slotLabel } from "@/lib/slot-label"

/** The badge a cell shows for the batch its main food comes from. */
export type CellBadge = BatchBadgeContent & {
  sessionId: number
  colour: BatchColour
  /** The meals the batch feeds: the N of "1/N Kochen" (D8). */
  batchMeals: number
  /** "Mo Abend": the batch's cook cell, for the tooltips. */
  cookCell: string
  /** The batch's other cells, in link order ("Di Mittag"). */
  peerCells: string[]
  /** The days the batch keeps. */
  keepDays: number
  /** The batch is made without heat: no cooking time of its day. */
  noHeat: boolean
}

/** The muted line under a cell's name (UX §5.5). */
export type CellSubline = "cook" | "leftover" | "routine"

/**
 * Something wrong with a cell: a batch warning of one of its sessions
 * (`issue` null, always a violation) or a checker issue (D22). Violations
 * need attention; warnings show in the sheet only.
 */
export interface CellWarning {
  code: string
  severity: Issue["severity"]
  issue: Issue | null
}

/** The assistant's change on a cell, until kept, undone or superseded. */
export interface ChangedMark {
  /** The caption in three parts, the old name between `lead` and `trail`
   *  struck through: "was " / "Lentil curry" / "". "New" and "was 4
   *  portions" carry no old name (`old` empty, all text in `lead`). */
  lead: string
  old: string
  trail: string
  /** The caption as one string. */
  caption: string
  kind: CellMark["kind"]
  /** What the cell held before ("4" for a portions-only change; the food of
   *  a "cook" mark); empty for a new plate. */
  before: string
  changeId: number
  group: number
}

export interface BoardCell {
  /** `date|slotId`, unique within the window. */
  key: string
  date: string
  slotId: number
  mode: AvailabilityMode
  plate: Plate | null
  /** The plate's pin: confirmed is pinned ("Festhalten", padlock), draft
   *  is not; null without a plate. */
  state: PlanState | null
  badge: CellBadge | null
  /** The cook cell of a recipe that needs a step before the day; null
   *  otherwise. */
  prepAhead: PrepAhead | null
  /** The main food's name; null without a plate. */
  mainName: string | null
  /** The main food's image path (thumbnail); null without one. */
  mainImage: string | null
  /** "with rice and salad" for the other components; null when none. */
  sideText: string | null
  subline: CellSubline | null
  /** Routine cells: the routine's name. */
  presetName: string | null
  /** No-plate cells: the reason, if given. */
  note: string | null
  warnings: CellWarning[]
  /** A violation the user has not accepted is among the warnings: corner
   *  mark and attention count. */
  attention: boolean
  /** No open violation, but one the user accepted: the calm mark. */
  kept: boolean
  /** The soft hints about this meal, most important first, kept ones last.
   *  They are no attention: an open one shows the small hint mark. */
  hints: SoftIssue[]
  /** The component "Different side" replaces: the first side, else the
   *  first other component; null on a plate without one. */
  sideComponentId: number | null
  /** Sessions the plate eats from (for the linked highlight). */
  sessionIds: number[]
  /** Sessions cooked in this cell (the cook strip scrolls to them). */
  cookOf: number[]
  /** The assistant changed this cell (review set); null otherwise. */
  changed: ChangedMark | null
  /** The plate's macros per eater; null without a plate. */
  macros: DayMacros | null
  /** The main food (favourite, recipe); null without a plate. */
  mainFoodId: number | null
  /** The main food is a favourite (the heart, D12). */
  favorite: boolean
  /** The plate's rating; null when unrated. */
  rating: PlateFeedbackStatus | null
  /** Why the meal was chosen (D19); null for none and for model prose. */
  reasonCode: PlateReasonCode | null
  /** A leftover on the last day its batch keeps: eat it today (D7). */
  eatToday: boolean
  /** Full name, e.g. "Monday dinner, Chili, leftover 3 of 3". */
  ariaLabel: string
}

export interface BoardDay {
  date: string
  /** "Sat". */
  weekdayShort: string
  /** "31". */
  dayNumber: string
  /** "Saturday". */
  weekday: string
  isToday: boolean
  nutrition: PlanDay | null
  /** "Light day" / "Light: Dinner" for a day with a light request. */
  light: string | null
  /** The light request asks for a hearty meal or day. */
  hearty: boolean
  /** The broken rules of the day as a whole (too many cooking times, kcal
   *  under the floor): the header's warning mark, calm when the user
   *  accepted every one (`Issue.accepted`). */
  issues: Issue[]
  /** The soft hints about the day as a whole (its calories, its protein),
   *  most important first, kept ones last. */
  hints: SoftIssue[]
  /** The day's cells in slot order. */
  cells: BoardCell[]
}

export interface BoardRow {
  slotId: number
  name: string
  /** Set when every cell of the row is a routine without a plate:
   *  "Breakfast: Oats every day". The row then renders as one line. */
  collapsed: string | null
  /** The row's cells in day order. */
  cells: BoardCell[]
}

/** A line of the week summary's hint list. */
export interface WeekHint {
  issue: SoftIssue
  /** Where a kept hint of a meal or a day belongs ("Tue dinner", "Tue
   *  24"); null for a hint about the week. */
  where: string | null
}

export interface Board {
  /** The window's first day: the plan an accepted issue belongs to. */
  start: string
  /** The week summary's hints: those about the week as a whole, then every
   *  hint the user kept, whose mark on its meal or day is gone. */
  weekHints: WeekHint[]
  days: BoardDay[]
  rows: BoardRow[]
  /** Batches cooked in this window, in cook order, with their colours. */
  cookStrip: ColouredBatch[]
  /** Cell keys that need attention, in board order (day, then slot). */
  warningCells: string[]
  /** Past windows: no edits, feedback only. */
  readOnly: boolean
  /** "3 plates, 1 cook day". */
  summary: string
  /** No plate anywhere in the window. */
  empty: boolean
}

const cellKey = (date: string, slotId: number) => `${date}|${slotId}`

/** A violation the user accepted: visible, but it needs no attention. */
export function isKept(w: CellWarning): boolean {
  return w.severity === "violation" && w.issue?.accepted === true
}

/** A violation that still needs attention. */
export function isOpen(w: CellWarning): boolean {
  return w.severity === "violation" && !w.issue?.accepted
}

/** The component that names the plate: the main, else the first composed,
 *  else the first one. */
export function mainComponent(
  components: PlateComponent[]
): PlateComponent | null {
  return (
    components.find((c) => c.role === "main") ??
    components.find((c) => c.kind === "composed") ??
    components[0] ??
    null
  )
}

function sortedComponents(plate: Plate): PlateComponent[] {
  return [...plate.components].sort((a, b) => a.sort_order - b.sort_order)
}

/**
 * The board's view model (UX §5.5, D23): the grid and the phone day list
 * render only from this. Batch geometry, consumption and warnings come from
 * the API; this only joins and labels them.
 */
export function buildBoard(
  plan: Plan,
  f: Formatter,
  marks?: ReadonlyMap<string, ReviewCell>
): Board {
  // A routine is no cooking occasion: its session gets no badge, lane or
  // cook day (spec §3.2).
  const coloured = colourBatches(
    plan.sessions.filter((s) => !s.routine),
    plan.slots
  )
  const byId = new Map(coloured.map((b) => [b.session.id, b]))
  const slots = [...plan.slots].sort(
    (a, b) => a.sort_order - b.sort_order || a.id - b.id
  )
  const slotName = new Map(slots.map((s) => [s.id, slotLabel(f.t, s.name_key)]))
  const cells = new Map(plan.cells.map((c) => [cellKey(c.date, c.slot_id), c]))
  const dates = windowDates(plan.window.start, plan.window.end)
  const nutrition = new Map(plan.days.map((d) => [d.date, d]))

  // Warnings per plate; a session-wide one (plate_id null) sits on the cook
  // cell.
  const warningsByPlate = new Map<number, CellWarning[]>()
  const warningsByCookCell = new Map<string, CellWarning[]>()
  for (const s of plan.sessions) {
    for (const w of s.warnings) {
      const warning: CellWarning = {
        code: w.code,
        severity: "violation",
        issue: null,
      }
      if (w.plate_id !== null) {
        push(warningsByPlate, w.plate_id, warning)
      } else {
        push(warningsByCookCell, cellKey(s.cook_date, s.cook_slot_id), warning)
      }
    }
  }
  const issuesByCell = placeIssues(plan, cells)
  const hints = placeHints(plan, cells, dates)

  const listFormat = new Intl.ListFormat(f.language, { type: "conjunction" })

  function buildCell(date: string, slotId: number): BoardCell {
    const key = cellKey(date, slotId)
    const raw: PlanCell | undefined = cells.get(key)
    const mode = raw?.mode ?? "plan"
    const plate = raw?.plate ?? null
    const components = plate ? sortedComponents(plate) : []
    const main = mainComponent(components)
    const others = components.filter((c) => c !== main)
    const sides = others.map((c) => c.food_name)
    const side =
      others.find((c) => c.role?.startsWith("side_")) ?? others[0] ?? null

    const sessionIds = [
      ...new Set(
        components.flatMap((c) =>
          c.cook_session_id != null ? [c.cook_session_id] : []
        )
      ),
    ]
    const cookOf = plate
      ? sessionIds.filter((id) =>
          byId
            .get(id)
            ?.session.links.some(
              (l) => l.plate_id === plate.id && l.kind === "fresh"
            )
        )
      : []

    let badge: CellBadge | null = null
    if (plate && main?.cook_session_id != null) {
      const batch = byId.get(main.cook_session_id)
      const link = batch?.session.links.find((l) => l.component_id === main.id)
      if (batch && link) {
        const short = (d: string, slot: number) =>
          `${formatDate(d, f, { weekday: "short" })} ${slotName.get(slot) ?? ""}`.trim()
        const base = {
          sessionId: batch.session.id,
          colour: batch.colour,
          batchMeals: batch.session.meals,
          cookCell: short(batch.session.cook_date, batch.session.cook_slot_id),
          peerCells: batch.session.links
            .filter((l) => l.plate_id !== plate.id)
            .map((l) => short(l.date, l.slot_id)),
          keepDays: batch.session.keep_days,
          noHeat: batch.session.no_heat === true,
        }
        badge =
          link.kind === "fresh"
            ? { ...base, variant: "cook", portions: batch.session.portions }
            : {
                ...base,
                variant: link.kind,
                position: link.position,
                meals: batch.session.meals,
                // No plate of the plan cooks the batch fresh: say when it is.
                ...(batch.session.links.some((l) => l.kind === "fresh")
                  ? {}
                  : {
                      // A day outside the shown week carries its date too.
                      cookedOn: formatDate(
                        batch.session.cook_date,
                        f,
                        dates.includes(batch.session.cook_date)
                          ? { weekday: "long" }
                          : {
                              weekday: "long",
                              day: "numeric",
                              month: "numeric",
                            }
                      ),
                    }),
              }
      }
    }

    const subline: CellSubline | null = badge
      ? badge.variant === "cook"
        ? "cook"
        : "leftover"
      : mode === "routine"
        ? "routine"
        : null

    const warnings = [
      ...(plate ? (warningsByPlate.get(plate.id) ?? []) : []),
      ...(plate ? (warningsByCookCell.get(key) ?? []) : []),
      ...(issuesByCell.get(key) ?? []).map(
        (issue): CellWarning => ({
          code: issue.code,
          severity: issue.severity,
          issue,
        })
      ),
    ]

    const cell: BoardCell = {
      key,
      date,
      slotId,
      mode,
      plate,
      state: plate?.state ?? null,
      badge,
      prepAhead:
        badge?.variant === "cook"
          ? (byId.get(badge.sessionId)?.session.prep_ahead ?? null)
          : null,
      mainName: main?.food_name ?? null,
      mainImage: main?.image_path ?? null,
      sideText:
        sides.length > 0
          ? f.t("plan.cell.with", { names: listFormat.format(sides) })
          : null,
      subline,
      presetName: raw?.preset_name ?? null,
      note: raw?.note ?? null,
      warnings,
      attention: warnings.some(isOpen),
      kept: !warnings.some(isOpen) && warnings.some(isKept),
      hints: hints.cells.get(key) ?? [],
      sideComponentId: side?.id ?? null,
      sessionIds,
      cookOf,
      changed: changedMark(marks?.get(key), f),
      macros: plate ? (raw?.macros ?? null) : null,
      mainFoodId: main?.food_id ?? null,
      favorite: main?.favorite ?? false,
      rating: plate?.feedback?.status ?? null,
      reasonCode: plate?.reason_code ?? null,
      eatToday:
        !!badge &&
        badge.variant === "leftover" &&
        byId.get(badge.sessionId)?.session.use_by === date,
      ariaLabel: "",
    }
    cell.ariaLabel = cellAriaLabel(cell, slotName.get(slotId) ?? "", f)
    return cell
  }

  const grid = dates.map((date) => slots.map((s) => buildCell(date, s.id)))

  const days: BoardDay[] = dates.map((date, i) => {
    const day = nutrition.get(date) ?? null
    return {
      date,
      weekdayShort: formatDate(date, f, { weekday: "short" }),
      dayNumber: formatDate(date, f, { day: "numeric" }),
      weekday: formatDate(date, f, { weekday: "long" }),
      isToday: date === plan.window.today,
      nutrition: day,
      light: day
        ? lightLabel(day, (short) => slotLabel(f.t, `slot.${short}`), f)
        : null,
      hearty: day?.light_level === "hearty",
      issues: plan.issues.filter(
        (issue) =>
          issue.date === date &&
          issue.severity === "violation" &&
          isDayWide(issue)
      ),
      hints: hints.days.get(date) ?? [],
      cells: grid[i],
    }
  })

  const rows: BoardRow[] = slots.map((slot, si) => {
    const rowCells = grid.map((dayCells) => dayCells[si])
    const name = slotName.get(slot.id) ?? ""
    return {
      slotId: slot.id,
      name,
      collapsed: collapsedText(rowCells, name, f),
      cells: rowCells,
    }
  })

  const warningCells = days.flatMap((d) =>
    d.cells.filter((c) => c.attention).map((c) => c.key)
  )

  const short = (date: string) => formatDate(date, f, { weekday: "short" })
  const kept = (list: SoftIssue[], where: string) =>
    list.filter((h) => !isOpenHint(h)).map((issue) => ({ issue, where }))
  const weekHints: WeekHint[] = [
    ...hints.week.map((issue) => ({ issue, where: null })),
    ...days.flatMap((d) => [
      ...kept(d.hints, `${short(d.date)} ${d.dayNumber}`),
      ...d.cells.flatMap((c) =>
        // A hint about a dish sits on each of its meals and is listed once;
        // a day's hint shown on its meals too is listed with the day.
        kept(
          c.hints.filter((h) => h.date && h.slot_id != null),
          f.t("plan.cell.name", {
            weekday: short(c.date),
            slot: slotName.get(c.slotId) ?? "",
          })
        )
      ),
    ]),
  ]

  return {
    start: plan.window.start,
    weekHints: [
      ...weekHints.filter((h) => isOpenHint(h.issue)),
      ...weekHints.filter((h) => !isOpenHint(h.issue)),
    ],
    days,
    rows,
    cookStrip: coloured.filter(
      ({ session }) =>
        session.cook_date >= plan.window.start &&
        session.cook_date <= plan.window.end
    ),
    warningCells,
    readOnly: plan.window.end < plan.window.today,
    summary: boardSummary(plan, f),
    empty: !plan.cells.some((c) => c.plate),
  }
}

function boardSummary(plan: Plan, f: Formatter): string {
  const plates = f.t("plan.toolbar.plates", { count: plan.stats.plates })
  const cookDays = f.t("plan.toolbar.cook_days", {
    count: plan.stats.cook_days,
  })
  return `${plates}, ${cookDays}`
}

/**
 * Issues by cell key. An issue names its cell (`date` + `slot_id`). Too
 * many cooking times is caused by the day's cooking meals and sits on each
 * of them (a routine is no cooking occasion, nor is a recipe made without
 * heat). Any other issue without a
 * cell (the day's kcal, a week count) has no meal to blame: it sits on the
 * day's first plate, else its first cell, so the attention count reaches it
 * and the detail explains it; the day header carries its mark
 * (`BoardDay.issues`).
 */
function placeIssues(
  plan: Plan,
  cells: Map<string, PlanCell>
): Map<string, Issue[]> {
  const out = new Map<string, Issue[]>()
  for (const issue of plan.issues) {
    if (!issue.date) continue
    if (issue.slot_id != null) {
      push(out, cellKey(issue.date, issue.slot_id), issue)
      continue
    }
    const day = plan.cells.filter((c) => c.date === issue.date)
    const cooks = isCookLimit(issue)
      ? day.filter((c) =>
          plan.sessions.some(
            (s) =>
              !s.routine &&
              !s.no_heat &&
              s.cook_date === c.date &&
              s.cook_slot_id === c.slot_id &&
              c.plate !== null
          )
        )
      : []
    const targets =
      cooks.length > 0 ? cooks : [day.find((c) => c.plate) ?? day[0]]
    for (const c of targets) {
      if (c && cells.has(cellKey(c.date, c.slot_id))) {
        push(out, cellKey(c.date, c.slot_id), issue)
      }
    }
  }
  return out
}

/**
 * Where each soft hint shows, most important first and kept ones last: on
 * its meal (`date` and `slot_id`), on its day (`date` alone), else in the
 * week summary. A day that takes too long in the kitchen also marks the meal
 * whose cooking alone is over, else every meal cooked that day. A dish that is the main of too many meals names no day: it
 * sits on every meal of that dish, and a kept one also in the week summary
 * (once), where every kept hint is found.
 */
function placeHints(
  plan: Plan,
  cells: Map<string, PlanCell>,
  dates: string[]
): {
  cells: Map<string, SoftIssue[]>
  days: Map<string, SoftIssue[]>
  week: SoftIssue[]
} {
  const out = {
    cells: new Map<string, SoftIssue[]>(),
    days: new Map<string, SoftIssue[]>(),
    week: [] as SoftIssue[],
  }
  const sorted = sortHints(plan.soft)
  for (const hint of [
    ...sorted.filter(isOpenHint),
    ...sorted.filter((h) => !isOpenHint(h)),
  ]) {
    if (hint.date && dates.includes(hint.date)) {
      if (hint.code === "kitchen_minutes_exceeded") {
        const slots = new Set(
          hint.params.slot_id != null
            ? [Number(hint.params.slot_id)]
            : plan.sessions
                .filter((s) => s.cook_date === hint.date)
                .map((s) => s.cook_slot_id)
        )
        for (const slot of slots) {
          const cooking = cellKey(hint.date, slot)
          if (cells.has(cooking)) push(out.cells, cooking, hint)
        }
      }
      const key = cellKey(hint.date, hint.slot_id ?? 0)
      if (hint.slot_id != null && cells.has(key)) push(out.cells, key, hint)
      else push(out.days, hint.date, hint)
      continue
    }
    if (hint.code === "dish_repeats_exceeded") {
      // The rule counts lunches and dinners, not breakfasts and snacks.
      const counted = new Set(
        plan.slots.filter((s) => s.kind === "meal").map((s) => s.id)
      )
      const meals = plan.cells.filter(
        (c) =>
          c.plate &&
          counted.has(c.slot_id) &&
          // The dish in the main position, as the rule counts it. A hidden
          // variant has its own food id and stays unmarked.
          c.plate.components.find((p) => p.position === "main")?.food_id ===
            hint.params.food_id
      )
      for (const c of meals) push(out.cells, cellKey(c.date, c.slot_id), hint)
      // On its meals an open one needs no second place.
      if (meals.length > 0 && isOpenHint(hint)) continue
    }
    out.week.push(hint)
  }
  return out
}

/**
 * The other cells of a plate's batch closure (D3): every plate reachable
 * through the window's session links, in date and slot order. Confirm and
 * Unlock act on all of them; the Unlock dialog names them (D34).
 */
export function closureCells(
  plan: Plan,
  plateId: number
): { date: string; slotId: number }[] {
  const plates = new Set([plateId])
  const queue = [plateId]
  while (queue.length > 0) {
    const id = queue.pop()!
    for (const s of plan.sessions) {
      if (!s.links.some((l) => l.plate_id === id)) continue
      for (const l of s.links) {
        if (plates.has(l.plate_id)) continue
        plates.add(l.plate_id)
        queue.push(l.plate_id)
      }
    }
  }
  plates.delete(plateId)
  const out = new Map<number, { date: string; slotId: number }>()
  for (const s of plan.sessions) {
    for (const l of s.links) {
      if (plates.has(l.plate_id)) {
        out.set(l.plate_id, { date: l.date, slotId: l.slot_id })
      }
    }
  }
  const rank = new Map(plan.slots.map((s) => [s.id, s.sort_order]))
  return [...out.values()].sort(
    (a, b) =>
      a.date.localeCompare(b.date) ||
      (rank.get(a.slotId) ?? 0) - (rank.get(b.slotId) ?? 0)
  )
}

/** "Breakfast: Oats every day" when every cell is a routine without a
 *  plate; null otherwise. */
function collapsedText(
  cells: BoardCell[],
  slotName: string,
  f: Formatter
): string | null {
  if (cells.length === 0) return null
  if (!cells.every((c) => c.mode === "routine" && !c.plate)) return null
  const names = new Set(cells.map((c) => c.presetName))
  const routine =
    names.size === 1 && cells[0].presetName
      ? cells[0].presetName
      : f.t("plan.cell.routine")
  return f.t("plan.row.collapsed", { slot: slotName, routine })
}

/** Stands in for the old name while a caption is split around it. */
const NAME_AT = "\u0001"

function changedMark(
  review: ReviewCell | undefined,
  f: Formatter
): ChangedMark | null {
  if (!review) return null
  const mark = cellMark(review)
  if (!mark) return null
  const split = (key: string) => {
    const [lead, trail = ""] = f.t(key, { before: NAME_AT }).split(NAME_AT)
    return { lead, old: mark.before, trail }
  }
  const parts =
    mark.kind === "new"
      ? { lead: f.t("plan.cell.changed_new"), old: "", trail: "" }
      : mark.kind === "cook"
        ? { lead: f.t("plan.cell.changed_cook"), old: "", trail: "" }
        : mark.kind === "added"
          ? {
              lead: f.t("plan.cell.changed_added", { names: mark.before }),
              old: "",
              trail: "",
            }
          : mark.kind === "portions"
            ? {
                lead: f.t("plan.cell.changed_was_portions", {
                  count: Number(mark.before),
                }),
                old: "",
                trail: "",
              }
            : mark.kind === "removed"
              ? split("plan.cell.changed_removed")
              : split("plan.cell.changed_was")
  const caption = `${parts.lead}${parts.old}${parts.trail}`
  return {
    ...parts,
    caption,
    kind: mark.kind,
    before: mark.kind === "new" || mark.kind === "added" ? "" : mark.before,
    changeId: review.changeId,
    group: review.group,
  }
}

function cellAriaLabel(cell: BoardCell, slot: string, f: Formatter): string {
  const parts = [
    f.t("plan.cell.name", {
      weekday: formatDate(cell.date, f, { weekday: "long" }),
      slot,
    }),
  ]
  if (cell.plate) {
    if (cell.mainName) parts.push(cell.mainName)
    if (cell.sideText) parts.push(cell.sideText)
    if (cell.badge) parts.push(badgeSpeech(cell.badge, f))
    else if (!cell.mainName) parts.push(f.t("plan.cell.empty_plate"))
    // Only a pin is news; an unpinned meal is the plan as it stands (D1).
    if (cell.state === "confirmed") parts.push(f.t("plan.cell.state_confirmed"))
  } else if (cell.mode === "none") {
    parts.push(f.t("plan.cell.no_plate"))
    if (cell.note) parts.push(cell.note)
  } else if (cell.mode === "routine") {
    parts.push(f.t("plan.cell.routine"))
    if (cell.presetName) parts.push(cell.presetName)
  } else {
    parts.push(f.t("plan.cell.nothing_planned"))
  }
  if (cell.attention) parts.push(f.t("plan.cell.needs_attention"))
  else if (cell.kept) parts.push(f.t("plan.kept.cell"))
  if (cell.hints.some(isOpenHint)) parts.push(f.t("plan.hint.cell"))
  if (cell.changed) {
    parts.push(
      cell.changed.kind === "cook"
        ? f.t("plan.cell.changed_aria_cook", { food: cell.changed.before })
        : cell.changed.before
          ? f.t("plan.cell.changed_aria", { before: cell.changed.before })
          : f.t("plan.cell.changed_aria_new")
    )
  }
  return parts.join(", ")
}

/** The badge read out in words: "cook here, 6 portions", "leftover 3 of 3". */
function badgeSpeech(badge: CellBadge, f: Formatter): string {
  switch (badge.variant) {
    case "cook":
      return f.t("plan.cell.speech_cook", {
        count: badge.portions,
        portions: formatAmount(badge.portions, f),
      })
    case "leftover":
      return f.t(
        badge.cookedOn
          ? "plan.cell.speech_leftover_cooked"
          : "plan.cell.speech_leftover",
        {
          position: badge.position,
          meals: badge.meals,
          weekday: badge.cookedOn,
        }
      )
    case "frozen":
      return f.t("plan.cell.speech_frozen", {
        position: badge.position,
        meals: badge.meals,
      })
    default:
      return batchBadgeText(badge, f)
  }
}

function push<K, V>(map: Map<K, V[]>, key: K, value: V) {
  const list = map.get(key)
  if (list) list.push(value)
  else map.set(key, [value])
}

/** The dates from start to end inclusive (YYYY-MM-DD, calendar days). */
function windowDates(start: string, end: string): string[] {
  const out: string[] = []
  const [y, m, d] = start.split("-").map(Number)
  for (let i = 0; i < 31; i++) {
    const day = new Date(Date.UTC(y, m - 1, d + i)).toISOString().slice(0, 10)
    if (day > end) break
    out.push(day)
  }
  return out
}

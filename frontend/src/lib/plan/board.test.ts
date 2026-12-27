import { beforeEach, describe, expect, it } from "vitest"

import type { Issue, Plan, SoftIssue } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import {
  mockAc1Plates,
  mockDraftPlan,
  mockPlan,
  mockPlate,
  mockPlateComponent,
  mockSession,
  mockSessionWithWarnings,
} from "@/test/fixtures"

import { buildBoard, closureCells, type BoardCell } from "./board"
import { batchBadgeText } from "./format"

function cellAt(
  board: ReturnType<typeof buildBoard>,
  date: string,
  slotId: number
): BoardCell {
  const cell = board.days
    .find((d) => d.date === date)
    ?.cells.find((c) => c.slotId === slotId)
  if (!cell) throw new Error(`no cell ${date}|${slotId}`)
  return cell
}

/** mockPlan with every cell of slot 1 set to `mode` (and preset Oats). */
function withBreakfast(
  mode: "routine" | "plan",
  override?: (date: string) => Partial<Plan["cells"][number]>
): Plan {
  return {
    ...mockPlan,
    cells: mockPlan.cells.map((c) =>
      c.slot_id === 1
        ? {
            ...c,
            mode,
            preset_id: mode === "routine" ? 5 : null,
            preset_name: mode === "routine" ? "Oats" : null,
            ...override?.(c.date),
          }
        : c
    ),
  }
}

describe("buildBoard", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  it("gives a routine session no badge (a routine is no cooking occasion)", () => {
    const plan: Plan = {
      ...mockPlan,
      sessions: mockPlan.sessions.map((x) => ({ ...x, routine: true })),
    }
    const board = buildBoard(plan, i18n)
    expect(cellAt(board, "2026-11-01", 3).badge).toBeNull()
    expect(cellAt(board, "2026-11-02", 2).badge).toBeNull()
  })

  it("F3-AC1: gives the AC-1 batch its cook and leftover badges in one colour", () => {
    const board = buildBoard(mockPlan, i18n)

    const cook = cellAt(board, "2026-11-01", 3)
    const lunch = cellAt(board, "2026-11-02", 2)
    const dinner = cellAt(board, "2026-11-02", 3)

    expect(cook.badge).toMatchObject({ variant: "cook", portions: 6 })
    expect(batchBadgeText(cook.badge!, i18n)).toBe("Cook × 6")
    expect(batchBadgeText(lunch.badge!, i18n)).toBe("2/3")
    expect(batchBadgeText(dinner.badge!, i18n)).toBe("3/3")

    expect(board.cookStrip).toHaveLength(1)
    const colour = board.cookStrip[0].colour
    expect([cook, lunch, dinner].map((c) => c.badge?.colour)).toEqual([
      colour,
      colour,
      colour,
    ])

    expect(cook.subline).toBe("cook")
    expect(cook.cookOf).toEqual([7])
    expect(lunch.subline).toBe("leftover")
    expect(lunch.cookOf).toEqual([])
    expect(lunch.sessionIds).toEqual([7])
  })

  it("says when a batch is cooked that no plate of the plan cooks fresh", () => {
    const plan: Plan = {
      ...mockPlan,
      sessions: mockPlan.sessions.map((x) => ({
        ...x,
        links: x.links.filter((l) => l.kind !== "fresh"),
      })),
    }
    const lunch = cellAt(buildBoard(plan, i18n), "2026-11-02", 2)
    expect(lunch.badge).toMatchObject({
      variant: "leftover",
      cookedOn: "Sunday",
    })
    expect(batchBadgeText(lunch.badge!, i18n)).toMatch(/· Sunday$/)
    expect(lunch.ariaLabel).toContain("cooked Sunday")
  })

  it("names the date of a cooking day outside the shown week", () => {
    const plan: Plan = {
      ...mockPlan,
      sessions: mockPlan.sessions.map((x) => ({
        ...x,
        cook_date: "2026-10-30",
        links: x.links.filter((l) => l.kind !== "fresh"),
      })),
    }
    const lunch = cellAt(buildBoard(plan, i18n), "2026-11-02", 2)
    expect(lunch.badge).toMatchObject({ cookedOn: "Friday, 10/30" })
  })

  it("lays out 7 days from the window start, each with its slots and meter", () => {
    const board = buildBoard(mockPlan, i18n)
    expect(board.days.map((d) => d.date)).toEqual([
      "2026-10-31",
      "2026-11-01",
      "2026-11-02",
      "2026-11-03",
      "2026-11-04",
      "2026-11-05",
      "2026-11-06",
    ])
    expect(board.days[0].weekdayShort).toBe("Sat")
    expect(board.days[0].dayNumber).toBe("31")
    expect(board.days[0].isToday).toBe(true)
    expect(board.days[2].nutrition?.macros.kcal).toBe(1040)
    expect(board.rows.map((r) => r.name)).toEqual([
      "Breakfast",
      "Lunch",
      "Dinner",
    ])
    expect(board.rows[2].cells).toHaveLength(7)
    expect(board.empty).toBe(false)
    expect(board.readOnly).toBe(false)
  })

  it("names a cell in full for screen readers", () => {
    const board = buildBoard(mockPlan, i18n)
    expect(cellAt(board, "2026-11-02", 3).ariaLabel).toBe(
      "Monday dinner, Chili, leftover 3 of 3, pinned"
    )
    expect(cellAt(board, "2026-11-01", 3).ariaLabel).toBe(
      "Sunday dinner, Chili, cook here, 6 portions, pinned"
    )
    expect(cellAt(board, "2026-11-03", 1).ariaLabel).toBe(
      "Tuesday breakfast, nothing planned"
    )
  })

  it("says one portion in the singular", async () => {
    const one = { ...mockPlan, sessions: [{ ...mockSession, portions: 1 }] }
    expect(cellAt(buildBoard(one, i18n), "2026-11-01", 3).ariaLabel).toBe(
      "Sunday dinner, Chili, cook here, 1 portion, pinned"
    )
    await i18n.changeLanguage("de")
    try {
      expect(cellAt(buildBoard(one, i18n), "2026-11-01", 3).ariaLabel).toBe(
        "Sonntag Abendessen, Chili, hier kochen, 1 Portion, festgehalten"
      )
    } finally {
      await i18n.changeLanguage("en")
    }
  })

  it("F3-AC2: collapses an all-routine breakfast row", () => {
    const board = buildBoard(withBreakfast("routine"), i18n)
    expect(board.rows[0].collapsed).toBe("Breakfast: Oats every day")
    expect(board.rows[1].collapsed).toBeNull()
  })

  it("F3-AC2: does not collapse a routine row with one plan cell", () => {
    const board = buildBoard(
      withBreakfast("routine", (date) =>
        date === "2026-11-03"
          ? { mode: "plan", preset_id: null, preset_name: null }
          : {}
      ),
      i18n
    )
    expect(board.rows[0].collapsed).toBeNull()
    expect(cellAt(board, "2026-11-04", 1).subline).toBe("routine")
  })

  it("labels no-plate and routine cells", () => {
    const plan = withBreakfast("routine", (date) =>
      date === "2026-11-03" ? { mode: "none", note: "Hotel breakfast" } : {}
    )
    const board = buildBoard(plan, i18n)
    expect(cellAt(board, "2026-11-03", 1).ariaLabel).toBe(
      "Tuesday breakfast, No plate, Hotel breakfast"
    )
    expect(cellAt(board, "2026-11-04", 1).ariaLabel).toBe(
      "Wednesday breakfast, Routine, Oats"
    )
  })

  it("names the main food and the sides", () => {
    const plate = mockPlate({
      id: 40,
      date: "2026-11-05",
      slot_id: 3,
      components: [
        mockPlateComponent({
          id: 41,
          food_name: "Rice",
          role: "side_starch",
          cook_session_id: undefined,
          sort_order: 1,
        }),
        mockPlateComponent({
          id: 42,
          food_name: "Salad",
          role: "side_veg",
          cook_session_id: undefined,
          sort_order: 2,
        }),
        mockPlateComponent({
          id: 43,
          food_name: "Curry",
          role: "main",
          cook_session_id: undefined,
          sort_order: 0,
        }),
      ],
    })
    const plan: Plan = {
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.date === "2026-11-05" && c.slot_id === 3 ? { ...c, plate } : c
      ),
    }
    const cell = cellAt(buildBoard(plan, i18n), "2026-11-05", 3)
    expect(cell.mainName).toBe("Curry")
    expect(cell.sideText).toBe("with Rice and Salad")
    expect(cell.badge).toBeNull()
  })

  it("puts warnings on their plates and session-wide ones on the cook cell", () => {
    const plan: Plan = {
      ...mockPlan,
      sessions: [{ ...mockSessionWithWarnings, id: 7 }],
    }
    const board = buildBoard(plan, i18n)
    const codes = (c: BoardCell) => c.warnings.map((w) => w.code)
    expect(codes(cellAt(board, "2026-11-01", 3))).toEqual(["deficit"])
    expect(codes(cellAt(board, "2026-11-02", 2))).toEqual([
      "leftover_before_cook",
    ])
    expect(board.warningCells).toEqual(["2026-11-01|3", "2026-11-02|2"])
    expect(cellAt(board, "2026-11-02", 2).ariaLabel).toMatch(/needs attention$/)
  })

  it("leaves sessions cooked before the window out of the cook strip", () => {
    const plan: Plan = {
      ...mockPlan,
      window: { ...mockPlan.window, start: "2026-11-02", end: "2026-11-08" },
    }
    expect(buildBoard(plan, i18n).cookStrip).toHaveLength(0)
  })

  it("marks a past window read-only and an empty one empty", () => {
    const plan: Plan = {
      ...mockPlan,
      window: { ...mockPlan.window, today: "2026-11-20", is_current: false },
      cells: mockPlan.cells.map((c) => ({ ...c, plate: null })),
    }
    const board = buildBoard(plan, i18n)
    expect(board.readOnly).toBe(true)
    expect(board.empty).toBe(true)
  })
})

describe("buildBoard: drafts and issues (F2)", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  it("F2-AC1: marks draft and confirmed cells", () => {
    const board = buildBoard(mockDraftPlan, i18n)
    expect(cellAt(board, "2026-11-01", 3).state).toBe("draft")
    expect(cellAt(board, "2026-11-02", 2).state).toBe("draft")
    expect(cellAt(board, "2026-11-03", 3).state).toBe("confirmed")
    expect(cellAt(board, "2026-11-04", 3).state).toBeNull()
    expect(cellAt(board, "2026-11-02", 3).ariaLabel).toBe(
      "Monday dinner, Chili, leftover 3 of 3"
    )
    expect(cellAt(board, "2026-11-03", 3).ariaLabel).toMatch(/, pinned$/)
  })

  it("F2-AC1: counts violations, not warnings, into the attention count", () => {
    const plan: Plan = {
      ...mockDraftPlan,
      issues: [
        ...mockDraftPlan.issues,
        {
          rule: "H5",
          code: "diet_unknown",
          severity: "warning",
          date: "2026-11-03",
          slot_id: 3,
          plate_id: 4,
          params: { food_id: 4 },
        },
        {
          rule: "H1",
          code: "missing_plate",
          severity: "violation",
          date: "2026-11-05",
          slot_id: 3,
          params: { mode: "plan" },
        },
      ],
    }
    const board = buildBoard(plan, i18n)

    // H2 names only Sunday: it sits on Sunday's cook cell.
    const sunday = cellAt(board, "2026-11-01", 3)
    expect(sunday.warnings).toEqual([
      {
        code: "too_many_cook_occasions",
        severity: "violation",
        issue: mockDraftPlan.issues[0],
      },
    ])
    expect(sunday.attention).toBe(true)

    const tofu = cellAt(board, "2026-11-03", 3)
    expect(tofu.warnings.map((w) => w.code)).toEqual(["diet_unknown"])
    expect(tofu.attention).toBe(false)
    expect(tofu.ariaLabel).not.toMatch(/needs attention/)

    // An empty cell can need attention too.
    expect(cellAt(board, "2026-11-05", 3).attention).toBe(true)
    expect(board.warningCells).toEqual(["2026-11-01|3", "2026-11-05|3"])
  })

  it("too many cooking times marks every cooking meal of the day and the day header", () => {
    // Monday: a dish cooks at lunch, the dinner's batch is a routine.
    const second = {
      ...mockDraftPlan.sessions[0],
      id: 99,
      cook_date: "2026-11-02",
      cook_slot_id: 2,
      links: [],
      warnings: [],
    }
    const routine = { ...second, id: 98, cook_slot_id: 3, routine: true }
    const h2: Issue = {
      rule: "H2",
      code: "too_many_cook_occasions",
      severity: "violation",
      date: "2026-11-02",
      params: { count: 2, max: 1 },
    }
    const board = buildBoard(
      {
        ...mockDraftPlan,
        sessions: [...mockDraftPlan.sessions, second, routine],
        issues: [h2],
      },
      i18n
    )
    // The cooking meal carries it; the routine's meal on the same day
    // does not (a routine is no cooking occasion).
    expect(cellAt(board, "2026-11-02", 2).warnings.map((w) => w.issue)).toEqual(
      [h2]
    )
    expect(cellAt(board, "2026-11-02", 3).warnings).toEqual([])
    expect(board.warningCells).toEqual(["2026-11-02|2"])
    const monday = board.days.find((d) => d.date === "2026-11-02")!
    expect(monday.issues).toEqual([h2])
    expect(board.days.filter((d) => d.issues.length > 0)).toEqual([monday])
  })

  it("too many cooking times never marks a meal made without heat", () => {
    const cold = {
      ...mockDraftPlan.sessions[0],
      id: 99,
      cook_date: "2026-11-02",
      cook_slot_id: 2,
      links: [],
      warnings: [],
      no_heat: true,
    }
    const cooked = { ...cold, id: 98, cook_slot_id: 3, no_heat: false }
    const h2: Issue = {
      rule: "H2",
      code: "too_many_cook_occasions",
      severity: "violation",
      date: "2026-11-02",
      params: { count: 2, max: 1 },
    }
    const board = buildBoard(
      {
        ...mockDraftPlan,
        sessions: [...mockDraftPlan.sessions, cold, cooked],
        issues: [h2],
      },
      i18n
    )
    expect(cellAt(board, "2026-11-02", 2).warnings).toEqual([])
    expect(cellAt(board, "2026-11-02", 3).warnings.map((w) => w.issue)).toEqual(
      [h2]
    )
  })

  it("a day-wide issue without a cause is the day header's, with one meal for the attention count", () => {
    const h9: Issue = {
      rule: "H9",
      code: "kcal_below_floor",
      severity: "violation",
      date: "2026-11-02",
      params: { kcal: 900, floor_kcal: 1500 },
    }
    const board = buildBoard({ ...mockDraftPlan, issues: [h9] }, i18n)
    expect(board.days.find((d) => d.date === "2026-11-02")!.issues).toEqual([
      h9,
    ])
    // Monday's first plate, not every cooking meal of the day.
    expect(board.warningCells).toEqual(["2026-11-02|2"])
  })

  it("a week count stays off the day headers", () => {
    const meat: Issue = {
      rule: "H5",
      code: "meat_days_exceeded",
      severity: "violation",
      date: mockDraftPlan.window.start,
      params: { days: 4, max: 3 },
    }
    const board = buildBoard({ ...mockDraftPlan, issues: [meat] }, i18n)
    expect(board.days.every((d) => d.issues.length === 0)).toBe(true)
    // The attention count still reaches it.
    expect(board.warningCells).toHaveLength(1)
  })

  it("an H9 warning on a confirmed day shows on its cell but is not counted", () => {
    const plan: Plan = {
      ...mockDraftPlan,
      issues: [
        {
          rule: "H9",
          code: "kcal_below_floor",
          severity: "warning",
          date: "2026-11-03",
          slot_id: 3,
          params: { kcal: 900, floor_kcal: 1500 },
        },
      ],
    }
    const board = buildBoard(plan, i18n)
    const cell = cellAt(board, "2026-11-03", 3)
    expect(cell.warnings.map((w) => w.code)).toContain("kcal_below_floor")
    expect(cell.attention).toBe(false)
    expect(board.warningCells).not.toContain("2026-11-03|3")
  })

  it("F2-AC1: merges session warnings and issues on one cell", () => {
    const plan: Plan = {
      ...mockDraftPlan,
      sessions: [
        { ...mockSessionWithWarnings, id: 7 },
        ...mockDraftPlan.sessions.slice(1),
      ],
    }
    const cell = cellAt(buildBoard(plan, i18n), "2026-11-01", 3)
    expect(cell.warnings.map((w) => [w.code, w.issue === null])).toEqual([
      ["deficit", true],
      ["too_many_cook_occasions", false],
    ])
  })

  it("summarises the window's plates, pinned or not (plan redesign D1)", () => {
    expect(mockDraftPlan.stats).toMatchObject({ plates: 4, cook_days: 2 })
    expect(buildBoard(mockDraftPlan, i18n).summary).toBe(
      "4 plates, 2 cook days"
    )
    expect(buildBoard(mockPlan, i18n).summary).toBe("3 plates, 1 cook day")
  })

  it("picks the side for Different side", () => {
    const plate = mockPlate({
      id: 40,
      date: "2026-11-05",
      slot_id: 3,
      state: "draft",
      components: [
        mockPlateComponent({ id: 43, food_name: "Curry", role: "main" }),
        mockPlateComponent({
          id: 44,
          food_name: "Yoghurt",
          role: "sauce",
          sort_order: 1,
        }),
        mockPlateComponent({
          id: 41,
          food_name: "Rice",
          role: "side_starch",
          sort_order: 2,
        }),
      ],
    })
    const plan: Plan = {
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.date === "2026-11-05" && c.slot_id === 3 ? { ...c, plate } : c
      ),
    }
    const board = buildBoard(plan, i18n)
    expect(cellAt(board, "2026-11-05", 3).sideComponentId).toBe(41)
    // Chili alone has no side.
    expect(cellAt(board, "2026-11-01", 3).sideComponentId).toBeNull()
  })
})

describe("closureCells", () => {
  it("lists the other plates of a leftover's batch in board order", () => {
    expect(closureCells(mockDraftPlan, 3)).toEqual([
      { date: "2026-11-01", slotId: 3 },
      { date: "2026-11-02", slotId: 2 },
    ])
  })

  it("follows a plate into a second batch", () => {
    const plan: Plan = {
      ...mockDraftPlan,
      sessions: mockDraftPlan.sessions.map((s) =>
        s.id === 9
          ? {
              ...s,
              links: [
                ...s.links,
                { ...s.links[0], plate_id: 2, date: "2026-11-02", slot_id: 2 },
              ],
            }
          : s
      ),
    }
    expect(closureCells(plan, 1)).toEqual([
      { date: "2026-11-02", slotId: 2 },
      { date: "2026-11-02", slotId: 3 },
      { date: "2026-11-03", slotId: 3 },
    ])
  })

  it("is empty for a plate alone in its batch", () => {
    expect(closureCells(mockDraftPlan, 4)).toEqual([])
  })
})

describe("buildBoard changed marks", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  const review = (patch: object) =>
    new Map([
      [
        "2026-11-01|3",
        {
          key: "2026-11-01|3",
          date: "2026-11-01",
          slot_id: 3,
          slot_key: "slot.dinner",
          group: 1,
          state: "applied" as const,
          before: {
            kind: "plate" as const,
            foods: [{ name: "Lentil curry", role: "main" }],
            eaters: null,
            portions: null,
            frozen: null,
          },
          after: {
            kind: "plate" as const,
            foods: [{ name: "Chili", role: "main" }],
            eaters: null,
            portions: null,
            frozen: null,
          },
          changeId: 5,
          ...patch,
        },
      ],
    ])

  it("marks a reviewed cell with the old name and appends it to the aria label", () => {
    const board = buildBoard(mockPlan, i18n, review({}))
    const cell = cellAt(board, "2026-11-01", 3)
    expect(cell.changed).toMatchObject({
      lead: "was ",
      old: "Lentil curry",
      caption: "was Lentil curry",
      changeId: 5,
    })
    expect(cell.ariaLabel).toMatch(
      /Changed by the assistant, was Lentil curry\.$/
    )
    expect(cellAt(board, "2026-11-02", 3).changed).toBeNull()
  })

  it("is German too", async () => {
    await i18n.changeLanguage("de")
    const cell = cellAt(buildBoard(mockPlan, i18n, review({})), "2026-11-01", 3)
    expect(cell.changed?.caption).toBe("vorher Lentil curry")
    expect(cell.ariaLabel).toMatch(
      /Vom Assistenten geändert, vorher Lentil curry\.$/
    )
  })
})

describe("buildBoard: a broken rule the user kept", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  const second = {
    ...mockDraftPlan.sessions[0],
    id: 99,
    cook_date: "2026-11-02",
    cook_slot_id: 2,
    links: [],
    warnings: [],
  }
  const h2: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-02",
    params: { count: 2, max: 1 },
  }
  const plan = (issues: Issue[]): Plan => ({
    ...mockDraftPlan,
    sessions: [...mockDraftPlan.sessions, second],
    issues,
  })

  it("stays on its meal and day but needs no attention", () => {
    const kept = { ...h2, accepted: true }
    const board = buildBoard(plan([kept]), i18n)
    const cell = cellAt(board, "2026-11-02", 2)
    expect(cell.warnings.map((w) => w.issue)).toEqual([kept])
    expect(cell.attention).toBe(false)
    expect(cell.kept).toBe(true)
    expect(cell.ariaLabel).toMatch(/kept on purpose$/)
    expect(cell.ariaLabel).not.toMatch(/needs attention/)
    expect(board.days.find((d) => d.date === "2026-11-02")!.issues).toEqual([
      kept,
    ])
    // The toolbar's count and its step-through read this list.
    expect(board.warningCells).toEqual([])
  })

  it("counts again once it is open: taken back, or worse than accepted", () => {
    const board = buildBoard(plan([{ ...h2, accepted: false }]), i18n)
    const cell = cellAt(board, "2026-11-02", 2)
    expect(cell.attention).toBe(true)
    expect(cell.kept).toBe(false)
    expect(board.warningCells).toEqual(["2026-11-02|2"])
  })

  it("an open rule beside a kept one still needs attention", () => {
    const open: Issue = {
      rule: "H5",
      code: "diet_incompatible",
      severity: "violation",
      date: "2026-11-02",
      slot_id: 2,
      params: {},
    }
    const board = buildBoard(plan([{ ...h2, accepted: true }, open]), i18n)
    const cell = cellAt(board, "2026-11-02", 2)
    expect(cell.attention).toBe(true)
    expect(cell.kept).toBe(false)
    expect(board.warningCells).toEqual(["2026-11-02|2"])
  })
})

describe("buildBoard: soft hints", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  const soft = (
    code: string,
    params: SoftIssue["params"] = {},
    at: Pick<SoftIssue, "date" | "slot_id" | "accepted"> = {}
  ): SoftIssue => ({ rule: "S2", code, severity: "soft", params, ...at })
  // Chili (food 10) is the main of Sunday, Monday and Tuesday dinner.
  const extra = soft(
    "add_on_excess",
    { name: "Apple", grams: 150, reason: "duplicates_main" },
    { date: "2026-11-02", slot_id: 3 }
  )
  const protein = soft(
    "protein_below_target",
    { protein_g: 92.4, target_g: 165 },
    { date: "2026-11-02" }
  )
  const kcal = soft(
    "kcal_below_band",
    { kcal: 1450, band_low_kcal: 1800, band_high_kcal: 2100 },
    { date: "2026-11-02" }
  )
  const meat = soft("week_meat_above_dge", { meat_g: 466, max_g: 300 })
  const dish = soft("dish_repeats_exceeded", {
    food_id: mockAc1Plates[0].components[0].food_id,
    name: "Chili",
    meals: 4,
    max: 3,
  })
  const plan = (softIssues: SoftIssue[]): Plan => ({
    ...mockPlan,
    soft: softIssues,
  })

  it("puts a hint on its meal, its day or the week", () => {
    const board = buildBoard(plan([meat, protein, extra, kcal]), i18n)
    expect(cellAt(board, "2026-11-02", 3).hints).toEqual([extra])
    // The day's hints, most important first.
    expect(board.days.find((d) => d.date === "2026-11-02")!.hints).toEqual([
      kcal,
      protein,
    ])
    expect(board.weekHints).toEqual([{ issue: meat, where: null }])
    // Nothing else carries one.
    expect(
      board.days.flatMap((d) => d.cells).filter((c) => c.hints.length > 0)
    ).toHaveLength(1)
    expect(board.days.filter((d) => d.hints.length > 0)).toHaveLength(1)
  })

  it("a dish that is the main too often sits on each of its meals", () => {
    const board = buildBoard(plan([dish]), i18n)
    const marked = board.days
      .flatMap((d) => d.cells)
      .filter((c) => c.hints.length > 0)
    expect(marked.map((c) => c.key)).toEqual(
      mockAc1Plates.map((p) => `${p.date}|${p.slot_id}`)
    )
    expect(marked.length).toBeGreaterThan(1)
    // On its meals it needs no second place.
    expect(board.weekHints).toEqual([])
  })

  it("the counted dish is the one in the main position, whatever its role", () => {
    // A main-role dish eaten as the side of another main: not a meal of it.
    const [first] = mockAc1Plates
    const asSide = {
      ...first,
      components: [
        { ...first.components[0], position: "side" as const },
        {
          ...first.components[0],
          id: 901,
          food_id: 4711,
          role: "side_veg" as const,
          position: "main" as const,
        },
      ],
    }
    const hintsWith = (hint: SoftIssue) => {
      const base = plan([hint])
      const board = buildBoard(
        {
          ...base,
          cells: base.cells.map((c) =>
            c.plate?.id === first.id ? { ...c, plate: asSide } : c
          ),
        },
        i18n
      )
      return cellAt(board, first.date, first.slot_id).hints
    }
    expect(hintsWith(dish)).toEqual([])
    const other = { ...dish, params: { ...dish.params, food_id: 4711 } }
    expect(hintsWith(other)).toEqual([other])
  })

  it("the dish as a breakfast is not one of the counted meals", () => {
    const breakfast = { ...mockAc1Plates[0], id: 77, slot_id: 1 }
    const base = plan([dish])
    const board = buildBoard(
      {
        ...base,
        cells: base.cells.map((c) =>
          c.date === breakfast.date && c.slot_id === 1
            ? { ...c, plate: breakfast }
            : c
        ),
      },
      i18n
    )
    expect(cellAt(board, breakfast.date, 1).hints).toEqual([])
    expect(cellAt(board, breakfast.date, 3).hints).toEqual([dish])
  })

  it("a dish no meal of the board shows is a hint about the week", () => {
    const other = { ...dish, params: { ...dish.params, food_id: 99999 } }
    const board = buildBoard(plan([other]), i18n)
    expect(board.days.flatMap((d) => d.cells.flatMap((c) => c.hints))).toEqual(
      []
    )
    expect(board.weekHints).toEqual([{ issue: other, where: null }])
  })

  it("is no attention: not in the count, not in the step-through", () => {
    const board = buildBoard(plan([meat, protein, extra, kcal, dish]), i18n)
    expect(board.warningCells).toEqual([])
    const cell = cellAt(board, "2026-11-02", 3)
    expect(cell.attention).toBe(false)
    expect(cell.warnings).toEqual([])
    expect(cell.ariaLabel).toMatch(/has a hint$/)
    expect(cell.ariaLabel).not.toMatch(/needs attention/)
    expect(board.days.every((d) => d.issues.length === 0)).toBe(true)
  })

  it("a kept hint stays with its meal and day, listed after the open ones, and is found in the week list", () => {
    const k = <T extends SoftIssue>(h: T) => ({ ...h, accepted: true })
    const board = buildBoard(
      plan([k(extra), k(protein), kcal, k(dish), meat]),
      i18n
    )
    const cell = cellAt(board, "2026-11-02", 3)
    expect(cell.hints).toEqual([k(dish), k(extra)])
    // Nothing open on the meal: its label says nothing about a hint.
    expect(cell.ariaLabel).not.toMatch(/hint/)
    expect(board.days.find((d) => d.date === "2026-11-02")!.hints).toEqual([
      kcal,
      k(protein),
    ])
    expect(board.weekHints).toEqual([
      { issue: meat, where: null },
      { issue: k(dish), where: null },
      { issue: k(protein), where: "Mon 2" },
      { issue: k(extra), where: "Mon dinner" },
    ])
  })

  it("a day over its kitchen minutes marks the day and the meals cooked on it", () => {
    // Chili is cooked on Sunday dinner; Monday and Tuesday eat its leftovers.
    const over = soft(
      "kitchen_minutes_exceeded",
      { minutes: 50, max: 30, count: "preparation" },
      { date: "2026-11-01" }
    )
    const board = buildBoard(plan([over]), i18n)
    expect(board.days.find((d) => d.date === "2026-11-01")!.hints).toEqual([
      over,
    ])
    const marked = board.days
      .flatMap((d) => d.cells)
      .filter((c) => c.hints.length > 0)
    expect(marked.map((c) => c.key)).toEqual(["2026-11-01|3"])
    expect(board.weekHints).toEqual([])
    // Kept, it is listed once, with its day.
    const kept = { ...over, accepted: true }
    expect(buildBoard(plan([kept]), i18n).weekHints).toEqual([
      { issue: kept, where: "Sun 1" },
    ])
  })

  it("one meal alone over the kitchen minutes is the one marked", () => {
    const over = soft(
      "kitchen_minutes_exceeded",
      { minutes: 50, max: 30, count: "total", slot_id: 2 },
      { date: "2026-11-01" }
    )
    const board = buildBoard(plan([over]), i18n)
    expect(cellAt(board, "2026-11-01", 2).hints).toEqual([over])
    expect(cellAt(board, "2026-11-01", 3).hints).toEqual([])
    expect(board.days.find((d) => d.date === "2026-11-01")!.hints).toEqual([
      over,
    ])
  })

  it("a hint whose meal the board does not show falls back to its day", () => {
    const board = buildBoard(plan([{ ...extra, slot_id: 404 }]), i18n)
    expect(board.days.find((d) => d.date === "2026-11-02")!.hints).toHaveLength(
      1
    )
  })
})

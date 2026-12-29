import { beforeEach, describe, expect, it } from "vitest"

import type { EditIssues, Issue, Plan, SoftIssue } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockDraftPlan, mockPlan } from "@/test/fixtures"

import {
  editEmphasis,
  editNoticeText,
  hardEditIssues,
  issueLine,
  mergeEditIssues,
  standingEditIssues,
} from "./issues"

// 2026-11-02 is a Monday.
const cooks: Issue = {
  rule: "H2",
  code: "too_many_cook_occasions",
  severity: "violation",
  date: "2026-11-02",
  params: { count: 2, max: 1 },
}
const diet: Issue = {
  rule: "H5",
  code: "diet_incompatible",
  severity: "violation",
  date: "2026-11-03",
  slot_id: 3,
  params: {},
}
const floor: Issue = {
  rule: "H9",
  code: "kcal_below_floor",
  severity: "violation",
  date: "2026-11-04",
  params: { kcal: 900, floor_kcal: 1500 },
}
const meat: Issue = {
  rule: "H5",
  code: "meat_days_exceeded",
  severity: "violation",
  date: "2026-11-02",
  params: { days: 4, max: 3 },
}
const soft: SoftIssue = {
  rule: "S3",
  code: "protein_low",
  severity: "soft",
  date: "2026-11-02",
  params: {},
}
const weekHint: SoftIssue = {
  rule: "S4",
  code: "week_kcal_below_band",
  severity: "soft",
  params: { avg_kcal: 1700, target_kcal: 2000 },
}
const dishHint: SoftIssue = {
  rule: "S8",
  code: "dish_repeats_exceeded",
  severity: "soft",
  params: { food_id: 7, name: "Chili", meals: 4, max: 3 },
}
const unknownDiet: Issue = {
  rule: "H5",
  code: "diet_unknown",
  severity: "warning",
  date: "2026-11-02",
  slot_id: 3,
  params: {},
}

const edit = (o: Partial<EditIssues>): EditIssues => ({
  new: [],
  worsened: [],
  checked: true,
  ...o,
})

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("hardEditIssues", () => {
  it("takes the new and the worsened hard rules, each once", () => {
    expect(
      hardEditIssues(edit({ new: [cooks, diet], worsened: [cooks, floor] }))
    ).toEqual([cooks, diet, floor])
  })

  it("ignores soft hints and warnings", () => {
    expect(hardEditIssues(edit({ new: [soft, unknownDiet] }))).toEqual([])
    expect(hardEditIssues(edit({ new: [soft, cooks] }))).toEqual([cooks])
  })

  it("says nothing for an edit the server could not check, or none", () => {
    expect(hardEditIssues(edit({ new: [cooks], checked: false }))).toEqual([])
    expect(hardEditIssues(undefined)).toEqual([])
  })

  it("keeps each allergen and never item of one meal, so Keep accepts all", () => {
    const allergen = (code: string, ingredient: string): Issue => ({
      rule: "H5",
      code: "allergen",
      severity: "violation",
      date: "2026-11-03",
      slot_id: 3,
      plate_id: 9,
      params: { food_id: 4, allergen: code, ingredient, restriction: "x" },
    })
    const peanut = allergen("peanut", "Erdnussbutter")
    const dairy = allergen("dairy", "Sahne")
    expect(hardEditIssues(edit({ new: [peanut, dairy, peanut] }))).toEqual([
      peanut,
      dairy,
    ])
  })
})

describe("issueLine of the household's rules", () => {
  it("names the dish and the food rule, one line per rule", async () => {
    const fish: Issue = {
      rule: "H5",
      code: "food_rule",
      severity: "violation",
      date: "2026-11-06",
      slot_id: 3,
      params: {
        food_id: 4,
        name: "Ofenlachs",
        food_rule: "no fish (Fri)",
        food_rule_de: "kein Fisch (Fr)",
      },
    }
    const salmon = {
      ...fish,
      params: { ...fish.params, food_rule: 'no "Lachs" (every day)' },
    }
    expect(hardEditIssues(edit({ new: [fish, salmon, fish] }))).toEqual([
      fish,
      salmon,
    ])
    expect(issueLine(fish, i18n)).toBe(
      "Friday: Ofenlachs doesn't fit your food rule: no fish (Fri)."
    )
    await i18n.changeLanguage("de")
    expect(issueLine(fish, i18n)).toBe(
      "Freitag: Ofenlachs passt nicht zu deiner Essensregel: kein Fisch (Fr)."
    )
  })

  it("names the ingredient and the chip, in English and German", async () => {
    const peanut: Issue = {
      rule: "H5",
      code: "allergen",
      severity: "violation",
      date: "2026-11-03",
      slot_id: 3,
      params: {
        food_id: 4,
        name: "Satay",
        allergen: "peanut",
        ingredient: "Erdnussbutter",
        restriction: "peanuts",
      },
    }
    const never: Issue = {
      ...peanut,
      code: "never_food",
      params: { food_id: 4, name: "Tofu bowl", never: "Tofu" },
    }
    expect(issueLine(peanut, i18n)).toBe(
      "Tuesday: Contains Erdnussbutter; you listed peanuts under allergies."
    )
    expect(issueLine(never, i18n)).toBe(
      "Tuesday: Contains Tofu, which you never eat."
    )
    await i18n.changeLanguage("de")
    expect(issueLine(peanut, i18n)).toBe(
      "Dienstag: Enthält Erdnussbutter; du hast peanuts bei den Allergien angegeben."
    )
  })
})

describe("mergeEditIssues", () => {
  it("joins the calls of one action", () => {
    expect(
      mergeEditIssues([
        edit({ new: [cooks] }),
        edit({ worsened: [floor], checked: false }),
      ])
    ).toEqual({ new: [cooks], worsened: [floor], checked: true })
  })
})

describe("standingEditIssues", () => {
  // The plan after the action, for the week of 2026-11-02.
  const after = (
    issues: Issue[],
    hints: SoftIssue[] = []
  ): Pick<Plan, "window" | "issues" | "soft"> => ({
    window: { ...mockPlan.window, start: "2026-10-31", end: "2026-11-06" },
    issues,
    soft: hints,
  })

  it("drops a break a later call of the action closed", () => {
    // Call 1 adds the new dish (two cooking times), call 2 takes the old
    // one out: the day is fine again.
    const merged = edit({ new: [cooks, diet] })
    expect(standingEditIssues(merged, [after([diet])])).toEqual(
      edit({ new: [diet] })
    )
  })

  it("keeps a break that stays, as the plan has it now", () => {
    const now = { ...cooks, params: { count: 3, max: 1 } }
    expect(standingEditIssues(edit({ new: [cooks] }), [after([now])])).toEqual(
      edit({ new: [now] })
    )
  })

  it("keeps a worsened rule only while it is as bad as the call left it", () => {
    const worse = { ...cooks, params: { count: 3, max: 1 } }
    // A later call brought the day back to where it was before the action.
    expect(
      standingEditIssues(edit({ worsened: [worse] }), [after([cooks])])
    ).toEqual(edit({}))
    expect(
      standingEditIssues(edit({ worsened: [worse] }), [after([worse])])
    ).toEqual(edit({ worsened: [worse] }))
  })

  it("keeps what it cannot look up: another week", () => {
    const merged = edit({ new: [cooks, soft, weekHint] })
    expect(standingEditIssues(merged, [])).toEqual(merged)
  })

  it("drops a hint a later call of the action closed", () => {
    // Call 1 takes the old side off (the day falls under its range, the dish
    // count is unchanged), call 2 puts the new one on.
    const merged = edit({ new: [soft, weekHint, dishHint] })
    expect(standingEditIssues(merged, [after([], [dishHint])])).toEqual(
      edit({ new: [dishHint] })
    )
  })

  it("keeps a hint that stays, as the plan has it now", () => {
    const now = { ...soft, params: { protein_g: 120, target_g: 165 } }
    const other = { ...dishHint, params: { ...dishHint.params, food_id: 8 } }
    expect(
      standingEditIssues(edit({ new: [soft, dishHint] }), [
        after([], [now, other]),
      ])
    ).toEqual(edit({ new: [now] }))
  })

  it("keeps a worsened hint only while it is as bad as the call left it", () => {
    const before = { ...soft, params: { protein_g: 150, target_g: 165 } }
    expect(
      standingEditIssues(edit({ worsened: [soft] }), [after([], [before])])
    ).toEqual(edit({}))
    expect(
      standingEditIssues(edit({ worsened: [soft] }), [after([], [soft])])
    ).toEqual(edit({ worsened: [soft] }))
  })
})

describe("the notice's words", () => {
  it("names the day and the rule in the user's words", () => {
    expect(issueLine(cooks, i18n)).toBe(
      "Monday: 2 cooking occasions on this day; your limit is 1."
    )
  })

  it("names no day for a week count", () => {
    expect(issueLine(meat, i18n)).toBe(
      "Meat on 4 days this week; your limit is 3."
    )
  })

  it("speaks German", async () => {
    await i18n.changeLanguage("de")
    expect(issueLine(cooks, i18n)).toMatch(/^Montag: /)
  })

  it("has a line for a code without copy", () => {
    expect(issueLine({ ...diet, code: "not_a_code" }, i18n)).toBe(
      "Tuesday: Does not fit a planning rule."
    )
  })

  it("spells out three rules and counts the rest", () => {
    const text = editNoticeText([cooks, diet, floor, meat, cooks], i18n)
    expect(text.title).toMatch(/^Monday: 2 cooking occasions/)
    expect(text.more).toEqual([
      "Tuesday: This recipe doesn't fit your diet.",
      expect.stringMatching(/^Wednesday: This day is under the minimum/),
      "And 2 more rules.",
    ])
    expect(editNoticeText([cooks], i18n).more).toEqual([])
  })
})

describe("editEmphasis", () => {
  it("marks the meal an issue names", () => {
    const e = editEmphasis(buildBoard(mockPlan, i18n), [diet])
    expect([...e.cells]).toEqual(["2026-11-03|3"])
    expect(e.days.size).toBe(0)
  })

  it("marks the day's cooking meals for too many cooking times", () => {
    // Sunday's dinner cooks the chili.
    const e = editEmphasis(buildBoard(mockDraftPlan, i18n), [
      { ...cooks, date: "2026-11-01" },
    ])
    expect([...e.cells]).toEqual(["2026-11-01|3"])
    expect(e.days.size).toBe(0)
  })

  it("marks the day header for a day-wide issue without a cause, and for a day nothing cooks on", () => {
    const board = buildBoard(mockDraftPlan, i18n)
    expect([...editEmphasis(board, [floor]).days]).toEqual(["2026-11-04"])
    const e = editEmphasis(board, [{ ...cooks, date: "2026-11-05" }])
    expect([...e.days]).toEqual(["2026-11-05"])
    expect(e.cells.size).toBe(0)
  })

  it("marks nothing for a week count", () => {
    const e = editEmphasis(buildBoard(mockDraftPlan, i18n), [meat])
    expect(e.cells.size + e.days.size).toBe(0)
  })
})

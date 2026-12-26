import { beforeEach, describe, expect, it } from "vitest"

import type { EditIssues, Issue, SoftIssue } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockDraftPlan, mockPlan } from "@/test/fixtures"

import {
  editEmphasis,
  editNoticeText,
  hardEditIssues,
  issueLine,
  mergeEditIssues,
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
})

describe("mergeEditIssues", () => {
  it("joins the calls of one action and skips those without a check", () => {
    expect(
      mergeEditIssues([
        undefined,
        edit({ new: [cooks] }),
        edit({ worsened: [floor], checked: false }),
      ])
    ).toEqual({ new: [cooks], worsened: [floor], checked: true })
    expect(mergeEditIssues([undefined])).toBeUndefined()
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

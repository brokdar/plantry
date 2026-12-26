import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import {
  acceptIssue,
  unacceptIssue,
  type Issue,
  type SoftIssue,
  type VerdictFigure,
} from "@/lib/api/plan"

import i18n from "@/lib/i18n"
import { buildBoard, type BoardDay } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { DayHeader } from "./DayHeader"

vi.mock("@/lib/api/plan", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/plan")>()),
  acceptIssue: vi.fn(),
  unacceptIssue: vi.fn(),
}))
const toastMock = vi.hoisted(() => Object.assign(vi.fn(), { error: vi.fn() }))
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

/** A day of 2,000 kcal target as the server judged it: its energy `state`
 *  (in range unless said), protein in range. `kcalFig: null`: not judged. */
function dayWith(
  kcal: number,
  isToday = false,
  kcalFig: Partial<VerdictFigure> | null = {}
): BoardDay {
  const day = buildBoard(mockPlan, i18n).days.find((d) =>
    d.cells.some((c) => c.plate)
  )!
  const figures: VerdictFigure[] = [
    {
      quantity: "kcal",
      state: "ok",
      value: kcal,
      target: 2000,
      low: 1800,
      high: 2200,
      unit: "kcal",
      ...kcalFig,
    },
    {
      quantity: "protein",
      state: "ok",
      value: 120,
      target: 110,
      low: 99,
      unit: "g",
    },
  ]
  const open = figures.some((f) => f.state !== "ok" && !f.kept)
  return {
    ...day,
    isToday,
    nutrition: {
      ...day.nutrition!,
      target_kcal: 2000,
      macros: { kcal, protein: 120, carbs: 230, fat: 70 },
      verdict: kcalFig ? { state: open ? "off" : "fits", figures } : null,
    },
  }
}

function renderHeader(day: BoardDay) {
  render(<DayHeader day={day} slotNames={new Map()} />)
}

/** The header of an editable board: its broken rules can be kept. */
function renderEditable(day: BoardDay) {
  render(
    <DayHeader
      day={day}
      slotNames={new Map()}
      keepStart={mockPlan.window.start}
    />,
    { wrapper: createHookWrapper() }
  )
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
})

describe("DayHeader", () => {
  it("stays quiet on a day in range: no arrow, a neutral bar", () => {
    renderHeader(dayWith(2100))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "ok")
    expect(kcal).toHaveTextContent("2,100 / 2,000 kcal")
    expect(kcal.querySelector('[role="img"]')).toBeNull()
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|In range: 1,800–2,200 kcal fit this day\.$/
    )
  })

  it("marks a day the server found off with an amber arrow and says how far", () => {
    renderHeader(dayWith(1500, false, { state: "low" }))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "low")
    const arrow = kcal.querySelector('[role="img"]')
    expect(arrow).toHaveAccessibleName("too little")
    expect(arrow).toHaveClass("text-warning")
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|25 % below target\. In range means 1,800–2,200 kcal\.$/
    )
  })

  it("shows the server's verdict, never its own reading of the numbers", () => {
    // 1,500 of 2,000 kcal looks low: the server says the day is in range
    // (its range, not the header's, decides).
    const { unmount } = render(
      <DayHeader
        day={dayWith(1500, false, { low: 1400 })}
        slotNames={new Map()}
      />
    )
    expect(screen.getByTestId("day-kcal")).toHaveAttribute("data-fit", "ok")
    expect(
      screen.getByTestId("day-kcal").querySelector('[role="img"]')
    ).toBeNull()
    unmount()
    // And 2,000 of 2,000 looks fine where the server says it is too much.
    renderHeader(dayWith(2000, false, { state: "high", high: 1900 }))
    expect(
      screen.getByTestId("day-kcal").querySelector('[role="img"]')
    ).toHaveAccessibleName("too much")
  })

  it("calms the arrow of a day whose energy hint is kept", () => {
    renderHeader(dayWith(1500, false, { state: "low", kept: true }))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "low")
    expect(kcal).toHaveAttribute("data-calm", "kept")
    const arrow = kcal.querySelector('[role="img"]')
    expect(arrow).toHaveAccessibleName("too little, kept on purpose")
    expect(arrow).toHaveClass("text-ink-muted")
    expect(arrow).not.toHaveClass("text-warning")
    expect(kcal.getAttribute("data-tip")).toMatch(/\|Kept on purpose$/)
    // The bar is neutral again.
    expect(screen.getByTestId("day-header").querySelector("i")).not.toHaveClass(
      "bg-warning"
    )
  })

  it("names the minimum on a day under it, also once the user kept it", () => {
    const floor = (accepted: boolean): Issue => ({
      rule: "H9",
      code: "kcal_below_floor",
      severity: "violation",
      date: "",
      params: { kcal: 1300, floor_kcal: 1500 },
      accepted,
    })
    const under = (kept: boolean) => {
      const day = dayWith(1300, false, {
        state: "low",
        hard: true,
        code: "kcal_below_floor",
        kept,
      })
      return { ...day, issues: [{ ...floor(kept), date: day.date }] }
    }
    const { unmount } = render(
      <DayHeader day={under(false)} slotNames={new Map()} />
    )
    let kcal = screen.getByTestId("day-kcal")
    expect(kcal.querySelector('[role="img"]')).toHaveAccessibleName(
      "under the minimum"
    )
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|35 % below target\. In range means 1,800–2,200 kcal\.\|Under the minimum Plantry plans: at least 1,500 kcal are needed\.$/
    )
    unmount()

    renderHeader(under(true))
    kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-calm", "kept")
    expect(kcal.querySelector('[role="img"]')).toHaveAccessibleName(
      "under the minimum, kept on purpose"
    )
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|Under the minimum Plantry plans: at least 1,500 kcal are needed\.\|Kept on purpose$/
    )
    // The day's mark says the same: kept, and under the minimum.
    expect(screen.getByTestId("day-kept")).toHaveAttribute(
      "data-tip",
      expect.stringMatching(/^Kept on purpose\|This day is under the minimum/)
    )
  })

  it("passes no verdict on a day the server did not judge", () => {
    renderHeader(dayWith(900, false, null))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "unjudged")
    expect(kcal).toHaveTextContent("900 / 2,000 kcal")
    expect(kcal.querySelector('[role="img"]')).toBeNull()
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|Not judged yet: a meal is still open or a food has no nutrition data\.$/
    )
  })

  it("says protein as judged and leaves carbs and fat to the week", () => {
    renderHeader(dayWith(2000))
    expect(screen.getByText("P 120 · C 230 · F 70")).toHaveAttribute(
      "data-tip",
      expect.stringMatching(
        /\|P = protein 120 of 110 g, fits\|C = carbs 230 g\|F = fat 70 g\|Carbs and fat are judged over the week, not per day\.$/
      )
    )
  })

  it("stays without a warning mark on a day that breaks no rule", () => {
    renderHeader(dayWith(2000))
    expect(screen.queryByTestId("day-warning")).not.toBeInTheDocument()
  })

  it("marks a day that breaks a rule as a whole and says which", () => {
    const day = dayWith(2000)
    renderHeader({
      ...day,
      issues: [
        {
          rule: "H2",
          code: "too_many_cook_occasions",
          severity: "violation",
          date: day.date,
          params: { count: 2, max: 1 },
        },
      ],
    })
    const mark = screen.getByTestId("day-warning")
    expect(mark).toHaveAccessibleName(
      `${day.weekday}: 2 cooking occasions on this day; your limit is 1.`
    )
    expect(mark).toHaveAttribute(
      "data-tip",
      "Please check|2 cooking occasions on this day; your limit is 1."
    )
  })

  it("opens the explanation from the keyboard", async () => {
    const day = dayWith(2000)
    renderHeader({
      ...day,
      issues: [
        {
          rule: "H9",
          code: "kcal_below_floor",
          severity: "violation",
          date: day.date,
          params: { kcal: 900, floor_kcal: 1500 },
        },
      ],
    })
    screen.getByTestId("day-warning").focus()
    await userEvent.keyboard("{Enter}")
    expect(await screen.findByTestId("day-warning-popover")).toHaveTextContent(
      "at least 1500 kcal are needed"
    )
  })

  it("says Today in the accent colour for today", () => {
    renderHeader(dayWith(2000, true))
    expect(screen.getByText("Today")).toBeInTheDocument()
    expect(screen.getByTestId("day-header")).toHaveAttribute("data-today")
  })

  describe("a broken rule the user may keep", () => {
    const cooks = (date: string, accepted: boolean): Issue => ({
      rule: "H2",
      code: "too_many_cook_occasions",
      severity: "violation",
      date,
      params: { count: 2, max: 1 },
      accepted,
    })

    it("a kept rule is a grey mark that says so and explains it", () => {
      const day = dayWith(2000)
      renderEditable({ ...day, issues: [cooks(day.date, true)] })
      expect(screen.queryByTestId("day-warning")).not.toBeInTheDocument()
      const mark = screen.getByTestId("day-kept")
      expect(mark).toHaveClass("text-ink-muted")
      expect(mark).not.toHaveClass("text-warning")
      expect(mark).toHaveAccessibleName(
        `${day.weekday}: 2 cooking occasions on this day; your limit is 1. Kept on purpose.`
      )
      expect(mark).toHaveAttribute(
        "data-tip",
        "Kept on purpose|2 cooking occasions on this day; your limit is 1.|It no longer counts as needing attention."
      )
    })

    it("an open rule beside a kept one keeps the warning mark", () => {
      const day = dayWith(2000)
      renderEditable({
        ...day,
        issues: [
          cooks(day.date, true),
          {
            rule: "H9",
            code: "kcal_below_floor",
            severity: "violation",
            date: day.date,
            params: { kcal: 900, floor_kcal: 1500 },
            accepted: false,
          },
        ],
      })
      expect(screen.getByTestId("day-warning")).toHaveAttribute(
        "data-tip",
        expect.stringMatching(
          /^Please check\|.*limit is 1\. Kept on purpose\.\|/
        )
      )
    })

    it("Keep it accepts an open rule from the keyboard", async () => {
      vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
      const day = dayWith(2000)
      const issue = cooks(day.date, false)
      renderEditable({ ...day, issues: [issue] })
      screen.getByTestId("day-warning").focus()
      await userEvent.keyboard("{Enter}")
      const keep = await screen.findByRole("button", { name: "Keep it" })
      expect(keep).toHaveAccessibleDescription(
        "2 cooking occasions on this day; your limit is 1."
      )
      keep.focus()
      await userEvent.keyboard("{Enter}")
      await waitFor(() =>
        expect(acceptIssue).toHaveBeenCalledWith(
          mockPlan.window.start,
          issue,
          expect.any(String)
        )
      )
    })

    it("Don't keep takes a kept rule back", async () => {
      vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
      const day = dayWith(2000)
      const issue = cooks(day.date, true)
      renderEditable({ ...day, issues: [issue] })
      // A mouse opens the popover too: it holds the action.
      await userEvent.click(screen.getByTestId("day-kept"))
      const popover = await screen.findByTestId("day-warning-popover")
      expect(popover).toHaveTextContent("Kept on purpose")
      await userEvent.click(screen.getByRole("button", { name: "Don't keep" }))
      await waitFor(() =>
        expect(unacceptIssue).toHaveBeenCalledWith(mockPlan.window.start, issue)
      )
      expect(acceptIssue).not.toHaveBeenCalled()
    })

    it("says so when keeping fails", async () => {
      vi.mocked(acceptIssue).mockRejectedValue(new Error("offline"))
      const day = dayWith(2000)
      renderEditable({ ...day, issues: [cooks(day.date, false)] })
      await userEvent.click(screen.getByTestId("day-warning"))
      await userEvent.click(
        await screen.findByRole("button", { name: "Keep it" })
      )
      await waitFor(() =>
        expect(toastMock.error).toHaveBeenCalledWith(
          "Couldn't keep it. The problem is still open."
        )
      )
    })

    it("offers nothing on a read-only board", async () => {
      const day = dayWith(2000)
      renderHeader({ ...day, issues: [cooks(day.date, false)] })
      screen.getByTestId("day-warning").focus()
      await userEvent.keyboard("{Enter}")
      await screen.findByTestId("day-warning-popover")
      expect(
        screen.queryByRole("button", { name: "Keep it" })
      ).not.toBeInTheDocument()
    })
  })
})

describe("DayHeader: the day's hints", () => {
  const protein = (date: string, accepted: boolean): SoftIssue => ({
    rule: "S3",
    code: "protein_below_target",
    severity: "soft",
    date,
    params: { protein_g: 92.4, target_g: 165 },
    accepted,
  })
  const kcal = (date: string): SoftIssue => ({
    rule: "S2",
    code: "kcal_above_band",
    severity: "soft",
    date,
    params: { kcal: 2300, band_low_kcal: 1800, band_high_kcal: 2100 },
    accepted: false,
  })

  it("one grey mark for all of them, lower than a warning, with the hints as its name", () => {
    const day = dayWith(2000)
    renderEditable({
      ...day,
      hints: [kcal(day.date), protein(day.date, false)],
    })
    expect(screen.queryByTestId("day-warning")).not.toBeInTheDocument()
    const mark = screen.getByTestId("day-hint")
    expect(mark).toHaveClass("text-ink-muted")
    expect(mark).toHaveAccessibleName(
      `2 hints ${day.weekday}: 2,300 kcal, above the 1,800–2,100 kcal range. ${day.weekday}: 92.4 g protein, target 165 g.`
    )
    expect(mark).toHaveAttribute(
      "data-tip",
      "2 hints|2,300 kcal, above the 1,800–2,100 kcal range.|92.4 g protein, target 165 g."
    )
  })

  it("its popover keeps a hint", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    const day = dayWith(2000)
    const hint = protein(day.date, false)
    renderEditable({ ...day, hints: [hint] })
    await userEvent.click(screen.getByTestId("day-hint"))
    const popover = await screen.findByTestId("day-hint-popover")
    expect(popover).toHaveTextContent("92.4 g protein, target 165 g.")
    await userEvent.click(screen.getByRole("button", { name: "Keep it" }))
    await waitFor(() =>
      expect(acceptIssue).toHaveBeenCalledWith(
        mockPlan.window.start,
        hint,
        expect.any(String)
      )
    )
  })

  it("an open hint's popover also takes a kept one back", async () => {
    vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
    const day = dayWith(2000)
    const kept = protein(day.date, true)
    renderEditable({ ...day, hints: [kcal(day.date), kept] })
    expect(screen.getByTestId("day-hint")).toHaveAccessibleName(/^Hint /)
    await userEvent.click(screen.getByTestId("day-hint"))
    await userEvent.click(
      await screen.findByRole("button", { name: "Don't keep" })
    )
    await waitFor(() =>
      expect(unacceptIssue).toHaveBeenCalledWith(mockPlan.window.start, kept)
    )
  })

  it("is gone once every hint of the day is kept", () => {
    const day = dayWith(2000)
    renderEditable({ ...day, hints: [protein(day.date, true)] })
    expect(screen.queryByTestId("day-hint")).not.toBeInTheDocument()
  })

  it("a past week explains the hint by tooltip and offers nothing", async () => {
    const day = dayWith(2000)
    renderHeader({ ...day, hints: [protein(day.date, false)] })
    const mark = screen.getByTestId("day-hint")
    expect(mark).toHaveAttribute(
      "data-tip",
      "Hint|92.4 g protein, target 165 g."
    )
    vi.stubGlobal("matchMedia", () => ({ matches: false }))
    await userEvent.click(mark)
    vi.unstubAllGlobals()
    expect(screen.queryByTestId("day-hint-popover")).not.toBeInTheDocument()
  })
})

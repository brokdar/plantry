import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import {
  acceptIssue,
  unacceptIssue,
  type Plan,
  type PlannerNote,
  type SoftIssue,
  type VerdictFigure,
  type WeekVerdict,
} from "@/lib/api/plan"
import type { Session } from "@/lib/api/sessions"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockPlan, mockSession } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { WeekSummary } from "./WeekSummary"

vi.mock("@/lib/api/plan", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/plan")>()),
  acceptIssue: vi.fn(),
  unacceptIssue: vi.fn(),
}))

const kcalFig: VerdictFigure = {
  quantity: "kcal",
  state: "ok",
  value: 2200,
  target: 2200,
  low: 2090,
  high: 2310,
  unit: "kcal",
}
const proteinFig: VerdictFigure = {
  quantity: "protein",
  state: "ok",
  value: 180,
  target: 175,
  low: 175,
  unit: "g",
}
const carbsFig: VerdictFigure = {
  quantity: "carbs",
  state: "ok",
  value: 48,
  low: 45,
  high: 55,
  unit: "pct",
}

/** A week the server judged: seven days, every figure in range unless the
 *  test says otherwise. */
function verdictOf(v: Partial<WeekVerdict> = {}): WeekVerdict {
  return {
    state: "fits",
    figures: [kcalFig, proteinFig, carbsFig],
    days: 7,
    unjudged_days: 0,
    kcal_days_off: 0,
    protein_days_low: 0,
    kept: 0,
    breaks: 0,
    breaks_kept: 0,
    ...v,
  }
}

/** The fixture as the server judged it. */
function planWith(v: Partial<WeekVerdict> = {}): Plan {
  return { ...mockPlan, verdict: verdictOf(v) }
}

const sentence = () => screen.getByTestId("week-verdict")
const arrow = (quantity: string) =>
  screen.getByTestId(`week-fig-${quantity}`).querySelector('[role="img"]')

function renderSummary(plan: Plan, onAsk?: (text: string) => void) {
  const onMark = vi.fn()
  render(
    <WeekSummary
      plan={plan}
      board={buildBoard(plan, i18n)}
      freezing={false}
      onMark={onMark}
      onAsk={onAsk}
    />
  )
  return onMark
}

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("WeekSummary", () => {
  it("says the week fits and shows no arrows when it does", () => {
    renderSummary(planWith(), vi.fn())
    expect(sentence()).toHaveTextContent(/^The week fits your targets\.$/)
    const kcal = screen.getByTestId("week-fig-kcal")
    expect(kcal).toHaveAttribute("data-fit", "ok")
    expect(kcal).toHaveTextContent("Calories 2,200 / 2,200 kcal")
    expect(kcal.getAttribute("data-tip")).toBe(
      "Calories: avg 2,200 kcal per day|Your goal: 2,200 kcal per day over the meals you eat at home. 2,090–2,310 kcal on average fit.|Fits."
    )
    expect(screen.getByTestId("week-fig-carbs")).toHaveTextContent(
      "Carbs 48 / 45–55 %"
    )
    for (const q of ["kcal", "protein", "carbs"]) expect(arrow(q)).toBeNull()
    expect(screen.queryByTestId("week-hint-protein")).toBeNull()
  })

  it("shows what the server judged, never its own reading of the numbers", () => {
    // 4 % over looks fine and 20 of 175 g far off: the verdict says the
    // opposite (a goal to lose weight caps the week at 103 %), and the
    // verdict is what shows.
    renderSummary(
      planWith({
        state: "off",
        figures: [
          {
            ...kcalFig,
            state: "high",
            value: 2290,
            high: 2266,
            code: "week_kcal_above_band",
          },
          { ...proteinFig, value: 20 },
        ],
      })
    )
    expect(screen.getByTestId("week-fig-kcal")).toHaveAttribute(
      "data-fit",
      "high"
    )
    expect(arrow("kcal")).toHaveAccessibleName("too much")
    expect(arrow("kcal")).toHaveClass("text-warning")
    expect(screen.getByTestId("week-fig-protein")).toHaveAttribute(
      "data-fit",
      "ok"
    )
    expect(arrow("protein")).toBeNull()
    expect(sentence()).toHaveTextContent(
      /^Over the week the calories are above your goal: 2,290 of 2,200 kcal a day\.$/
    )
  })

  it("counts the days the server found off", () => {
    renderSummary(
      planWith({ state: "off", kcal_days_off: 1, protein_days_low: 3 })
    )
    expect(sentence()).toHaveTextContent(
      /^On 1 day the calories do not fit\. Protein is too low on 3 of 7 days\.$/
    )
  })

  it("says a near miss calmly, with its numbers", () => {
    renderSummary(
      planWith({
        state: "near",
        figures: [
          kcalFig,
          {
            ...proteinFig,
            state: "low",
            value: 174.4,
            near: true,
            code: "week_protein_below_target",
          },
        ],
      }),
      vi.fn()
    )
    expect(sentence()).toHaveTextContent(
      /^The week nearly fits your targets\. Protein is just under your goal: 174 of 175 g a day\.$/
    )
    const fig = screen.getByTestId("week-fig-protein")
    expect(fig).toHaveAttribute("data-fit", "low")
    expect(fig).toHaveAttribute("data-calm", "near")
    expect(arrow("protein")).toHaveAccessibleName("just under your goal")
    expect(arrow("protein")).toHaveClass("text-ink-muted")
    expect(arrow("protein")).not.toHaveClass("text-warning")
    // A near miss does not send the user to the assistant.
    expect(screen.queryByTestId("week-hint-protein")).toBeNull()
  })

  it("calms a kept figure and leaves it out of the sentence", () => {
    renderSummary(
      planWith({
        state: "fits",
        kept: 2,
        figures: [
          {
            ...kcalFig,
            state: "low",
            value: 1900,
            kept: true,
            code: "week_kcal_below_band",
          },
          proteinFig,
        ],
      })
    )
    expect(sentence()).toHaveTextContent(
      /^2 deviations kept on purpose\. Nothing else is off\.$/
    )
    const fig = screen.getByTestId("week-fig-kcal")
    expect(fig).toHaveAttribute("data-calm", "kept")
    expect(arrow("kcal")).toHaveAccessibleName("too little, kept on purpose")
    expect(arrow("kcal")).toHaveClass("text-ink-muted")
    expect(fig.getAttribute("data-tip")).toMatch(
      /\|Too little, kept on purpose\.$/
    )
  })

  it("names low protein and offers to raise it through the assistant", async () => {
    const user = userEvent.setup()
    const onAsk = vi.fn()
    renderSummary(
      planWith({
        state: "off",
        protein_days_low: 4,
        figures: [
          kcalFig,
          { ...proteinFig, state: "low", value: 150 },
          { ...carbsFig, state: "high", value: 58 },
        ],
      }),
      onAsk
    )
    expect(sentence()).toHaveTextContent(
      /^Calories fit\. Protein is too low over the week: 150 of 175 g a day\. Carbs are 58 % of the week's energy, above your range of 45–55 %\.$/
    )
    expect(screen.getByTestId("week-fig-protein")).toHaveAttribute(
      "data-fit",
      "low"
    )
    await user.click(screen.getByTestId("week-hint-protein"))
    expect(onAsk).toHaveBeenCalledWith(
      "Please plan more protein this week without raising the calories."
    )
  })

  it("hides the assistant hint when the assistant is off", () => {
    renderSummary(planWith({ state: "off", protein_days_low: 4 }))
    expect(screen.queryByTestId("week-hint-protein")).toBeNull()
  })

  it("judges nothing without a target or before a day is fully planned", () => {
    const { unmount } = render(
      <WeekSummary
        plan={{ ...mockPlan, verdict: null }}
        board={buildBoard(mockPlan, i18n)}
        freezing={false}
        onMark={vi.fn()}
      />
    )
    expect(sentence()).toHaveTextContent(
      "Set a target in Settings to see here whether the week fits."
    )
    expect(screen.queryByTestId("week-fig-kcal")).toBeNull()
    unmount()
    renderSummary(planWith({ days: 0, figures: [] }))
    expect(sentence()).toHaveTextContent(
      "No day is fully planned yet, so the week is not judged."
    )
  })

  it("marks the cook days of the week while a hint is pressed", async () => {
    const user = userEvent.setup()
    const onMark = renderSummary(planWith())
    const hint = screen.getByTestId("week-hint-cook")
    expect(hint).toHaveTextContent("Cook 1×")
    await user.click(hint)
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
    expect(hint).toHaveAttribute("aria-pressed", "true")
    await user.click(hint)
    expect(onMark).toHaveBeenLastCalledWith(null)
  })

  it("counts no meal made without heat as a cooking time", () => {
    const plan = planWith()
    renderSummary({
      ...plan,
      sessions: plan.sessions.map((s) => ({ ...s, no_heat: true })),
    })
    expect(screen.queryByTestId("week-hint-cook")).toBeNull()
  })

  it("drops a pinned mark when its hint is gone, and does not bring it back", async () => {
    const user = userEvent.setup()
    const onMark = vi.fn()
    const view = (plan: Plan) => (
      <WeekSummary
        plan={plan}
        board={buildBoard(plan, i18n)}
        freezing={false}
        onMark={onMark}
      />
    )
    const withCook = planWith()
    const { rerender } = render(view(withCook))
    await user.click(screen.getByTestId("week-hint-cook"))
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])

    // The week has no cook day any more: the hint and its mark go.
    const noCook = {
      ...withCook,
      sessions: [],
      cells: withCook.cells.map((c) => ({ ...c, plate: null })),
    }
    rerender(view(noCook))
    expect(screen.queryByTestId("week-hint-cook")).toBeNull()
    expect(onMark).toHaveBeenLastCalledWith(null)

    // When a cook day comes back, its hint is not pressed again.
    rerender(view(withCook))
    expect(screen.getByTestId("week-hint-cook")).toHaveAttribute(
      "aria-pressed",
      "false"
    )
    expect(onMark).toHaveBeenLastCalledWith(null)
  })
})

describe("WeekSummary: portions that spoil", () => {
  // The Chili of the fixture: cooked Sunday 1 November, good to Wednesday 4,
  // in the week from Saturday 31 October to Friday 6 November.
  const withBatch = (over: Partial<Session>, today?: string): Plan => {
    const plan = planWith()
    return {
      ...plan,
      window: { ...plan.window, today: today ?? plan.window.today },
      sessions: [{ ...mockSession, ...over }],
    }
  }
  const chip = () => screen.queryByTestId("week-hint-spoil")

  it("shows nothing for leftovers that are all eaten, on their last day too", () => {
    renderSummary(withBatch({ use_by: "2026-11-02" }))
    expect(chip()).toBeNull()
  })

  it("counts the spare portions and marks the meal they are cooked with", async () => {
    const user = userEvent.setup()
    const onMark = renderSummary(
      withBatch({ portions: 8, surplus: 2, spare_unfrozen: 2 })
    )
    expect(chip()).toHaveTextContent("2 portions will spoil")
    await user.click(chip()!)
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
  })

  it("leaves frozen portions out", () => {
    renderSummary(
      withBatch({
        portions: 9,
        frozen_portions: 2,
        surplus: 3,
        spare_unfrozen: 1,
      })
    )
    expect(chip()).toHaveTextContent("1 portion will spoil")
  })

  it("shows nothing when every spare portion is frozen", () => {
    renderSummary(withBatch({ portions: 8, frozen_portions: 2, surplus: 2 }))
    expect(chip()).toBeNull()
  })

  it.each([
    ["on the week's last day", "2026-11-06", true],
    ["on the first day of the next week", "2026-11-07", false],
  ])("a batch good to the end %s: shown %s", (_, use_by, shown) => {
    renderSummary(withBatch({ use_by, surplus: 2, spare_unfrozen: 2 }))
    expect(chip() !== null).toBe(shown)
  })

  it.each([
    ["on its last day", "2026-11-04", true],
    ["the day after, when nobody can save them", "2026-11-05", false],
    ["in a past week", "2026-11-20", false],
  ])("%s", (_, today, shown) => {
    renderSummary(withBatch({ surplus: 2, spare_unfrozen: 2 }, today))
    expect(chip() !== null).toBe(shown)
  })

  it("marks the meals a batch of the week before feeds here", async () => {
    const user = userEvent.setup()
    const onMark = renderSummary(
      withBatch({
        cook_date: "2026-10-30",
        use_by: "2026-11-02",
        links: mockSession.links.map((l) =>
          l.kind === "fresh" ? { ...l, plate_id: 99, date: "2026-10-30" } : l
        ),
        surplus: 1,
        spare_unfrozen: 1,
      })
    )
    await user.click(chip()!)
    expect(onMark.mock.lastCall![0]).toEqual(
      expect.arrayContaining(["2026-11-02|2", "2026-11-02|3"])
    )
  })

  it("marks the cook meal of a routine's batch, not every meal it feeds", async () => {
    const user = userEvent.setup()
    const onMark = renderSummary(
      withBatch({ routine: true, surplus: 2, spare_unfrozen: 2 })
    )
    await user.click(chip()!)
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
  })

  it("marks where a batch was cooked that feeds no meal any more", async () => {
    const user = userEvent.setup()
    const plan = withBatch({ id: 99, links: [], surplus: 4, spare_unfrozen: 4 })
    const onMark = renderSummary(plan)
    await user.click(chip()!)
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
  })

  it("names freezing only where the household freezes and a dish can be frozen", () => {
    const view = (freezing: boolean, freezable = true) => {
      const plan = withBatch({ surplus: 2, spare_unfrozen: 2, freezable })
      return (
        <WeekSummary
          plan={plan}
          board={buildBoard(plan, i18n)}
          freezing={freezing}
          onMark={vi.fn()}
        />
      )
    }
    const { rerender } = render(view(true))
    expect(chip()!.dataset.tip).toContain("freeze them")
    rerender(view(false))
    expect(chip()!.dataset.tip).not.toContain("freeze")
    rerender(view(true, false))
    expect(chip()!.dataset.tip).not.toContain("freeze")
  })

  it("speaks German", async () => {
    await i18n.changeLanguage("de")
    renderSummary(withBatch({ surplus: 2, spare_unfrozen: 2 }))
    expect(chip()).toHaveTextContent("2 Portionen verderben")
  })
})

describe("WeekSummary: the week's hints", () => {
  const meat: SoftIssue = {
    rule: "S7",
    code: "week_meat_above_dge",
    severity: "soft",
    params: { days: 7, meat_g: 466, max_g: 300 },
    accepted: false,
  }
  const carbs: SoftIssue = {
    rule: "S5",
    code: "week_carbs_out_of_range",
    severity: "soft",
    params: { days: 7, pct: 47, range_low_pct: 35, range_high_pct: 45 },
    accepted: false,
  }
  const protein: SoftIssue = {
    rule: "S3",
    code: "protein_below_target",
    severity: "soft",
    date: "2026-11-02",
    params: { protein_g: 92.4, target_g: 165 },
    accepted: true,
  }

  function renderHints(soft: SoftIssue[]) {
    const plan = { ...planWith(), soft }
    render(
      <WeekSummary
        plan={plan}
        board={buildBoard(plan, i18n)}
        freezing={false}
        onMark={vi.fn()}
      />,
      { wrapper: createHookWrapper() }
    )
  }

  it("shows nothing without hints", () => {
    renderHints([])
    expect(screen.queryByTestId("soft-hints")).toBeNull()
  })

  it("folds them behind one quiet line, most important first", async () => {
    const user = userEvent.setup()
    renderHints([meat, carbs, protein])
    // The verdict is about the targets; hints do not change it.
    expect(screen.getByTestId("week-verdict")).toHaveTextContent(
      "The week fits your targets."
    )
    const toggle = screen.getByTestId("soft-hints")
    expect(toggle).toHaveTextContent("2 hints for the week, 1 kept hint")
    expect(toggle).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByTestId("soft-hint-list")).toBeNull()

    await user.click(toggle)
    expect(toggle).toHaveAttribute("aria-expanded", "true")
    const rows = within(
      screen.getByRole("region", { name: "Hints for the week" })
    ).getAllByTestId("hint")
    expect(rows.map((r) => r.textContent)).toEqual([
      "Carbohydrates are 47 % of the week's energy, above your range of 35–45 %.Keep it",
      "Meat: 466 g this week, over the 300 g DGE limit.Keep it",
      // A kept hint of a day says where it belongs.
      "Mon 2: 92.4 g protein, target 165 g.Kept on purposeDon't keep",
    ])
  })

  it("keeps a hint and takes a kept one back", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
    const user = userEvent.setup()
    renderHints([meat, protein])
    await user.click(screen.getByTestId("soft-hints"))
    await user.click(screen.getByRole("button", { name: "Keep it" }))
    await waitFor(() =>
      expect(acceptIssue).toHaveBeenCalledWith(
        mockPlan.window.start,
        meat,
        expect.any(String)
      )
    )
    await user.click(screen.getByRole("button", { name: "Don't keep" }))
    await waitFor(() =>
      expect(unacceptIssue).toHaveBeenCalledWith(mockPlan.window.start, protein)
    )
  })

  it("says so when only kept hints are left", () => {
    renderHints([{ ...meat, accepted: true }])
    expect(screen.getByTestId("soft-hints")).toHaveTextContent(/^1 kept hint$/)
  })
})

describe("WeekSummary: the planner's note", () => {
  const note: PlannerNote = {
    run_id: 7,
    planned_at: "2026-10-30T12:00:00Z",
    wish_lines: 2,
    lines: [
      "Read from your wish: no meat (Fri).",
      'Not used from your wish: "<b>candles</b>".',
      "Light days (less food than planned for): Mon about 1700 kcal.",
    ],
  }
  const summary = (planner_note: PlannerNote | null, followed?: number) => {
    const plan = { ...planWith(), planner_note }
    return (
      <WeekSummary
        plan={plan}
        board={buildBoard(plan, i18n)}
        followed={followed}
        freezing={false}
        onMark={vi.fn()}
      />
    )
  }
  const button = () => screen.getByRole("button", { name: /Note from|Notiz/ })

  it("has no button in a week without one", () => {
    render(summary(null))
    expect(screen.queryByTestId("week-note")).toBeNull()
  })

  it("is folded, and opens to the day and the lines as plain text", async () => {
    const user = userEvent.setup()
    render(summary(note))
    expect(button()).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByText(note.lines[0])).toBeNull()

    button().focus()
    await user.keyboard("{Enter}")
    const region = screen.getByRole("region", { name: "Note from planning" })
    expect(region).toHaveTextContent("Planned on October 30")
    const rows = within(region).getAllByRole("listitem")
    expect(rows.map((r) => r.textContent)).toEqual(note.lines)

    await user.click(button())
    expect(region).not.toBeInTheDocument()
  })

  it("is open after the run the board was opened with, if it had a wish", async () => {
    const user = userEvent.setup()
    const { unmount } = render(summary(note, 7))
    expect(button()).toHaveAttribute("aria-expanded", "true")
    await user.click(button())
    expect(button()).toHaveAttribute("aria-expanded", "false")
    unmount()

    render(summary({ ...note, wish_lines: 0 }, 7))
    expect(button()).toHaveAttribute("aria-expanded", "false")
  })

  it("opens when a run with a wish finishes on the board, not when it is undone", () => {
    const { rerender } = render(summary(note))
    rerender(summary({ ...note, run_id: 9 }))
    expect(button()).toHaveAttribute("aria-expanded", "true")
    rerender(summary(note))
    expect(button()).toHaveAttribute("aria-expanded", "false")
    rerender(summary({ ...note, run_id: 10, wish_lines: 0 }))
    expect(button()).toHaveAttribute("aria-expanded", "false")
  })

  it("stays folded when the week is cleared and that is undone", async () => {
    const user = userEvent.setup()
    const { rerender } = render(summary(note, 7))
    await user.click(button())
    rerender(summary(null, 7))
    expect(screen.queryByTestId("week-note")).toBeNull()
    rerender(summary(note, 7))
    expect(button()).toHaveAttribute("aria-expanded", "false")
    rerender(summary({ ...note, run_id: 9 }, 7))
    expect(button()).toHaveAttribute("aria-expanded", "true")
  })

  it("shows the lines about the wish when it opens by itself, the rest on request", async () => {
    const user = userEvent.setup()
    const lines = ["1", "2", "3", "4", "5", "6", "7"]
    render(summary({ ...note, lines, wish_lines: 5 }, 7))
    const region = screen.getByRole("region", { name: "Note from planning" })
    const rows = () =>
      within(region)
        .getAllByRole("listitem")
        .map((r) => r.textContent)
    expect(rows()).toEqual(["1", "2", "3", "4", "5"])
    await user.click(within(region).getByRole("button", { name: "+2 more" }))
    expect(rows()).toEqual(lines)
    expect(within(region).queryByRole("button")).toBeNull()
    expect(region).toHaveFocus()
  })

  it("speaks German", async () => {
    await i18n.changeLanguage("de")
    render(summary(note, 7))
    expect(button()).toHaveTextContent("Notiz zur Planung")
    expect(
      screen.getByRole("region", { name: "Notiz zur Planung" })
    ).toHaveTextContent("Geplant am 30. Oktober")
  })
})

import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import {
  acceptIssue,
  unacceptIssue,
  type Plan,
  type SoftIssue,
} from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { WeekSummary } from "./WeekSummary"

vi.mock("@/lib/api/plan", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/plan")>()),
  acceptIssue: vi.fn(),
  unacceptIssue: vi.fn(),
}))

/** The fixture with every planned day at the given kcal and protein. */
function planWith(kcal: number, protein: number): Plan {
  return {
    ...mockPlan,
    days: mockPlan.days.map((d) => ({
      ...d,
      target_kcal: 2200,
      macros: { kcal, protein, carbs: 250, fat: 70 },
    })),
  }
}

function renderSummary(plan: Plan, onAsk?: (text: string) => void) {
  const onMark = vi.fn()
  render(
    <WeekSummary
      plan={plan}
      board={buildBoard(plan, i18n)}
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
    renderSummary(planWith(2200, 140))
    expect(screen.getByTestId("week-verdict")).toHaveTextContent(
      "The week fits your targets."
    )
    expect(screen.getByTestId("week-fig-kcal")).toHaveAttribute(
      "data-fit",
      "ok"
    )
    expect(screen.queryByTestId("week-hint-protein")).toBeNull()
  })

  it("names low protein and offers to raise it through the assistant", async () => {
    const user = userEvent.setup()
    const onAsk = vi.fn()
    renderSummary(planWith(2200, 60), onAsk)
    expect(screen.getByTestId("week-verdict")).toHaveTextContent(
      /^Calories fit\. Protein is too low on \d+ of \d+ days\.$/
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
    renderSummary(planWith(2200, 60))
    expect(screen.queryByTestId("week-hint-protein")).toBeNull()
  })

  it("marks the cook days of the week while a hint is pressed", async () => {
    const user = userEvent.setup()
    const onMark = renderSummary(planWith(2200, 140))
    const hint = screen.getByTestId("week-hint-cook")
    expect(hint).toHaveTextContent("Cook 1×")
    await user.click(hint)
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
    expect(hint).toHaveAttribute("aria-pressed", "true")
    await user.click(hint)
    expect(onMark).toHaveBeenLastCalledWith(null)
  })

  it("drops a pinned mark when its hint is gone, and does not bring it back", async () => {
    const user = userEvent.setup()
    const onMark = vi.fn()
    const view = (plan: Plan) => (
      <WeekSummary plan={plan} board={buildBoard(plan, i18n)} onMark={onMark} />
    )
    const withCook = planWith(2200, 140)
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
    const plan = { ...planWith(2200, 140), soft }
    render(
      <WeekSummary
        plan={plan}
        board={buildBoard(plan, i18n)}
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

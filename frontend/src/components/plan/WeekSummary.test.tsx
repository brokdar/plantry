import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { Plan } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"

import { WeekSummary } from "./WeekSummary"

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

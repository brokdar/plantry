import { screen } from "@testing-library/react"
import { beforeEach, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

import { PlanSheet } from "./PlanSheet"

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

// The refetch can bring the new plate before the create's onDone runs. The
// sheet of the empty cell is gone then, and its onDone with it.
it("shows the meal, not the picker, once the picked dish is in the cell", async () => {
  const cell = mockPlan.cells.find((c) => c.plate)!
  renderWithRouter(
    <PlanSheet
      plan={mockPlan}
      board={buildBoard(mockPlan, i18n)}
      state={{
        key: `${cell.date}|${cell.slot_id}`,
        picker: { kind: "create", date: cell.date, slotId: cell.slot_id },
      }}
      running={false}
      onChange={vi.fn()}
      onClosed={vi.fn()}
    />
  )
  expect(await screen.findByRole("group", { name: "Eaters" })).toBeVisible()
  expect(screen.queryByTestId("food-picker")).not.toBeInTheDocument()
})

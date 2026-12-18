import { render, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it } from "vitest"

import { Dialog, DialogContent } from "@/components/ui/dialog"
import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import type { Plate } from "@/lib/api/plates"
import { mockPlan, mockPlate } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { DetailHero, RecipeColumn } from "./MealDetail"

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("RecipeColumn", () => {
  it("says there is nothing to cook for a meal of single foods", () => {
    render(<RecipeColumn plate={mockPlate({ components: [] })} />, {
      wrapper: createHookWrapper(),
    })
    expect(screen.getByTestId("detail-no-recipe")).toHaveTextContent(
      "No recipe"
    )
  })
})

describe("DetailHero", () => {
  function renderNewDish(warnings: BoardCell["warnings"]) {
    const cell = buildBoard(mockPlan, i18n)
      .days.flatMap((d) => d.cells)
      .find((c) => c.plate)!
    render(
      <Dialog open>
        <DialogContent aria-describedby={undefined}>
          <DetailHero
            cell={{
              ...cell,
              warnings,
              plate: { ...(cell.plate as Plate), reason_code: "new" },
            }}
            where="Sun"
            readOnly
          />
        </DialogContent>
      </Dialog>,
      { wrapper: createHookWrapper() }
    )
  }

  it("calls a dish new", () => {
    renderNewDish([])
    expect(screen.getByTestId("detail-reason")).toHaveTextContent(/^New/)
  })

  it("does not call a dish new when it was on the plan recently", () => {
    renderNewDish([
      {
        code: "variety_repeat",
        severity: "warning",
        issue: {
          rule: "H8",
          code: "variety_repeat",
          severity: "warning",
          params: { food_id: 42, last_eaten: "2026-10-18" },
        },
      },
    ])
    expect(screen.queryByTestId("detail-reason")).not.toBeInTheDocument()
  })
})

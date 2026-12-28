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
  const cells = buildBoard(mockPlan, i18n)
    .days.flatMap((d) => d.cells)
    .filter((c) => c.plate)

  function renderHero(
    cell: BoardCell,
    reason_code: Plate["reason_code"],
    warnings: BoardCell["warnings"] = []
  ) {
    render(
      <Dialog open>
        <DialogContent aria-describedby={undefined}>
          <DetailHero
            cell={{
              ...cell,
              warnings,
              plate: { ...(cell.plate as Plate), reason_code },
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
    renderHero(cells[0]!, "new")
    expect(screen.getByTestId("detail-reason")).toHaveTextContent(/^New/)
  })

  it("does not call a dish new when it was on the plan recently", () => {
    renderHero(cells[0]!, "new", [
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

  // The stored reason outlives the dish it was written for.
  it("says leftovers only on a meal that is one", () => {
    const leftover = cells.find((c) => c.subline === "leftover")!
    renderHero(leftover, "leftovers")
    expect(screen.getByTestId("detail-reason")).toHaveTextContent(
      "Leftovers from the cook day"
    )
  })

  it("drops it when the dish was replaced by a freshly cooked one", () => {
    const cook = cells.find((c) => c.subline === "cook")!
    renderHero(cook, "leftovers")
    expect(screen.queryByTestId("detail-reason")).not.toBeInTheDocument()
  })
})

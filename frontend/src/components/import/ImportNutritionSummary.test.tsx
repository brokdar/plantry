import { beforeEach, describe, expect, it } from "vitest"
import { render, screen } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"

import i18n from "@/lib/i18n"
import { mockLookupCandidate } from "@/test/fixtures"

import { ImportNutritionSummary } from "./ImportNutritionSummary"
import type { RowState } from "./IngredientResolveRow"

const row = (grams: number): RowState => ({
  resolution: "new",
  foodId: null,
  foodName: "Butter",
  newFood: { ...mockLookupCandidate, kcal_100g: 700 },
  amount: grams,
  unit: "g",
  countUnit: null,
  portionGrams: null,
  portionEdited: false,
  unitGrams: null,
  toTaste: false,
  proposed: false,
  removed: false,
  query: "butter",
})

function show(grams: number, portions: number) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ImportNutritionSummary
        rows={[row(grams)]}
        complete
        referencePortions={portions}
        sourceKcalPerServing={null}
      />
    </QueryClientProvider>
  )
}

describe("ImportNutritionSummary", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  it("asks how many people the recipe feeds when a portion holds too much", () => {
    show(800, 1)
    expect(screen.getByTestId("import-nutrition")).toHaveTextContent(
      "5,600 kcal per portion"
    )
    expect(screen.getByRole("note")).toHaveTextContent(
      "How many people does this recipe feed?"
    )
  })

  it("says nothing for a plausible portion", () => {
    show(800, 8)
    expect(screen.queryByRole("note")).toBeNull()
  })
})

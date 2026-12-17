import { render, screen } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import type { DraftIngredient } from "@/lib/api/import"
import i18n from "@/lib/i18n"

import { draftRows } from "./draft-rows"
import { IngredientResolveRow } from "./IngredientResolveRow"

vi.mock("@/components/plan/use-is-phone", () => ({ useIsPhone: () => true }))

const line = (over: Partial<DraftIngredient>): DraftIngredient => ({
  raw_text: "",
  amount: 2,
  unit: "piece",
  original_unit: "",
  name: "Zwiebel",
  note: "",
  confidence: "approximate",
  portion_grams: null,
  diet_class: "vegan",
  needs_weight: false,
  warning: "",
  match: {
    status: "matched",
    tried: ["catalogue"],
    candidates: [{ name: "Zwiebel", existing_id: 1 } as never],
    pick: 0,
    grams: 200,
    name: "Zwiebel",
  },
  ...over,
})

function renderLine(ing: DraftIngredient) {
  const [state] = draftRows({ ingredients: [ing] } as never)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <IngredientResolveRow
        ing={ing}
        state={state!}
        lang="de"
        onChange={vi.fn()}
      />
    </QueryClientProvider>
  )
}

describe("an import line on a phone, in German", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("de")
  })
  afterEach(async () => {
    await i18n.changeLanguage("en")
  })

  it.each([
    ["piece", 2, 100, "2 Stk."],
    ["tbsp", 0.5, null, "½ EL"],
    ["g", 200, null, "200 g"],
    ["l", 0.25, null, "0,25 l"],
    ["g", 125.55, null, "125,55 g"],
  ])("shows %s by its German name", (unit, amount, portion_grams, want) => {
    renderLine(line({ unit, amount, portion_grams }))
    expect(screen.getByText(want)).toBeInTheDocument()
  })
})

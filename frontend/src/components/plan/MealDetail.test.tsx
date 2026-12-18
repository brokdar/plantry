import { render, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"
import { mockPlate } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { RecipeColumn } from "./MealDetail"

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

import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import type { RecipeCheck } from "@/lib/api/recipechange"
import de from "@/lib/i18n/de.json"
import en from "@/lib/i18n/en.json"
import { renderWithRouter } from "@/test/render"

import { AskRecipe } from "./AskRecipe"

vi.mock("@/lib/api/recipechange", () => ({
  askAboutRecipe: vi.fn(),
  saveRecipeEdit: vi.fn(),
  checkRecipe: vi.fn(),
  getRecipeChanges: vi.fn(),
}))
vi.mock("@/lib/api/foods", () => ({ revertFoodChange: vi.fn() }))

import {
  askAboutRecipe,
  checkRecipe,
  getRecipeChanges,
  saveRecipeEdit,
} from "@/lib/api/recipechange"

const okCheck: RecipeCheck = { lines: [], blocks: [], flags: [] }
const undo = { first_event_id: 1, last_event_id: 1 }

describe("AskRecipe", () => {
  beforeEach(() => {
    vi.mocked(askAboutRecipe).mockReset()
    vi.mocked(saveRecipeEdit).mockReset()
    vi.mocked(checkRecipe).mockReset()
    vi.mocked(getRecipeChanges)
      .mockReset()
      .mockResolvedValue({ items: ["Added chili."] })
  })

  it("lists the changes list of the recipe", async () => {
    renderWithRouter(<AskRecipe recipeId={7} />)
    expect(await screen.findByText("Added chili.")).toBeInTheDocument()
  })

  it("Make a variant sends the request and links the saved variant", async () => {
    vi.mocked(askAboutRecipe).mockResolvedValue({
      kind: "variant",
      proposal: { name: "Spicy", ingredients: [], steps: [], changes: [] },
      variant: { food_id: 9, changes: ["More heat."], undo, check: okCheck },
    })
    renderWithRouter(<AskRecipe recipeId={7} />)
    await userEvent.click(await screen.findByTestId("ask-chip-variant"))
    expect(await screen.findByTestId("recipe-chat-variant")).toHaveTextContent(
      "More heat."
    )
    expect(askAboutRecipe).toHaveBeenCalledWith(7, expect.any(String))
    expect(screen.getByRole("link", { name: "Spicy" })).toBeInTheDocument()
  })

  it("a saved variant shows its saved name and what was adjusted", async () => {
    const flag = (code: string, params: Record<string, string>) => ({
      code,
      ingredient: -1,
      step: -1,
      params,
      reason: "English reason of the backend",
    })
    vi.mocked(askAboutRecipe).mockResolvedValue({
      kind: "variant",
      proposal: { name: "Curry", ingredients: [], steps: [], changes: [] },
      variant: {
        food_id: 9,
        name: "Curry (variant)",
        changes: ["More tofu."],
        undo,
        check: {
          ...okCheck,
          flags: [
            flag("amounts_too_small", { portions: "3" }),
            flag("keep_days_lowered", { days: "2", max: "1", group: "rice" }),
          ],
        },
      },
    })
    renderWithRouter(<AskRecipe recipeId={7} />)
    await userEvent.click(await screen.findByTestId("ask-chip-variant"))
    expect(
      await screen.findByRole("link", { name: "Curry (variant)" })
    ).toBeInTheDocument()
    const flags = screen.getAllByTestId("recipe-check-flag")
    expect(flags).toHaveLength(2)
    expect(flags[0]).toHaveTextContent(
      "The amounts were too small for 3 portions and were adjusted."
    )
    expect(flags[1]).toHaveTextContent("keep 1 instead of 2 days")
  })

  it.each([en, de])("every finding has a text ($recipe_chat.title)", (l) => {
    for (const code of [
      "keep_days",
      "keep_days_lowered",
      "core_temp_low",
      "rare_unsafe",
      "garlic_herbs_in_oil",
      "canning",
      "baking_ratio",
      "kidney_beans_unboiled",
      "raw_egg",
      "amount_outlier",
      "high_sodium",
      "rare_whole_muscle",
      "nothing_changed",
      "amounts_too_small_one",
      "amounts_too_large_other",
      "amounts_unclear_other",
    ])
      expect(l.recipe_chat.gate).toHaveProperty(code)
  })

  it("a blocked variant says why and saves nothing", async () => {
    vi.mocked(askAboutRecipe).mockResolvedValue({
      kind: "variant",
      variant: {
        food_id: 0,
        changes: [],
        undo,
        check: {
          lines: [],
          flags: [],
          blocks: [
            {
              code: "allergen",
              ingredient: 0,
              step: -1,
              params: { name: "Walnuts", allergen: "nuts" },
              reason: "Walnuts contains nuts.",
            },
          ],
        },
      },
    })
    renderWithRouter(<AskRecipe recipeId={7} />)
    await userEvent.type(
      await screen.findByTestId("ask-input"),
      "add walnuts{Enter}"
    )
    expect(await screen.findByTestId("recipe-check-block")).toHaveTextContent(
      "Walnuts contains nuts."
    )
    expect(screen.queryByTestId("recipe-chat-variant")).toBeNull()
  })

  it("an edit shows the diff and the confirmed-plates warning, then saves on tap", async () => {
    const proposal = {
      name: "Curry",
      ingredients: ["a"],
      steps: [],
      changes: [],
    }
    vi.mocked(askAboutRecipe).mockResolvedValue({
      kind: "edit",
      proposal,
      preview: {
        before: { name: "Curry", ingredients: ["400 g rice"], steps: [] },
        after: { name: "Curry", ingredients: ["300 g rice"], steps: [] },
        confirmed_dates: ["2026-12-01"],
        check: okCheck,
      },
    })
    vi.mocked(saveRecipeEdit).mockResolvedValue({
      food_id: 7,
      changes: [],
      undo,
      check: okCheck,
    })
    renderWithRouter(<AskRecipe recipeId={7} />)
    await userEvent.type(
      await screen.findByTestId("ask-input"),
      "use less rice{Enter}"
    )
    expect(await screen.findByTestId("diff-removed")).toHaveTextContent(
      "400 g rice"
    )
    expect(screen.getByTestId("diff-added")).toHaveTextContent("300 g rice")
    expect(screen.getByTestId("recipe-edit-warning")).toHaveTextContent(
      "2026-12-01"
    )
    await userEvent.click(screen.getByTestId("recipe-edit-save"))
    await waitFor(() =>
      expect(saveRecipeEdit).toHaveBeenCalledWith(7, proposal)
    )
    await waitFor(() =>
      expect(screen.queryByTestId("recipe-edit-preview")).toBeNull()
    )
  })

  it.each([
    ["variant", true],
    ["variant", false],
    ["edit", true],
    ["edit", false],
  ] as const)(
    "%s: the figures of a portion are told when shown is %s",
    async (kind, shown) => {
      const per_portion = {
        before: { kcal: 610, protein_g: 35 },
        after: { kcal: 680, protein_g: 45 },
        shown,
      }
      const content = { name: "Curry", ingredients: [], steps: [] }
      vi.mocked(askAboutRecipe).mockResolvedValue({
        kind,
        proposal: { ...content, changes: [] },
        ...(kind === "variant"
          ? {
              variant: {
                food_id: 9,
                per_portion,
                changes: ["More tofu."],
                undo,
                check: okCheck,
              },
            }
          : {
              preview: {
                before: content,
                after: content,
                confirmed_dates: [],
                per_portion,
                check: okCheck,
              },
            }),
      })
      renderWithRouter(<AskRecipe recipeId={7} />)
      await userEvent.click(await screen.findByTestId("ask-chip-variant"))
      const card = await screen.findByTestId(
        kind === "variant" ? "recipe-chat-variant" : "recipe-edit-preview"
      )
      const line = "Per portion: 610 → 680 kcal, 35 → 45 g protein."
      if (shown) expect(card).toHaveTextContent(line)
      else expect(card).not.toHaveTextContent("Per portion")
    }
  )

  it("Check this recipe runs the check without asking the model", async () => {
    vi.mocked(checkRecipe).mockResolvedValue({
      lines: [{ text: "1 pinch magic", matched: false }],
      blocks: [],
      flags: [],
    })
    renderWithRouter(<AskRecipe recipeId={7} />)
    await userEvent.click(await screen.findByTestId("ask-chip-check"))
    expect(await screen.findByTestId("recipe-check")).toHaveTextContent(
      "1 pinch magic"
    )
    expect(askAboutRecipe).not.toHaveBeenCalled()
  })
})

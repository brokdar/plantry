import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import type { FoodRuleOffer, StoredFoodRule } from "@/lib/api/food-rules"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/food-rules", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/food-rules")>()),
  listFoodRules: vi.fn(),
  putFoodRules: vi.fn(),
}))
vi.mock("@/lib/api/slots", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/slots")>()),
  listTimeSlots: vi.fn(),
}))

import { listFoodRules, putFoodRules } from "@/lib/api/food-rules"
import { listTimeSlots } from "@/lib/api/slots"

import { FoodRuleChip } from "./FoodRuleChip"

const offer: FoodRuleOffer = {
  kind: "food_rule",
  want: false,
  food: "Pilze",
  weekdays: ["fri"],
  slot_id: 3,
  allergen: false,
}
const rule = {
  rule: "never" as const,
  food: "Pilze",
  weekdays: ["fri" as const],
  slot_id: 3,
}
const other: StoredFoodRule = {
  weekdays: [],
  slot_id: null,
  rule: "want",
  food: "pizza",
  dishes: 1,
}

const chip = () => screen.queryByTestId("assistant-food-rule")
const button = (name: string) => screen.getByRole("button", { name })

async function open(props: Partial<FoodRuleOffer> = {}) {
  renderWithRouter(<FoodRuleChip offer={{ ...offer, ...props }} />)
  await screen.findByTestId("assistant-food-rule")
}

describe("FoodRuleChip", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(listFoodRules).mockResolvedValue({ items: [other] })
    vi.mocked(putFoodRules).mockImplementation(async (rules) => ({
      items: rules.map((r) => ({ dishes: 1, ...r })),
    }))
    vi.mocked(listTimeSlots).mockResolvedValue({
      items: [
        {
          id: 3,
          name_key: "slot.dinner",
          icon: "Moon",
          sort_order: 1,
          active: true,
          kind: "meal",
        },
      ],
    })
  })

  it("saves the rule beside the others with the tap only, then says so", async () => {
    await open()
    expect(chip()).toHaveTextContent("Never Pilze for dinner on Fridays")
    expect(putFoodRules).not.toHaveBeenCalled()

    await userEvent.click(button("Keep as a rule"))
    await waitFor(() =>
      expect(screen.getByRole("link")).toHaveAttribute(
        "href",
        "/settings/taste"
      )
    )
    expect(putFoodRules).toHaveBeenCalledExactlyOnceWith([other, rule])
    expect(chip()).toHaveTextContent("Kept as a rule.")
    expect(chip()).toHaveFocus()
    expect(screen.queryByRole("button")).toBeNull()
  })

  it("does not offer a saved rule again after a reload", async () => {
    vi.mocked(listFoodRules).mockResolvedValue({
      items: [{ ...rule, food: "pilze", dishes: 0 }],
    })
    await open()
    expect(chip()).toHaveAttribute("data-state", "saved")
    expect(screen.queryByRole("button")).toBeNull()
  })

  it("names the rule a refusal is about and keeps the offer", async () => {
    vi.mocked(putFoodRules).mockRejectedValue(
      new ApiError(409, "error.food_rule.clash", undefined, {
        rule: "2",
        other: "1",
      })
    )
    await open()
    await userEvent.click(button("Keep as a rule"))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This contradicts your rule “Pizza for dinner once a week”."
    )
    expect(button("Keep as a rule")).toBeEnabled()
  })

  it("goes away with No, thanks, saves nothing and leaves the focus at the reply", async () => {
    renderWithRouter(
      <div tabIndex={-1} data-testid="reply">
        <FoodRuleChip offer={offer} />
      </div>
    )
    await screen.findByTestId("assistant-food-rule")
    await userEvent.click(button("No, thanks"))
    expect(chip()).toBeNull()
    expect(screen.getByTestId("reply")).toHaveFocus()
    expect(putFoodRules).not.toHaveBeenCalled()
  })

  it("asks about an allergy behind a never of an allergen", async () => {
    await open({ food: "nuts", weekdays: [], slot_id: null, allergen: true })
    expect(screen.getByRole("link")).toHaveAttribute(
      "href",
      "/settings/household"
    )
  })

  it("shows nothing for a meal that is gone: the sentence would say every meal", async () => {
    renderWithRouter(
      <>
        <FoodRuleChip offer={{ ...offer, slot_id: 9 }} />
        <FoodRuleChip offer={offer} />
      </>
    )
    expect(await screen.findAllByTestId("assistant-food-rule")).toHaveLength(1)
  })
})

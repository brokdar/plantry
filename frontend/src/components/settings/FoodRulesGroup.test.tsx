import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import type { FoodRule, StoredFoodRule } from "@/lib/api/food-rules"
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
vi.mock("@/lib/toast", () => ({
  toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
  toastError: vi.fn(),
}))

import { listFoodRules, putFoodRules } from "@/lib/api/food-rules"
import { listTimeSlots } from "@/lib/api/slots"
import { toast, toastError } from "@/lib/toast"

import { FoodRulesGroup } from "./FoodRulesGroup"

const LUNCH = 2
const DINNER = 3
const stored = (over: Partial<StoredFoodRule>): StoredFoodRule => ({
  weekdays: [],
  slot_id: null,
  rule: "never",
  food: "fish",
  dishes: 3,
  ...over,
})
const noFish = stored({ weekdays: ["fri"] })
const pizza = stored({ rule: "want", food: "Pizza", slot_id: DINNER })

/** A server that keeps the list it is sent. */
let items: StoredFoodRule[]
const plain = ({ weekdays, slot_id, rule, food }: FoodRule): FoodRule => ({
  weekdays,
  slot_id,
  rule,
  food,
})
const sent = () =>
  vi.mocked(putFoodRules).mock.calls.map(([rules]) => rules.map(plain))

const refuse = (code: string, params?: Record<string, string>) =>
  vi
    .mocked(putFoodRules)
    .mockRejectedValueOnce(
      new ApiError(400, `error.food_rule.${code}`, undefined, params)
    )

function undoRemoval() {
  const [message, options] = vi.mocked(toast).mock.calls[0]!
  expect(message).toBe("Rule removed")
  const undo = options?.action as unknown as { onClick: () => void }
  undo.onClick()
}

const rows = () => screen.queryAllByTestId("food-rule")
const button = (name: string | RegExp) => screen.getByRole("button", { name })
const radio = (name: string) => screen.getByRole("radio", { name })

describe("FoodRulesGroup", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    items = [noFish, pizza]
    vi.mocked(listFoodRules).mockImplementation(async () => ({ items }))
    vi.mocked(putFoodRules).mockImplementation(async (rules) => {
      items = rules.map((r) => ({ dishes: 1, ...r }))
      return { items }
    })
    vi.mocked(listTimeSlots).mockResolvedValue({
      items: [
        { id: LUNCH, name_key: "slot.lunch" },
        { id: DINNER, name_key: "slot.dinner" },
      ].map((s) => ({
        ...s,
        icon: "Moon",
        sort_order: s.id,
        active: true,
        kind: "meal",
      })),
    })
  })

  it("says each rule as a sentence and what it matches", async () => {
    items = [
      noFish,
      stored({ food: "Kohlrabi", dishes: 0 }),
      pizza,
      stored({ rule: "want", food: "Sushi", dishes: 0 }),
    ]
    renderWithRouter(<FoodRulesGroup />)
    await screen.findByText("Never fish on Fridays")
    const text = rows().map((r) => r.firstElementChild!.textContent)
    expect(text).toEqual([
      "Never fish on FridaysMatches 3 of your recipes",
      "Never KohlrabiMatches none of your recipes at the moment.",
      "Pizza for dinner once a week3 of your dishes fit",
      expect.stringContaining("the planner can't keep this wish yet"),
    ])
    expect(screen.getAllByTestId("food-rule-unmatched")).toHaveLength(1)
  })

  it("adds a rule at the end, says it before the save and returns the focus", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(await screen.findByRole("button", { name: "Add a rule" }))
    const form = screen.getByRole("form", { name: "New rule" })
    expect(form).toHaveFocus()
    expect(button("Save")).toBeDisabled()
    expect(screen.queryByRole("radio", { name: "Vegan" })).toBeNull()

    await user.click(radio("Wanted"))
    await user.click(radio("Vegetarian"))
    await user.click(button("Thursday"))
    await user.click(button("Monday"))
    expect(button("Monday")).toHaveAttribute("aria-pressed", "true")
    expect(screen.getByTestId("food-rule-preview")).toHaveTextContent(
      "Vegetarian for lunch and dinner on Mondays and Thursdays"
    )
    await user.click(button("Save"))

    await waitFor(() => expect(button("Add a rule")).toHaveFocus())
    expect(sent()).toEqual([
      [
        plain(noFish),
        plain(pizza),
        {
          rule: "want",
          food: "vegetarian",
          weekdays: ["mon", "thu"],
          slot_id: null,
        },
      ],
    ])
    expect(rows()).toHaveLength(3)
  })

  it("drops vegetarian when the rule becomes a never", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(await screen.findByRole("button", { name: "Add a rule" }))
    await user.click(radio("Wanted"))
    await user.click(radio("Vegan"))
    await user.click(radio("Never"))
    expect(screen.queryByRole("radio", { name: "Vegan" })).toBeNull()
    expect(button("Save")).toBeDisabled()
  })

  it("changes a rule in its place", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(
      await screen.findByRole("button", {
        name: "Change: Never fish on Fridays",
      })
    )
    expect(radio("Fish")).toBeChecked()
    await user.click(radio("Dish or ingredient"))
    await user.type(
      screen.getByRole("textbox", { name: "Dish or ingredient" }),
      "Fleisch"
    )
    expect(screen.getByTestId("food-rule-preview")).toHaveTextContent(
      "Never meat on Fridays"
    )
    await user.click(button("Save"))
    await waitFor(() =>
      expect(button("Change: Never meat on Fridays")).toHaveFocus()
    )
    expect(sent()).toEqual([[{ ...plain(noFish), food: "meat" }, plain(pizza)]])
  })

  it("names the rule a new one contradicts, also a later one, and keeps what was chosen", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(
      await screen.findByRole("button", {
        name: "Change: Never fish on Fridays",
      })
    )
    await user.click(radio("Dish or ingredient"))
    await user.type(screen.getByRole("textbox"), "Pizza")
    // The server names the later of the two as the one at fault.
    refuse("clash", { rule: "2", other: "1" })
    await user.click(button("Save"))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This contradicts your rule “Pizza for dinner once a week”."
    )
    expect(screen.getByRole("textbox")).toHaveValue("Pizza")
    expect(toastError).not.toHaveBeenCalled()

    await user.click(button("Friday"))
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it.each([
    ["duplicate", { rule: "3", other: "1" }, "You already have this rule."],
    ["invalid_food", { rule: "3" }, /Enter a dish or an ingredient/],
    ["slot_unknown", { rule: "3" }, /no longer exists/],
    ["too_many", undefined, /at most 20 food rules/],
  ])("says a refusal in the form: %s", async (code, params, text) => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(await screen.findByRole("button", { name: "Add a rule" }))
    await user.click(radio("Fish"))
    refuse(code, params)
    await user.click(button("Save"))
    expect(
      await within(screen.getByTestId("food-rule-form")).findByRole("alert")
    ).toHaveTextContent(text)
    expect(rows()).toHaveLength(2)
  })

  it("opens one form at a time and gives the focus back on Cancel", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    const change = "Change: Never fish on Fridays"
    await user.click(await screen.findByRole("button", { name: change }))
    expect(button("Change: Pizza for dinner once a week")).toBeDisabled()
    expect(button("Remove Pizza for dinner once a week")).toBeDisabled()
    await user.click(button("Add a rule"))
    expect(screen.getAllByRole("form")).toHaveLength(1)
    expect(radio("Fish")).toBeChecked()

    await user.click(button("Cancel"))
    expect(button(change)).toHaveFocus()
    await user.click(button("Add a rule"))
    expect(button(change)).toBeDisabled()
  })

  it("keeps the rule in the form when Undo brings back one before it", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(
      await screen.findByRole("button", {
        name: "Remove Never fish on Fridays",
      })
    )
    await waitFor(() => expect(toast).toHaveBeenCalled())
    await user.click(button("Change: Pizza for dinner once a week"))
    undoRemoval()
    expect(await screen.findByText("Never fish on Fridays")).toBeVisible()
    await user.click(button("Friday"))
    await user.click(button("Save"))
    await waitFor(() => expect(screen.queryByRole("form")).toBeNull())
    expect(sent().at(-1)).toEqual([
      plain(noFish),
      { ...plain(pizza), weekdays: ["fri"] },
    ])
  })

  // A lunch switched off later can make two saved rules contradict each other.
  it("names both rules when two saved ones contradict each other", async () => {
    const both =
      "Two of your saved rules contradict each other: “Never fish on Fridays” and “Pizza for dinner once a week”. Change or remove one of them first."
    const user = userEvent.setup()
    items = [noFish, pizza, stored({ food: "meat" })]
    renderWithRouter(<FoodRulesGroup />)
    await user.click(await screen.findByRole("button", { name: "Add a rule" }))
    await user.click(radio("Dish or ingredient"))
    await user.type(screen.getByRole("textbox"), "Kohlrabi")
    refuse("clash", { rule: "2", other: "1" })
    await user.click(button("Save"))
    expect(await screen.findByRole("alert")).toHaveTextContent(both)

    await user.click(button("Cancel"))
    refuse("clash", { rule: "2", other: "1" })
    await user.click(button("Remove Never meat"))
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith(both))
    expect(rows()).toHaveLength(3)
  })

  it.each(["Change", "Remove"])(
    "saves nothing when the rule was changed elsewhere: %s",
    async (action) => {
      const user = userEvent.setup()
      renderWithRouter(<FoodRulesGroup />)
      await screen.findByText("Never fish on Fridays")
      items = [stored({ weekdays: ["mon"] }), pizza]
      if (action === "Change") {
        await user.click(button("Change: Never fish on Fridays"))
        await user.click(button("Save"))
      } else await user.click(button("Remove Never fish on Fridays"))

      expect(await screen.findByText("Never fish on Mondays")).toBeVisible()
      expect(vi.mocked(toastError).mock.calls[0]![0]).toMatchObject({
        messageKey: "settings_page.taste.rules.changed_elsewhere",
      })
      expect(putFoodRules).not.toHaveBeenCalled()
      expect(button("Change: Never fish on Mondays")).toBeEnabled()
    }
  )

  it("keeps the focus on the add button when the list is full", async () => {
    const user = userEvent.setup()
    items = Array.from({ length: 19 }, (_, i) => stored({ food: `Dish ${i}` }))
    renderWithRouter(<FoodRulesGroup />)
    await user.click(await screen.findByRole("button", { name: "Add a rule" }))
    await user.click(radio("Fish"))
    await user.click(button("Save"))
    await waitFor(() => expect(button("Add a rule")).toHaveFocus())
    expect(rows()).toHaveLength(20)
    expect(button("Add a rule")).toHaveAttribute("aria-disabled", "true")
    await user.click(button("Add a rule"))
    expect(screen.queryByRole("form")).toBeNull()
  })

  it("removes a rule and Undo puts it back in its place", async () => {
    const user = userEvent.setup()
    renderWithRouter(<FoodRulesGroup />)
    await user.click(
      await screen.findByRole("button", {
        name: "Remove Never fish on Fridays",
      })
    )
    await waitFor(() => expect(button("Add a rule")).toHaveFocus())
    expect(rows()).toHaveLength(1)

    undoRemoval()
    await waitFor(() => expect(rows()).toHaveLength(2))
    expect(sent()).toEqual([[plain(pizza)], [plain(noFish), plain(pizza)]])
  })
})

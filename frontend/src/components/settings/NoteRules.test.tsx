import { act, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import type { StoredFoodRule, SuggestedFoodRule } from "@/lib/api/food-rules"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/food-rules", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/food-rules")>()),
  listFoodRules: vi.fn(),
  putFoodRules: vi.fn(),
  suggestFoodRules: vi.fn(),
}))
vi.mock("@/lib/api/slots", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/slots")>()),
  listTimeSlots: vi.fn(),
}))
vi.mock("@/lib/toast", () => ({
  toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
  toastError: vi.fn(),
}))

import {
  listFoodRules,
  putFoodRules,
  suggestFoodRules,
} from "@/lib/api/food-rules"
import { listTimeSlots } from "@/lib/api/slots"
import { toastError } from "@/lib/toast"

import { NoteRules } from "./NoteRules"

const noFish: SuggestedFoodRule = {
  weekdays: ["fri"],
  slot_id: null,
  rule: "never",
  food: "fish",
  dishes: 3,
  quote: "freitags kein Fisch",
}
const pizza: SuggestedFoodRule = {
  weekdays: [],
  slot_id: 3,
  rule: "want",
  food: "Pizza",
  dishes: 1,
  quote: "Pizza night!",
}
const saved: StoredFoodRule = {
  weekdays: [],
  slot_id: null,
  rule: "never",
  food: "nuts",
  dishes: 0,
}

/** Renders to the end, so no find waits for a slow first render. */
async function open(props: Partial<React.ComponentProps<typeof NoteRules>>) {
  await act(async () => {
    renderWithRouter(
      <NoteRules
        unsaved={false}
        blocked={false}
        save={async () => {}}
        {...props}
      />
    )
  })
}
const button = (name: string) => screen.getByRole("button", { name })
const ask = () => userEvent.click(button("Find food rules in these notes"))
const status = () => screen.getByTestId("note-rules-status")

describe("NoteRules", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(listFoodRules).mockResolvedValue({ items: [saved] })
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
    vi.mocked(suggestFoodRules).mockResolvedValue({
      items: [noFish, pizza],
      allergy: false,
    })
  })

  it("reads nothing before the tap, then offers sentences and saves only the tapped one", async () => {
    await open({})
    expect(suggestFoodRules).not.toHaveBeenCalled()
    expect(status()).toBeEmptyDOMElement()

    await ask()
    await waitFor(() => expect(status()).toHaveTextContent("2 rules found"))
    const rows = await screen.findAllByTestId("note-rule")
    expect(rows.map((r) => r.firstElementChild!.textContent)).toEqual([
      "Never fish on FridaysYour note: “freitags kein Fisch”",
      "Pizza for dinner once a weekYour note: “Pizza night!”",
    ])
    expect(putFoodRules).not.toHaveBeenCalled()

    await userEvent.click(button("Add as a rule: Never fish on Fridays"))
    await waitFor(() =>
      expect(button("Added: Never fish on Fridays")).toHaveFocus()
    )
    const { quote, dishes, ...rule } = noFish
    void quote
    void dishes
    expect(vi.mocked(putFoodRules).mock.calls).toEqual([[[saved, rule]]])
    expect(
      within(screen.getByTestId("note-rules-added")).getByRole("link")
    ).toHaveAttribute("href", "/settings/taste")

    await userEvent.click(button("Added: Never fish on Fridays"))
    expect(putFoodRules).toHaveBeenCalledTimes(1)
    expect(button("Add as a rule: Pizza for dinner once a week")).toBeEnabled()
  })

  it("says a refusal beside the suggestion and keeps it", async () => {
    vi.mocked(putFoodRules).mockRejectedValueOnce(
      new ApiError(400, "error.food_rule.clash", undefined, {
        rule: "2",
        other: "1",
      })
    )
    await open({})
    await ask()
    const name = "Add as a rule: Never fish on Fridays"
    await userEvent.click(await screen.findByRole("button", { name }))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This contradicts your rule “Never nuts”."
    )
    expect(button(name)).toBeEnabled()
    expect(toastError).not.toHaveBeenCalled()
  })

  it("says that nothing was found, and where an allergy belongs", async () => {
    vi.mocked(suggestFoodRules).mockResolvedValue({ items: [], allergy: true })
    await open({})
    await ask()
    await waitFor(() =>
      expect(status()).toHaveTextContent("No new food rule found.")
    )
    const note = screen.getByTestId("note-rules-allergy")
    expect(note).toHaveTextContent("a rule is no protection")
    expect(within(note).getByRole("link")).toHaveAttribute(
      "href",
      "/settings/household"
    )
    expect(screen.queryByTestId("note-rule")).toBeNull()
  })

  it("waits for the save, asks once, and not when the save fails", async () => {
    let done!: { ok: () => void; fail: () => void }
    await open({
      unsaved: true,
      save: () =>
        new Promise<void>((ok, fail) => {
          done = { ok, fail: () => fail(new Error("offline")) }
        }),
    })
    expect(status()).toHaveTextContent("Your changes are saved first")
    await ask()
    await ask()
    expect(status()).toHaveTextContent("Reading your notes")
    expect(suggestFoodRules).not.toHaveBeenCalled()
    await act(async () => done.fail())
    expect(suggestFoodRules).not.toHaveBeenCalled()

    await ask()
    await act(async () => done.ok())
    expect(suggestFoodRules).toHaveBeenCalledTimes(1)
  })

  it("cannot read a text that is too long to save", async () => {
    await open({ unsaved: true, blocked: true })
    expect(button("Find food rules in these notes")).toBeDisabled()
    expect(status()).toBeEmptyDOMElement()
  })

  it("says when the notes could not be read", async () => {
    const err = new ApiError(502, "error.food_rule.notes_unread")
    vi.mocked(suggestFoodRules).mockRejectedValue(err)
    await open({})
    await ask()
    await waitFor(() =>
      expect(vi.mocked(toastError).mock.calls[0]?.[0]).toBe(err)
    )
    expect(status()).toBeEmptyDOMElement()
  })
})

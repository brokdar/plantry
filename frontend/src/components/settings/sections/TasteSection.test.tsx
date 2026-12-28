import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/taste", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/taste")>()),
  getTaste: vi.fn(),
  setItemPolarity: vi.fn(),
  setCuisine: vi.fn(),
  removeItem: vi.fn(),
  makeItemNever: vi.fn(),
  addNever: vi.fn(),
  removeNever: vi.fn(),
}))
vi.mock("@/lib/api/foods", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/foods")>()),
  listFoods: vi.fn(),
  revertFoodChange: vi.fn(),
}))

import { listFoods, revertFoodChange } from "@/lib/api/foods"
import {
  addNever,
  getTaste,
  makeItemNever,
  removeItem,
  setCuisine,
  setItemPolarity,
  type Taste,
  type TasteItem,
} from "@/lib/api/taste"

import { TasteSection } from "./TasteSection"

const undo = { first_event_id: 7, last_event_id: 7 }
const item = (over: Partial<TasteItem>): TasteItem => ({
  id: 1,
  level: "hero",
  key: "coriander",
  scope: "always",
  source: "statement",
  polarity: "rather_not",
  score: -1,
  ...over,
})
const taste = (over: Partial<Taste> = {}): Taste => ({
  items: [],
  recent: [],
  never: [],
  staples: [],
  ...over,
})

describe("TasteSection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(setItemPolarity).mockResolvedValue({ undo })
    vi.mocked(removeItem).mockResolvedValue({ undo })
    vi.mocked(setCuisine).mockResolvedValue({ undo })
    vi.mocked(makeItemNever).mockResolvedValue(undefined)
    vi.mocked(revertFoodChange).mockResolvedValue({})
    vi.mocked(listFoods).mockResolvedValue({ items: [], total: 0 } as never)
  })

  it("lists every group in plain sentences, each item with its source", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        never: [{ id: 5, name: "Peanuts" }],
        staples: [{ id: 9, name: "Lasagne" }],
        items: [
          item({ id: 1 }),
          item({
            id: 2,
            key: "thai",
            level: "cuisine",
            source: "learned",
            polarity: "love",
            score: 0.4,
          }),
          item({
            id: 3,
            key: "heat",
            level: "flavour",
            source: "learned",
            polarity: "love",
            score: 0.3,
          }),
          item({
            id: 4,
            key: "fish",
            source: "user",
            polarity: "love",
            score: 1,
          }),
        ],
      })
    )
    renderWithRouter(<TasteSection />)
    expect(await screen.findByText("You never eat Peanuts.")).toBeVisible()
    const rather = screen.getByTestId("taste-rather_not")
    expect(
      within(rather).getByText("You'd rather not have coriander.")
    ).toBeVisible()
    expect(within(rather).getByTestId("taste-source")).toHaveTextContent(
      "You said so"
    )
    const love = screen.getByTestId("taste-love")
    expect(within(love).getByText("You love fish.")).toBeVisible()
    expect(within(love).getByTestId("taste-source")).toHaveTextContent(
      "You set this"
    )
    const leanings = screen.getByTestId("taste-leanings")
    expect(
      within(leanings).getByText("You seem to like spicy dishes.")
    ).toBeVisible()
    expect(within(leanings).getByTestId("taste-source")).toHaveTextContent(
      "Noticed from your meals"
    )
    expect(
      within(screen.getByTestId("taste-cuisines")).getByText(
        "You seem to like Thai."
      )
    ).toBeVisible()
    expect(
      within(screen.getByTestId("taste-staples")).getByText("Lasagne")
    ).toBeVisible()
  })

  it("sets a cuisine's one state and adds a cuisine to try", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        items: [
          item({
            id: 4,
            level: "cuisine",
            key: "thai",
            polarity: "try",
            source: "user",
            score: 0,
          }),
        ],
      })
    )
    const user = userEvent.setup()
    renderWithRouter(<TasteSection />)

    const cuisines = await screen.findByTestId("taste-cuisines")
    expect(within(cuisines).getByText("You want to try Thai.")).toBeVisible()
    const group = within(cuisines).getByRole("radiogroup", {
      name: "How you feel about Thai",
    })
    expect(within(group).getByRole("radio", { name: "Try" })).toBeChecked()
    await user.click(within(group).getByRole("radio", { name: "Rather not" }))
    await waitFor(() =>
      expect(setCuisine).toHaveBeenCalledWith("thai", "rather_not")
    )

    await user.type(
      screen.getByLabelText("Add a cuisine to try"),
      "Persian{Enter}"
    )
    await waitFor(() =>
      expect(setCuisine).toHaveBeenCalledWith("Persian", "try")
    )
  })

  it("shows a this-week cuisine without the state choice", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        items: [
          item({
            id: 5,
            level: "cuisine",
            key: "thai",
            scope: "window",
            polarity: "love",
            source: "statement",
            score: 1,
          }),
        ],
      })
    )
    renderWithRouter(<TasteSection />)
    const cuisines = await screen.findByTestId("taste-cuisines")
    expect(within(cuisines).getByTestId("taste-cuisine")).toBeVisible()
    expect(within(cuisines).queryByRole("radiogroup")).toBeNull()
  })

  it("stops adding cuisines to try at 10", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        items: Array.from({ length: 10 }, (_, i) =>
          item({
            id: i + 1,
            level: "cuisine",
            key: `c${i}`,
            polarity: "try",
            source: "user",
            score: 0,
          })
        ),
      })
    )
    renderWithRouter(<TasteSection />)
    expect(await screen.findByText(/Up to 10 cuisines to try/)).toBeVisible()
    expect(screen.getByLabelText("Add a cuisine to try")).toBeDisabled()
  })

  it("says format and technique items in kitchen words", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        items: [
          item({
            id: 1,
            level: "format",
            key: "one_pot",
            source: "learned",
            polarity: "love",
            score: 0.3,
          }),
          item({
            id: 2,
            level: "technique",
            key: "raw",
            source: "learned",
            polarity: "rather_not",
            score: -0.3,
          }),
        ],
      })
    )
    renderWithRouter(<TasteSection />)
    const leanings = await screen.findByTestId("taste-leanings")
    expect(
      within(leanings).getByText("You seem to like one-pot dishes.")
    ).toBeVisible()
    expect(within(leanings).getByText(/raw dishes/)).toBeVisible()
    expect(within(leanings).queryByText(/one_pot|One pot/)).toBeNull()
  })

  it("removes, flips and makes an item never", async () => {
    vi.mocked(getTaste).mockResolvedValue(taste({ items: [item({ id: 1 })] }))
    renderWithRouter(<TasteSection />)
    await screen.findByText("You'd rather not have coriander.")
    await userEvent.click(
      screen.getByRole("button", { name: "Make it a love" })
    )
    await waitFor(() => expect(setItemPolarity).toHaveBeenCalledWith(1, "love"))
    await userEvent.click(screen.getByRole("button", { name: "Never" }))
    await waitFor(() => expect(makeItemNever).toHaveBeenCalledWith(1))
    await userEvent.click(
      screen.getByRole("button", { name: "Remove coriander" })
    )
    await waitFor(() => expect(removeItem).toHaveBeenCalledWith(1))
  })

  it("adds a found ingredient to Never, and offers none that is on it", async () => {
    let never = [{ id: 8, name: "Lachsforelle" }]
    vi.mocked(getTaste).mockImplementation(async () => taste({ never }))
    vi.mocked(addNever).mockImplementation(async (id) => {
      never = [...never, { id, name: "Lachs" }]
    })
    vi.mocked(listFoods).mockImplementation(
      async (params) =>
        ({
          items: params?.search
            ? [
                { id: 8, name: "Lachsforelle", kind: "leaf" },
                { id: 9, name: "Lachs", kind: "leaf" },
              ]
            : [],
          total: 2,
        }) as never
    )
    const user = userEvent.setup()
    renderWithRouter(<TasteSection />)
    const search = await screen.findByLabelText("Add a food")
    await user.type(search, "lac")
    const add = await screen.findByRole("button", {
      name: "Add Lachs to Never",
    })
    expect(
      screen.queryByRole("button", { name: "Add Lachsforelle to Never" })
    ).toBeNull()
    await user.click(add)
    await waitFor(() => expect(addNever).toHaveBeenCalledWith(9))
    expect(await screen.findByText("You never eat Lachs.")).toBeVisible()
    expect(search).toHaveValue("")
    expect(search).toHaveFocus()
  })

  it("Undo of a recently learned item reverts its event", async () => {
    vi.mocked(getTaste).mockResolvedValue(
      taste({
        recent: [
          {
            item: item({
              id: 2,
              key: "thai",
              level: "cuisine",
              source: "learned",
              polarity: "love",
              score: 0.3,
            }),
            at: "2026-03-01T10:00:00Z",
            undo,
          },
        ],
      })
    )
    renderWithRouter(<TasteSection />)
    const recent = await screen.findByTestId("taste-recent")
    await userEvent.click(within(recent).getByRole("button", { name: "Undo" }))
    await waitFor(() => expect(revertFoodChange).toHaveBeenCalledWith(undo))
  })

  it("says so when there is nothing yet", async () => {
    vi.mocked(getTaste).mockResolvedValue(taste())
    renderWithRouter(<TasteSection />)
    expect(
      await screen.findByText("Nothing is on the never list.")
    ).toBeVisible()
    expect(screen.getByText("No staples yet.", { exact: false })).toBeVisible()
  })
})

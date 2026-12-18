import { act, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import type { ShoppingList } from "@/lib/api/shopping"
import i18n from "@/lib/i18n"
import { mockKitchen, mockPlan, mockShoppingList } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/shopping", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/shopping")>()),
  getShoppingList: vi.fn(),
}))
vi.mock("@/lib/api/plan", () => ({
  getPlan: vi.fn(),
  clearPlan: vi.fn(),
  restorePlan: vi.fn(),
}))
vi.mock("@/lib/api/kitchen", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/kitchen")>()),
  getKitchen: vi.fn(),
  addBasic: vi.fn(),
  removeBasic: vi.fn(),
}))
vi.mock("@/lib/api/foods", () => ({
  getFood: vi.fn(),
  setShopSection: vi.fn(),
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { getFood, setShopSection } from "@/lib/api/foods"
import { addBasic, getKitchen, removeBasic } from "@/lib/api/kitchen"
import { getPlan } from "@/lib/api/plan"
import { getShoppingList } from "@/lib/api/shopping"

import { ShopPage } from "./ShopPage"

const STORAGE_KEY = "plantry:purchased:range:2026-10-31:2026-11-06"

function renderShop(
  list: ShoppingList = mockShoppingList,
  onRangeChange = vi.fn()
) {
  vi.mocked(getShoppingList).mockResolvedValue(list)
  renderWithRouter(<ShopPage onRangeChange={onRangeChange} />)
  return { onRangeChange }
}

function row(name: string) {
  return screen.getByText(name).closest("li") as HTMLElement
}

function section(name: string) {
  return screen.getByRole("region", { name })
}

describe("ShopPage", () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    localStorage.clear()
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    vi.mocked(getKitchen).mockResolvedValue(mockKitchen)
    vi.mocked(addBasic).mockResolvedValue(undefined)
    vi.mocked(removeBasic).mockResolvedValue(undefined)
    await i18n.changeLanguage("en")
  })

  // KIT-4: the basics at home sit in a collapsed group, out of the count.
  it("moves a basic to a collapsed Probably at home group and leaves it out of the count", async () => {
    vi.mocked(getKitchen).mockResolvedValue({
      ...mockKitchen,
      basics: [{ id: 50, name: "Kidney beans" }],
    })
    const user = userEvent.setup()
    renderShop()
    // Wait for the list first (the first test of the file also pays the
    // cold render), then for the group, which appears once the kitchen query
    // resolves; a findByRole poll walks the whole tree and can outlast its
    // timeout on a loaded 4-vCPU runner.
    await screen.findByTestId("shop-count")
    await screen.findByTestId("shop-at-home")
    const toggle = screen.getByRole("button", {
      name: "Probably at home, 1 item",
    })
    expect(toggle).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByText("Kidney beans")).toBeNull()
    expect(screen.getByTestId("shop-count")).toHaveTextContent(
      "1 item · 0 ticked"
    )
    await user.click(toggle)
    const home = screen.getByTestId("shop-at-home")
    expect(within(home).getByText("Kidney beans")).toBeInTheDocument()
    expect(within(section("Produce")).getByText("Onion")).toBeInTheDocument()
  })

  it("has no group while nothing on the list is a basic", async () => {
    renderShop()
    await screen.findByText("Onion")
    expect(screen.queryByTestId("shop-at-home")).toBeNull()
  })

  it("Always at home marks the food, with Undo", async () => {
    const user = userEvent.setup()
    renderShop()
    await screen.findByText("Onion")
    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    await user.click(
      await screen.findByRole("menuitem", { name: "Always at home" })
    )
    await waitFor(() => expect(addBasic).toHaveBeenCalledWith(51))
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Onion is now always at home.",
        expect.objectContaining({
          action: expect.objectContaining({ label: "Undo" }),
        })
      )
    )
    const [, options] = toastMock.mock.calls[0] as [
      string,
      { action: { onClick: () => void } },
    ]
    options.action.onClick()
    await waitFor(() => expect(removeBasic).toHaveBeenCalledWith(51))
  })

  it("a food in the group offers Not always at home", async () => {
    vi.mocked(getKitchen).mockResolvedValue({
      ...mockKitchen,
      basics: [{ id: 50, name: "Kidney beans" }],
    })
    const user = userEvent.setup()
    renderShop()
    await screen.findByTestId("shop-at-home")
    await user.click(
      screen.getByRole("button", { name: "Probably at home, 1 item" })
    )
    await user.click(
      screen.getByRole("button", { name: "Options for Kidney beans" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Not always at home" })
    )
    await waitFor(() => expect(removeBasic).toHaveBeenCalledWith(50))
  })

  it("shows the range and the item count in the header", async () => {
    renderShop()
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent(
      "Sat, Oct 31 to Fri, Nov 6"
    )
    expect(screen.getByTestId("shop-count")).toHaveTextContent(
      "2 items · 0 ticked"
    )
  })

  // F7-AC1
  it("lists beans and onions in their sections, used in the batch with its badge", async () => {
    const user = userEvent.setup()
    renderShop()
    await screen.findByText("Onion")

    const produce = section("Produce")
    expect(within(produce).getByText("Onion")).toBeInTheDocument()
    expect(within(produce).getByText("3 pcs")).toBeInTheDocument()
    const cans = section("Cans & jars")
    expect(within(cans).getByText("Kidney beans")).toBeInTheDocument()
    expect(within(cans).getByText("600 g")).toBeInTheDocument()
    // Walk order.
    const headings = screen
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent)
    expect(headings).toEqual([
      expect.stringContaining("Produce"),
      expect.stringContaining("Cans & jars"),
    ])

    await user.click(
      within(cans).getByRole("button", { name: "Where Kidney beans is used" })
    )
    const use = await within(cans).findByTestId("shop-used-in")
    expect(use).toHaveTextContent(/Chili · Sun/)
    expect(use).toHaveTextContent("Nov 1")
    await waitFor(() =>
      expect(use.querySelector("[data-batch-badge]")).toHaveTextContent(
        "Cook × 6"
      )
    )
  })

  // F7-AC2 (the refetch and reload are covered by e2e/shop.spec.ts)
  it("moves an item to another section from the row menu", async () => {
    const user = userEvent.setup()
    vi.mocked(getFood).mockResolvedValue({
      id: 51,
      kind: "leaf",
      shop_section: "produce",
      shop_section_source: "auto",
    } as never)
    vi.mocked(setShopSection).mockResolvedValue({} as never)
    renderShop()
    await screen.findByText("Onion")

    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    expect(
      screen.getByRole("menuitemradio", { name: "Produce" })
    ).toHaveAttribute("aria-checked", "true")
    await user.click(screen.getByRole("menuitemradio", { name: "Frozen" }))
    expect(setShopSection).toHaveBeenCalledWith(51, "frozen")
  })

  it("says where a moved item went and Undo puts an automatic section back", async () => {
    const user = userEvent.setup()
    vi.mocked(getFood).mockResolvedValue({
      id: 51,
      kind: "leaf",
      shop_section: "produce",
      shop_section_source: "auto",
    } as never)
    vi.mocked(setShopSection).mockResolvedValue({} as never)
    renderShop()
    await screen.findByText("Onion")

    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    await waitFor(() => expect(getFood).toHaveBeenCalledWith(51))
    await user.click(screen.getByRole("menuitemradio", { name: "Frozen" }))
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Onion moved to Frozen",
        expect.objectContaining({
          action: expect.objectContaining({ label: "Undo" }),
        })
      )
    )
    const [, options] = toastMock.mock.calls[0] as [
      string,
      { action: { onClick: () => void } },
    ]
    options.action.onClick()
    await waitFor(() =>
      expect(setShopSection).toHaveBeenLastCalledWith(51, null)
    )
  })

  it("Undo puts a section the user chose back", async () => {
    const user = userEvent.setup()
    vi.mocked(getFood).mockResolvedValue({
      id: 51,
      kind: "leaf",
      shop_section: "produce",
      shop_section_source: "user",
    } as never)
    vi.mocked(setShopSection).mockResolvedValue({} as never)
    renderShop()
    await screen.findByText("Onion")

    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    await screen.findByRole("menuitem", { name: "Reset to automatic" })
    await user.click(screen.getByRole("menuitemradio", { name: "Frozen" }))
    await waitFor(() => expect(toastMock).toHaveBeenCalled())
    const [, options] = toastMock.mock.calls[0] as [
      string,
      { action: { onClick: () => void } },
    ]
    options.action.onClick()
    await waitFor(() =>
      expect(setShopSection).toHaveBeenLastCalledWith(51, "produce")
    )
  })

  it("offers Reset to automatic only for a section the user chose", async () => {
    const user = userEvent.setup()
    vi.mocked(getFood).mockResolvedValue({
      id: 51,
      kind: "leaf",
      shop_section: "produce",
      shop_section_source: "user",
    } as never)
    vi.mocked(setShopSection).mockResolvedValue({} as never)
    renderShop()
    await screen.findByText("Onion")

    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    await user.click(
      await screen.findByRole("menuitem", { name: "Reset to automatic" })
    )
    expect(setShopSection).toHaveBeenCalledWith(51, null)
  })

  it("has no Reset to automatic for an automatic section", async () => {
    const user = userEvent.setup()
    vi.mocked(getFood).mockResolvedValue({
      id: 51,
      kind: "leaf",
      shop_section: "produce",
      shop_section_source: "auto",
    } as never)
    renderShop()
    await screen.findByText("Onion")
    await user.click(screen.getByRole("button", { name: "Options for Onion" }))
    await waitFor(() => expect(getFood).toHaveBeenCalledWith(51))
    expect(
      screen.queryByRole("menuitem", { name: "Reset to automatic" })
    ).toBeNull()
  })

  // F7-AC3
  it("anchors the presets on the viewed window; Next window shifts by 7 days", async () => {
    const user = userEvent.setup()
    const { onRangeChange } = renderShop({
      ...mockShoppingList,
      range: { ...mockShoppingList.range, from: "2026-11-02" },
    })
    await user.click(await screen.findByTestId("shop-range"))

    const thisWindow = screen.getByRole("button", { name: /This window/ })
    // The default range starts today, so no preset is active yet.
    expect(thisWindow).toHaveAttribute("aria-pressed", "false")
    await user.click(screen.getByRole("button", { name: /Next window/ }))
    expect(onRangeChange).toHaveBeenCalledWith({
      from: "2026-11-07",
      to: "2026-11-13",
    })
  })

  it("marks the active preset and applies a custom range", async () => {
    const user = userEvent.setup()
    const { onRangeChange } = renderShop()
    await user.click(await screen.findByTestId("shop-range"))
    expect(screen.getByRole("button", { name: /This window/ })).toHaveAttribute(
      "aria-pressed",
      "true"
    )

    const from = screen.getByLabelText("From")
    await user.clear(from)
    await user.type(from, "2026-11-02")
    await user.click(screen.getByRole("button", { name: "Show list" }))
    expect(onRangeChange).toHaveBeenCalledWith({
      from: "2026-11-02",
      to: "2026-11-06",
    })
  })

  it("caps a custom range at 366 days, as the API does", async () => {
    const user = userEvent.setup()
    renderShop()
    await user.click(await screen.findByTestId("shop-range"))

    const from = screen.getByLabelText("From")
    const to = screen.getByLabelText("To")
    expect(to).toHaveAttribute("max", "2027-11-01")
    expect(from).toHaveAttribute("min", "2025-11-05")

    await user.clear(to)
    await user.type(to, "2027-11-02")
    expect(screen.getByRole("button", { name: "Show list" })).toBeDisabled()
    await user.clear(to)
    await user.type(to, "2027-11-01")
    expect(screen.getByRole("button", { name: "Show list" })).toBeEnabled()
  })

  it("keeps each date of the title on one line", async () => {
    renderShop()
    const heading = await screen.findByRole("heading", { level: 1 })
    // No-break spaces inside each date; the line may break only at "to".
    expect(heading.textContent).toBe("Sat, Oct 31 to Fri, Nov 6")
  })

  // F7-AC4
  it("persists ticks per range, updates the count and sinks ticked rows", async () => {
    const user = userEvent.setup()
    const twoOnions: ShoppingList = {
      ...mockShoppingList,
      sections: [
        {
          section: "produce",
          items: [
            mockShoppingList.sections[0].items[0],
            {
              ...mockShoppingList.sections[0].items[0],
              food_id: 52,
              name: "Garlic",
            },
          ],
        },
        mockShoppingList.sections[1],
      ],
      count: 3,
    }
    renderShop(twoOnions)
    await screen.findByText("Onion")

    await user.click(screen.getByRole("checkbox", { name: /Onion/ }))
    expect(localStorage.getItem(STORAGE_KEY)).toBe("[51]")
    expect(screen.getByTestId("shop-count")).toHaveTextContent(
      "3 items · 1 ticked"
    )
    const rows = within(section("Produce")).getAllByTestId("shop-row")
    expect(rows.map((r) => r.dataset.foodId)).toEqual(["52", "51"])
    expect(row("Onion")).toHaveAttribute("data-ticked", "true")
    expect(within(row("Onion")).getByText("Onion")).toHaveClass("line-through")
  })

  it("restores ticks for the range from localStorage, ignoring ids no longer listed", async () => {
    localStorage.setItem(STORAGE_KEY, "[50, 999]")
    renderShop()
    expect(
      await screen.findByRole("checkbox", { name: /Kidney beans/ })
    ).toBeChecked()
    expect(screen.getByRole("checkbox", { name: /Onion/ })).not.toBeChecked()
    expect(screen.getByTestId("shop-count")).toHaveTextContent(
      "2 items · 1 ticked"
    )
  })

  it("says All done when everything is ticked, and Clear ticked unticks with undo", async () => {
    const user = userEvent.setup()
    localStorage.setItem(STORAGE_KEY, "[50, 51]")
    renderShop()
    expect(await screen.findByTestId("shop-all-done")).toHaveTextContent(
      "All done. 2 items bought."
    )

    await user.click(screen.getByRole("button", { name: "Clear ticked" }))
    expect(localStorage.getItem(STORAGE_KEY)).toBe("[]")
    expect(screen.queryByTestId("shop-all-done")).toBeNull()
    expect(screen.queryByRole("button", { name: "Clear ticked" })).toBeNull()

    const [, options] = toastMock.mock.calls[0] as [
      string,
      { action: { onClick: () => void } },
    ]
    options.action.onClick()
    await waitFor(() =>
      expect(screen.getByRole("checkbox", { name: /Onion/ })).toBeChecked()
    )
  })

  // F7-AC5 (page part; the text itself is unit-tested in CopyAsText.test.ts)
  it("copies the list as text", async () => {
    const user = userEvent.setup()
    const writeText = vi
      .spyOn(navigator.clipboard, "writeText")
      .mockResolvedValue()
    renderShop()
    await user.click(
      await screen.findByRole("button", { name: "Copy as text" })
    )
    expect(writeText).toHaveBeenCalledWith(
      "Produce\n- Onion, 3 pcs\n\nCans & jars\n- Kidney beans, 600 g"
    )
    expect(toastMock.success).toHaveBeenCalledWith("List copied")
  })

  it("switches to in-store mode with larger rows and actions at the bottom", async () => {
    const user = userEvent.setup()
    renderShop()
    const toggle = await screen.findByRole("button", { name: "In-store mode" })
    await user.click(toggle)
    expect(toggle).toHaveAttribute("aria-pressed", "true")
    expect(screen.getByText("Onion").closest("label")).toHaveClass("min-h-14")
    await user.click(
      screen.getByRole("button", { name: "Leave in-store mode" })
    )
    expect(toggle).toHaveAttribute("aria-pressed", "false")
  })

  it("keeps the screen on while in-store mode is on", async () => {
    const release = vi.fn().mockResolvedValue(undefined)
    const request = vi.fn().mockResolvedValue({ released: false, release })
    Object.defineProperty(navigator, "wakeLock", {
      value: { request },
      configurable: true,
    })
    try {
      const user = userEvent.setup()
      renderShop()
      const toggle = await screen.findByRole("button", {
        name: "In-store mode",
      })
      expect(request).not.toHaveBeenCalled()

      await user.click(toggle)
      expect(request).toHaveBeenCalledWith("screen")
      await waitFor(() => expect(release).not.toHaveBeenCalled())

      await user.click(
        screen.getByRole("button", { name: "Leave in-store mode" })
      )
      await waitFor(() => expect(release).toHaveBeenCalledTimes(1))
    } finally {
      delete (navigator as { wakeLock?: unknown }).wakeLock
    }
  })

  it("sends an empty range to the plan", async () => {
    renderShop({ ...mockShoppingList, sections: [], count: 0 })
    expect(
      await screen.findByText("Plan this window to see what to buy")
    ).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "Go to plan" })).toHaveAttribute(
      "href",
      "/plan?start=2026-10-31"
    )
    expect(screen.getByTestId("shop-count")).toHaveTextContent("0 items")
  })

  // Plan redesign D1/D3: every planned meal counts, there is no draft
  // toggle and no draft mark.
  it("lists every planned meal without a draft toggle or mark", async () => {
    renderShop()
    await screen.findByText("Onion")
    expect(getShoppingList).toHaveBeenCalledWith(undefined)
    expect(screen.queryByRole("switch")).toBeNull()
    expect(screen.queryByTestId("draft-tag")).toBeNull()
  })

  // Ticks of items no longer on the list survive.
  it("keeps saved ticks of items not on the list when ticking and clearing", async () => {
    const user = userEvent.setup()
    localStorage.setItem(STORAGE_KEY, "[999]")
    renderShop()
    await user.click(await screen.findByRole("checkbox", { name: /Onion/ }))
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual([999, 51])
    await user.click(screen.getByRole("checkbox", { name: /Onion/ }))
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual([999])

    await user.click(screen.getByRole("checkbox", { name: /Onion/ }))
    await user.click(screen.getByRole("button", { name: "Clear ticked" }))
    expect(localStorage.getItem(STORAGE_KEY)).toBe("[]")
    const undo = toastMock.mock.calls.at(-1)?.[1]?.action as {
      onClick: () => void
    }
    act(() => undo.onClick())
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual([999, 51])
  })

  it("offers a retry when the list fails to load", async () => {
    vi.mocked(getShoppingList).mockRejectedValue(new Error("down"))
    renderWithRouter(<ShopPage onRangeChange={vi.fn()} />)
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The shopping list didn't load"
    )
    expect(
      screen.getByRole("button", { name: "Try again" })
    ).toBeInTheDocument()
  })

  it("names a refused range and keeps the range picker to choose another", async () => {
    const user = userEvent.setup()
    vi.mocked(getShoppingList).mockRejectedValue(
      new ApiError(400, "error.date_range_too_large")
    )
    const onRangeChange = vi.fn()
    renderWithRouter(
      <ShopPage
        range={{ from: "2026-01-01", to: "2027-06-30" }}
        onRangeChange={onRangeChange}
      />
    )
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "That range is longer than a year. Pick a shorter one."
    )
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull()

    await user.click(await screen.findByTestId("shop-range"))
    await user.click(screen.getByRole("button", { name: /This window/ }))
    expect(onRangeChange).toHaveBeenCalledWith({
      from: "2026-10-31",
      to: "2026-11-06",
    })
  })
})

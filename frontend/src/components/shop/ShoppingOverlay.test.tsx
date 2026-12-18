import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { mockKitchen, mockPlan, mockShoppingList } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/shopping", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/shopping")>()),
  getShoppingList: vi.fn(),
}))
vi.mock("@/lib/api/plan", () => ({ getPlan: vi.fn() }))
vi.mock("@/lib/api/kitchen", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/kitchen")>()),
  getKitchen: vi.fn(),
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { getKitchen } from "@/lib/api/kitchen"
import { getPlan } from "@/lib/api/plan"
import { getShoppingList } from "@/lib/api/shopping"

import { ShoppingOverlay } from "./ShoppingOverlay"

const range = { from: "2026-10-31", to: "2026-11-06" }

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(getShoppingList).mockResolvedValue(mockShoppingList)
  vi.mocked(getPlan).mockResolvedValue(mockPlan)
  vi.mocked(getKitchen).mockResolvedValue(mockKitchen)
})

describe("ShoppingOverlay", () => {
  it("lists the window's ingredients, names their dishes on hover and copies the list", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    })
    renderWithRouter(<ShoppingOverlay range={range} open onClose={vi.fn()} />)
    const onion = (await screen.findByText("Onion")).closest("label")!
    expect(onion.getAttribute("data-tip")).toBe("Onion|For Chili")
    expect(getShoppingList).toHaveBeenCalledWith(range)
    expect(screen.getByRole("link", { name: "Open in Shop" })).toHaveAttribute(
      "href",
      "/shop?from=2026-10-31&to=2026-11-06"
    )

    await userEvent.click(screen.getByTestId("shopping-copy"))
    await waitFor(() => expect(writeText).toHaveBeenCalled())
    expect(writeText.mock.calls[0][0]).toContain("Onion")
    expect(toastMock.success).toHaveBeenCalledWith("List copied")
  })

  it("copies over plain HTTP, where there is no navigator.clipboard", async () => {
    Object.defineProperty(navigator, "clipboard", {
      value: undefined,
      configurable: true,
    })
    let copied = ""
    Object.defineProperty(document, "execCommand", {
      value: vi.fn(() => {
        copied = (document.activeElement as HTMLTextAreaElement).value
        return true
      }),
      configurable: true,
    })
    renderWithRouter(<ShoppingOverlay range={range} open onClose={vi.fn()} />)
    await userEvent.click(await screen.findByTestId("shopping-copy"))
    await waitFor(() =>
      expect(toastMock.success).toHaveBeenCalledWith("List copied")
    )
    expect(copied).toContain("Onion")
    expect(toastMock.error).not.toHaveBeenCalled()
    Reflect.deleteProperty(document, "execCommand")
  })
})

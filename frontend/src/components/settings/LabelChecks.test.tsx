import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { mockChickenBreast } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/foods", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/foods")>()),
  listLabelChecks: vi.fn(),
  setAllergens: vi.fn(),
}))

import { listLabelChecks, setAllergens, type LabelCheck } from "@/lib/api/foods"

import { LabelChecks } from "./LabelChecks"

const recipes = (...names: string[]) =>
  names.map((name, i) => ({ id: 100 + i, name }))

const ketchup: LabelCheck = {
  food_id: 7,
  name: "Ketchup",
  allergens: ["celery"],
  recipes: recipes("Burger", "Meatloaf", "Fries", "Hot dogs", "Currywurst"),
}
const sausage: LabelCheck = {
  food_id: 8,
  name: "Bratwurst",
  allergens: ["dairy", "celery"],
  recipes: recipes("Currywurst"),
}

/** The server's list: an answered ingredient is no longer on it. */
function serve(items: LabelCheck[]) {
  vi.mocked(listLabelChecks).mockResolvedValue({ items })
}

async function openList() {
  const user = userEvent.setup()
  renderWithRouter(<LabelChecks />)
  await user.click(await screen.findByTestId("label-checks"))
  const sheet = await screen.findByTestId("label-checks-sheet")
  const answer = (group: string, name: string) =>
    within(within(sheet).getByRole("group", { name: group })).getByRole(
      "button",
      { name }
    )
  return { user, sheet, answer }
}

describe("LabelChecks", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    serve([ketchup, sausage])
    vi.mocked(setAllergens).mockResolvedValue(mockChickenBreast)
  })

  it("counts the ingredients and names what they could contain", async () => {
    renderWithRouter(<LabelChecks />)
    expect(await screen.findByTestId("label-checks")).toHaveTextContent(
      "2 ingredients in your recipes could contain celery or dairy. Check the labels."
    )
  })

  it("says nothing at all when nothing is open", async () => {
    serve([])
    const { container } = renderWithRouter(<LabelChecks />)
    await waitFor(() => expect(listLabelChecks).toHaveBeenCalled())
    await waitFor(() => expect(container).toHaveTextContent(/^$/))
  })

  it("says when the list cannot be loaded, instead of looking done", async () => {
    vi.mocked(listLabelChecks).mockRejectedValue(new Error("offline"))
    renderWithRouter(<LabelChecks />)
    expect(
      await screen.findByText(
        "Plantry couldn't check which labels you should read."
      )
    ).toBeInTheDocument()
    serve([ketchup])
    await userEvent.click(screen.getByRole("button", { name: "Try again" }))
    expect(await screen.findByTestId("label-checks")).toBeInTheDocument()
  })

  it("lists each ingredient with its open allergens and its recipes", async () => {
    const { sheet } = await openList()
    const rows = within(sheet).getAllByRole("listitem")
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveTextContent(
      "In Burger, Meatloaf, Fries, and 2 more recipes"
    )
    expect(
      within(rows[1])
        .getAllByRole("group")
        .map((g) => g.getAttribute("aria-label"))
    ).toEqual(["Bratwurst: dairy", "Bratwurst: celery"])
    expect(sheet).toHaveTextContent("always read the label")
    expect(sheet).not.toHaveTextContent(/safe|free of/i)
  })

  it("keeps an answered row, to change it or take it back", async () => {
    const { user, answer } = await openList()
    serve([sausage])

    await user.click(answer("Ketchup: celery", "Contains"))
    expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: true })
    await waitFor(() => expect(listLabelChecks).toHaveBeenCalledTimes(2))
    expect(answer("Ketchup: celery", "Contains")).toHaveAttribute(
      "aria-pressed",
      "true"
    )

    await user.click(answer("Ketchup: celery", "Doesn't contain"))
    await waitFor(() =>
      expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: false })
    )
    expect(answer("Ketchup: celery", "Doesn't contain")).toHaveAttribute(
      "aria-pressed",
      "true"
    )
    expect(answer("Ketchup: celery", "Contains")).toHaveAttribute(
      "aria-pressed",
      "false"
    )

    await user.click(answer("Ketchup: celery", "Doesn't contain"))
    await waitFor(() =>
      expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: null })
    )
    expect(answer("Ketchup: celery", "Doesn't contain")).toHaveAttribute(
      "aria-pressed",
      "false"
    )
  })

  it("goes back to the stored answer when a save fails", async () => {
    const { user, answer } = await openList()
    await user.click(answer("Bratwurst: dairy", "Contains"))
    await waitFor(() => expect(setAllergens).toHaveBeenCalledTimes(1))
    vi.mocked(setAllergens).mockRejectedValue(new Error("offline"))
    await user.click(answer("Bratwurst: dairy", "Doesn't contain"))
    await waitFor(() =>
      expect(answer("Bratwurst: dairy", "Contains")).toHaveAttribute(
        "aria-pressed",
        "true"
      )
    )
    expect(answer("Bratwurst: dairy", "Doesn't contain")).toHaveAttribute(
      "aria-pressed",
      "false"
    )
  })

  it("starts from what is still open the next time, focus on the line", async () => {
    const { user, answer } = await openList()
    serve([sausage])
    await user.click(answer("Ketchup: celery", "Contains"))
    await waitFor(() => expect(listLabelChecks).toHaveBeenCalledTimes(2))
    await user.click(screen.getByRole("button", { name: "Close" }))
    const line = await screen.findByTestId("label-checks")
    await waitFor(() => expect(line).toHaveFocus())
    expect(line).toHaveTextContent("1 ingredient in your recipes")
    await user.click(line)
    expect(
      within(screen.getByTestId("label-checks-sheet")).getAllByRole("listitem")
    ).toHaveLength(1)
  })
})

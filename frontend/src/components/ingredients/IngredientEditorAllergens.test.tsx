import { beforeEach, describe, expect, test, vi } from "vitest"
import { act, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { ApiError } from "@/lib/api/client"
import type { LeafFood } from "@/lib/api/foods"
import { Toaster } from "@/components/ui/sonner"
import { mockChickenBreast } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/foods", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/foods")>()),
  createFood: vi.fn(),
  updateFood: vi.fn(),
  setAllergens: vi.fn(),
  setNoCook: vi.fn(),
  refetchFood: vi.fn(),
  listPortions: vi.fn().mockResolvedValue({ items: [] }),
}))
vi.mock("@/lib/api/profile", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/profile")>()),
  getProfile: vi.fn(),
}))
vi.mock("./LookupPanel", () => ({
  LookupPanel: ({ onSelect }: { onSelect: (c: object) => void }) => (
    <button
      type="button"
      onClick={() =>
        onSelect({ name: "Ketchup", source: "off", barcode: "4000000000017" })
      }
    >
      Scanned
    </button>
  ),
}))
vi.mock("@/components/images/ImageField", () => ({
  ImageField: () => <div data-testid="image-field" />,
}))

import {
  createFood,
  refetchFood,
  setAllergens,
  setNoCook,
  updateFood,
} from "@/lib/api/foods"
import { getProfile } from "@/lib/api/profile"
import { IngredientEditor } from "./IngredientEditor"

/** Dairy is the user's word, lactose follows from it, gluten is in a name. */
const ketchup: LeafFood = {
  ...mockChickenBreast,
  id: 7,
  name: "Ketchup",
  allergens: [
    { code: "dairy", holds: true, source: "user" },
    { code: "lactose", holds: true, source: "user" },
    { code: "gluten", holds: true, source: "detected" },
  ],
  allergen_words: { dairy: true },
  allergens_in_name: ["gluten"],
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(updateFood).mockResolvedValue(ketchup)
  vi.mocked(setAllergens).mockResolvedValue(ketchup)
  vi.mocked(createFood).mockResolvedValue({ ...ketchup, id: 55 })
  vi.mocked(getProfile).mockResolvedValue({
    restriction_allergens: { Sellerie: ["celery"], "no pork": [] },
  } as never)
})

/** Renders the form to the end, the profile included. Its first render is slow,
 *  and otherwise it runs on the clock of the first find. */
const open = (ui: React.ReactElement) =>
  act(async () => {
    renderWithRouter(ui)
  })

const field = (name: string) => screen.findByRole("combobox", { name })
const rows = () =>
  within(screen.getByTestId("allergen-fields"))
    .getAllByRole("combobox")
    .map((r) => r.getAttribute("data-testid")!.replace("allergen-", ""))

async function choose(name: string, option: string) {
  const user = userEvent.setup()
  await user.click(await field(name))
  await user.click(await screen.findByRole("option", { name: option }))
}
const click = (name: string) =>
  userEvent.click(screen.getByRole("button", { name }))

describe("IngredientEditor allergens", () => {
  test("starts from the user's words, not from what follows from them", async () => {
    await open(<IngredientEditor ingredient={ketchup} />)

    const celery = await field("celery")
    expect(celery).toHaveTextContent("Automatic")
    expect(celery).toHaveAccessibleDescription("Nothing found in the name")
    expect(await field("dairy")).toHaveTextContent("Contains")
    expect(await field("dairy")).toHaveAccessibleDescription("Set by you")
    expect(await field("lactose")).toHaveTextContent("Automatic")
    expect(await field("lactose")).toHaveAccessibleDescription(
      "Contains, because you set dairy"
    )
    expect(await field("gluten")).toHaveAccessibleDescription(
      "Contains, going by the name"
    )
    // The household's allergy first, then what the ingredient contains.
    expect(rows()).toEqual(["celery", "dairy", "lactose", "gluten"])
  })

  test("lactose follows dairy while it is edited, and no row moves", async () => {
    await open(<IngredientEditor ingredient={ketchup} />)

    await screen.findByTestId("allergen-celery")
    await choose("dairy", "Doesn't contain")
    expect(await field("lactose")).toHaveAccessibleDescription(
      "Doesn't contain, because you set dairy"
    )
    await choose("dairy", "Automatic")
    expect(await field("dairy")).toHaveAccessibleDescription(
      "Nothing found in the name"
    )
    expect(await field("lactose")).toHaveAccessibleDescription(
      "Nothing found in the name"
    )
    expect(rows()).toEqual(["celery", "dairy", "lactose", "gluten"])
  })

  test("sends only what changed, null for a word taken back", async () => {
    const onSuccess = vi.fn()
    await open(<IngredientEditor ingredient={ketchup} onSuccess={onSuccess} />)
    await screen.findByTestId("allergen-celery")
    await choose("celery", "Contains")
    await choose("dairy", "Automatic")
    await click("Save")

    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenCalledExactlyOnceWith(7, {
      celery: true,
      dairy: null,
    })
    expect(vi.mocked(updateFood).mock.calls[0][1]).not.toHaveProperty(
      "allergens"
    )
  })

  test("sends nothing when no allergen changed", async () => {
    const onSuccess = vi.fn()
    await open(<IngredientEditor ingredient={ketchup} onSuccess={onSuccess} />)
    await choose("dairy", "Doesn't contain")
    await choose("dairy", "Contains")
    await click("Save")
    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).not.toHaveBeenCalled()
  })

  test("the others wait behind a disclosure, which keeps what was set", async () => {
    await open(<IngredientEditor ingredient={ketchup} />)

    await screen.findByTestId("allergen-celery")
    expect(screen.queryByRole("combobox", { name: "egg" })).toBeNull()
    const more = screen.getByRole("button", { name: "More allergens" })
    expect(more).toHaveAttribute("aria-expanded", "false")
    await userEvent.click(more)
    expect(more).toHaveAttribute("aria-expanded", "true")
    expect(rows()).toHaveLength(13)

    const before = rows()
    await choose("egg", "Contains")
    expect(rows()).toEqual(before)
    await userEvent.click(more)
    expect(rows()).toEqual(["celery", "dairy", "lactose", "egg", "gluten"])
  })

  test("a changed name says it is read when saving", async () => {
    await open(<IngredientEditor ingredient={ketchup} />)
    await screen.findByTestId("allergen-celery")
    await userEvent.type(screen.getByLabelText("Name"), " mit Sellerie")
    expect(await field("gluten")).toHaveAccessibleDescription(
      "Plantry reads the name when you save"
    )
    expect(await field("dairy")).toHaveAccessibleDescription("Set by you")
  })

  test("a new ingredient gets its words after it was created", async () => {
    const onSuccess = vi.fn()
    await open(<IngredientEditor onSuccess={onSuccess} />)
    await userEvent.type(await screen.findByLabelText("Name"), "Ketchup")
    await choose("celery", "Contains")
    await click("Save")

    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenCalledExactlyOnceWith(55, { celery: true })
    expect(vi.mocked(createFood).mock.calls[0][0]).not.toHaveProperty(
      "allergens"
    )
  })

  test("Save and scan next keeps the words too", async () => {
    const onSavedNext = vi.fn()
    await open(<IngredientEditor onSavedNext={onSavedNext} />)
    await userEvent.click(await screen.findByText("Scanned"))
    await choose("celery", "Contains")
    await click("Save and scan next")
    await waitFor(() => expect(onSavedNext).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenCalledExactlyOnceWith(55, { celery: true })
  })

  test("a new ingredient saved without its words says so and is not done", async () => {
    vi.mocked(setAllergens).mockRejectedValue(new ApiError(500, "error.server"))
    const onSuccess = vi.fn()
    await open(
      <>
        <IngredientEditor onSuccess={onSuccess} />
        <Toaster />
      </>
    )
    await userEvent.type(await screen.findByLabelText("Name"), "Ketchup")
    await choose("celery", "Contains")
    await click("Save")

    expect(
      await screen.findByText(
        "Ketchup is saved, but without your allergens. Check them and save again."
      )
    ).toBeInTheDocument()
    expect(createFood).toHaveBeenCalledOnce()
    expect(onSuccess).not.toHaveBeenCalled()
  })

  test("a nutrition refresh keeps what is not saved, and only that", async () => {
    // Meanwhile soy was set and dairy taken back elsewhere.
    vi.mocked(refetchFood).mockResolvedValue({
      ...ketchup,
      kcal_100g: 99,
      allergen_words: { soy: true },
    })
    const onSuccess = vi.fn()
    await open(
      <IngredientEditor
        ingredient={{ ...ketchup, barcode: "4000000000017" }}
        onSuccess={onSuccess}
      />
    )
    await screen.findByTestId("allergen-celery")
    await choose("celery", "Contains")
    await click("Refresh nutrition")
    await waitFor(() =>
      expect(screen.getByLabelText("Calories (kcal)")).toHaveValue(99)
    )
    expect(await field("celery")).toHaveTextContent("Contains")
    expect(await field("dairy")).toHaveTextContent("Automatic")
    await click("Save")
    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenCalledExactlyOnceWith(7, { celery: true })
  })

  test("a product from the lookup keeps the allergens set before it", async () => {
    const onSuccess = vi.fn()
    await open(<IngredientEditor onSuccess={onSuccess} />)
    await choose("celery", "Contains")
    await userEvent.click(screen.getByText("Scanned"))
    expect(screen.getByLabelText("Name")).toHaveValue("Ketchup")
    expect(await field("celery")).toHaveTextContent("Contains")
    await click("Save")
    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenCalledExactlyOnceWith(55, { celery: true })
  })

  test("a failure after them leaves the allergens saved, and a change back counts", async () => {
    vi.mocked(setNoCook).mockRejectedValue(new ApiError(500, "error.server"))
    await open(<IngredientEditor ingredient={ketchup} />)
    await screen.findByTestId("allergen-celery")
    await choose("Needs no cooking", "Yes")
    await choose("celery", "Contains")
    await click("Save")

    await screen.findByRole("alert")
    expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: true })
    await choose("celery", "Automatic")
    await click("Save")
    await waitFor(() => expect(setAllergens).toHaveBeenCalledTimes(2))
    expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: null })
  })

  test("a new ingredient gets its allergens before the rest", async () => {
    vi.mocked(setNoCook).mockResolvedValue(ketchup)
    const onSuccess = vi.fn()
    await open(<IngredientEditor onSuccess={onSuccess} />)
    await userEvent.type(await screen.findByLabelText("Name"), "Ketchup")
    await choose("Needs no cooking", "Yes")
    await choose("celery", "Contains")
    await click("Save")
    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(vi.mocked(setAllergens).mock.invocationCallOrder[0]).toBeLessThan(
      vi.mocked(setNoCook).mock.invocationCallOrder[0]
    )
  })

  test("a failed change keeps the choice in the form and is sent again", async () => {
    vi.mocked(setAllergens).mockRejectedValueOnce(
      new ApiError(500, "error.server")
    )
    const onSuccess = vi.fn()
    await open(<IngredientEditor ingredient={ketchup} onSuccess={onSuccess} />)
    await screen.findByTestId("allergen-celery")
    await choose("celery", "Contains")
    await click("Save")

    expect(await screen.findByRole("alert")).toBeInTheDocument()
    expect(onSuccess).not.toHaveBeenCalled()
    expect(await field("celery")).toHaveTextContent("Contains")
    await click("Save")
    await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    expect(setAllergens).toHaveBeenLastCalledWith(7, { celery: true })
  })
})

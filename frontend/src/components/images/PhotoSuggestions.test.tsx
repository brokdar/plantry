import { screen, waitFor } from "@testing-library/react"
import { beforeEach, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import { searchPhotos } from "@/lib/api/photos"
import { renderWithRouter } from "@/test/render"

import { PhotoSuggestions } from "./PhotoSuggestions"

vi.mock("@/lib/api/photos", () => ({ searchPhotos: vi.fn() }))

const own = new Blob(["own"])
beforeEach(() => {
  vi.clearAllMocks()
  URL.createObjectURL = () => "blob:own"
  URL.revokeObjectURL = () => {}
})

function show(product: Blob | null | undefined, chosen: string | null) {
  renderWithRouter(
    <PhotoSuggestions
      words="Chickpeas"
      product={product}
      chosen={chosen}
      taking={null}
      onTake={() => {}}
      onTakeProduct={() => {}}
      onMore={() => {}}
    />
  )
}
const labels = () =>
  screen.getAllByRole("button").map((b) => b.getAttribute("aria-label"))

it("offers the product's photo and three from the web", async () => {
  vi.mocked(searchPhotos).mockResolvedValue({
    configured: true,
    photos: ["a", "b", "c", "d"].map((n) => ({
      url: `https://${n}.test/1.jpg`,
      thumb_url: `https://${n}.test/t.jpg`,
      site: `${n}.test`,
      width: 1500,
      height: 1000,
    })),
  })
  show(own, "https://b.test/1.jpg")
  expect(
    await screen.findByRole("button", { name: "Photo 2 from b.test" })
  ).toHaveAttribute("aria-pressed", "true")
  expect(labels()).toEqual([
    "Photo of the product",
    "Photo 1 from a.test",
    "Photo 2 from b.test",
    "Photo 3 from c.test",
    "More photos",
  ])
})

it.each([
  ["finds nothing", { configured: true, photos: [] }],
  ["is not set up", { configured: false, photos: [] }],
  ["fails", new ApiError(502, "error.photo.search_failed")],
])("when the search %s, only a way back remains", async (_, answer) => {
  const search = vi.mocked(searchPhotos)
  if (answer instanceof Error) search.mockRejectedValue(answer)
  else search.mockResolvedValue(answer)

  show(own, "product")
  await waitFor(() =>
    expect(screen.queryByTestId("photo-suggestions")).toBeNull()
  )
  expect(search).toHaveBeenCalledTimes(1)
  show(own, null) // the user took another photo
  await screen.findByTestId("photo-suggestions")
  await waitFor(() =>
    expect(labels()).toEqual(["Photo of the product", "More photos"])
  )
})

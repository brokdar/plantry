import { act, fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, expect, it, vi } from "vitest"

import { listFoods, type LeafFood } from "@/lib/api/foods"
import {
  deleteFoodImage,
  getStoredImage,
  uploadFoodImage,
} from "@/lib/api/images"
import { searchPhotos } from "@/lib/api/photos"
import { Toaster } from "@/components/ui/sonner"
import { mockChickenBreast } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

import { PhotoRound } from "./PhotoRound"

const page = (
  <>
    <PhotoRound />
    <Toaster />
  </>
)

vi.mock("@/lib/api/foods", async (original) => ({
  ...(await original<typeof import("@/lib/api/foods")>()),
  listFoods: vi.fn(),
}))
vi.mock("@/lib/api/photos", () => ({ searchPhotos: vi.fn() }))
vi.mock("@/lib/api/images", () => ({
  fetchFirstImage: vi.fn(async () => new Blob(["web"])),
  uploadFoodImage: vi.fn(async () => ({ image_path: "x" })),
  deleteFoodImage: vi.fn(async () => undefined),
  getStoredImage: vi.fn(async () => new Blob(["before"])),
}))
vi.mock("@/components/images/crop", async (original) => ({
  ...(await original<typeof import("@/components/images/crop")>()),
  cropMiddle: async (b: Blob) => b,
}))

const food = (id: number, name: string, image: string | null): LeafFood => ({
  ...mockChickenBreast,
  id,
  name,
  image_path: image,
})

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  vi.mocked(listFoods).mockResolvedValue({
    items: [
      food(1, "Almonds", "a.jpg"),
      food(2, "Beans 400 g", null),
      food(3, "Carrots", "c.jpg"),
    ],
    total: 3,
  })
  vi.mocked(searchPhotos).mockImplementation(async (q) => ({
    configured: true,
    photos: ["one", "two"].map((n) => ({
      url: `https://a.test/${q}-${n}.jpg`,
      thumb_url: `https://t.test/${n}`,
      site: `${n}.test`,
      width: 1500,
      height: 1000,
    })),
  }))
})

// Not user.click: the toast captures the pointer, which jsdom cannot.
const undo = async () =>
  fireEvent.click(await screen.findByRole("button", { name: "Undo" }))
const current = (name: string) => screen.findByRole("heading", { name })
const photo2 = () =>
  screen.findByRole("button", { name: "Photo 2 from two.test" })

it("goes from the ingredient without a photo through the others", async () => {
  const user = userEvent.setup()
  renderWithRouter(page)
  await current("Beans 400 g")
  await user.click(await photo2())
  await current("Almonds")
  expect(uploadFoodImage).toHaveBeenCalledWith(2, expect.any(Blob))
  // Searched without the pack size, and the next one ahead.
  expect(vi.mocked(searchPhotos).mock.calls.map(([q]) => q)).toEqual([
    "Beans",
    "Almonds",
    "Carrots",
  ])

  await photo2()
  await user.keyboard("1")
  await current("Carrots")
  expect(uploadFoodImage).toHaveBeenLastCalledWith(1, expect.any(Blob))
  await user.keyboard("{ArrowRight}")
  await current("All ingredients seen")
  expect(screen.getByText("2 photos replaced.")).toBeInTheDocument()
  expect(uploadFoodImage).toHaveBeenCalledTimes(2)

  await user.click(screen.getByRole("button", { name: "Start over" }))
  await current("Beans 400 g")
})

it("goes on where it was left", async () => {
  const user = userEvent.setup()
  const { unmount } = renderWithRouter(page)
  await user.click(await screen.findByRole("button", { name: /^Skip/ }))
  await current("Almonds")
  unmount()
  renderWithRouter(page)
  await current("Almonds")
})

it("Undo brings back the old photo, or none, and the ingredient", async () => {
  const user = userEvent.setup()
  renderWithRouter(page)
  await user.click(await photo2())
  await current("Almonds")
  await undo()
  await current("Beans 400 g")
  expect(deleteFoodImage).toHaveBeenCalledWith(2)

  await user.keyboard("{ArrowRight}")
  await current("Almonds")
  await user.click(await photo2())
  await current("Carrots")
  expect(getStoredImage).toHaveBeenCalledTimes(1)
  await undo()
  await current("Almonds")
  await waitFor(() => expect(uploadFoodImage).toHaveBeenCalledTimes(3))
  const [id, before] = vi.mocked(uploadFoodImage).mock.calls[2]
  expect(id).toBe(1)
  expect(await before.text()).toBe("before")
})

it("Undo during the next save shows the undone one again, also later", async () => {
  const user = userEvent.setup()
  const { unmount } = renderWithRouter(page)
  await user.click(await photo2())
  await current("Almonds")
  let stored = () => {}
  vi.mocked(uploadFoodImage).mockReturnValueOnce(
    new Promise((resolve) => (stored = () => resolve({ image_path: "x" })))
  )
  await user.click(await photo2())
  await waitFor(() => expect(uploadFoodImage).toHaveBeenCalledTimes(2))
  await undo()
  await current("Beans 400 g")
  await act(async () => stored())
  await screen.findByText("New photo for Almonds.")
  await current("Beans 400 g")

  unmount()
  renderWithRouter(page)
  await current("Beans 400 g")
  await user.keyboard("{ArrowRight}")
  await current("Carrots") // Almonds is done
})

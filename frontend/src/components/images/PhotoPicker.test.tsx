import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useEffect } from "react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import { fetchFirstImage } from "@/lib/api/images"
import { searchPhotos, type WebPhoto } from "@/lib/api/photos"
import { renderWithRouter } from "@/test/render"

import { PhotoPicker } from "./PhotoPicker"

vi.mock("@/lib/api/photos", () => ({ searchPhotos: vi.fn() }))
vi.mock("@/lib/api/images", () => ({ fetchFirstImage: vi.fn() }))
// jsdom loads no images: the frame reports its area at once, and the "crop"
// is the text of the blob in the frame.
vi.mock("./PhotoCropper", () => ({
  PhotoCropper: ({
    src,
    onArea,
  }: {
    src: string
    onArea: (a: object) => void
  }) => {
    // Once per photo, like the real frame.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    useEffect(() => onArea({}), [])
    return <div data-testid="frame">{src}</div>
  },
}))
vi.mock("./crop", () => ({ renderCrop: async (src: string) => src }))

const photo = (n: string): WebPhoto => ({
  url: `https://a.test/${n}.jpg`,
  thumb_url: `https://t.test/${n}`,
  site: `${n}.test`,
  width: 1500,
  height: 1000,
})

let blobs: Map<Blob, string>
beforeEach(() => {
  vi.clearAllMocks()
  blobs = new Map()
  vi.mocked(searchPhotos).mockResolvedValue({
    configured: true,
    photos: [photo("one"), photo("two")],
  })
  vi.mocked(fetchFirstImage).mockImplementation(async ([url]) => {
    const b = new Blob([url!])
    blobs.set(b, url!)
    return b
  })
  URL.createObjectURL = (b) => blobs.get(b as Blob) ?? (b as File).name
  URL.revokeObjectURL = () => {}
})

function open(props: Partial<React.ComponentProps<typeof PhotoPicker>> = {}) {
  const onPick = vi.fn().mockResolvedValue(undefined)
  const onClose = vi.fn()
  renderWithRouter(
    <PhotoPicker
      open
      name="Chickpeas"
      aspect={4 / 3}
      onPick={onPick}
      onClose={onClose}
      {...props}
    />
  )
  return { onPick, onClose, user: userEvent.setup() }
}
const use = () => screen.findByRole("button", { name: "Use this photo" })

describe("PhotoPicker", () => {
  it("searches the name and offers the best photo at once", async () => {
    const { onPick, onClose, user } = open()
    expect(await screen.findByTestId("frame")).toHaveTextContent("one.jpg")
    expect(searchPhotos).toHaveBeenCalledWith("Chickpeas", "en")

    await user.click(await use())
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(onPick).toHaveBeenCalledWith("https://a.test/one.jpg")
  })

  it("takes the photo that was clicked", async () => {
    const { onPick, user } = open()
    const two = await screen.findByRole("button", {
      name: "Photo 2 from two.test",
    })
    await user.click(two)
    expect(two).toHaveAttribute("aria-pressed", "true")
    await waitFor(() =>
      expect(screen.getByTestId("frame")).toHaveTextContent("two.jpg")
    )
    await user.click(await use())
    expect(onPick).toHaveBeenCalledWith("https://a.test/two.jpg")
  })

  it("keeps the crop when the chosen photo is clicked again", async () => {
    const { onPick, user } = open()
    await screen.findByTestId("frame")
    await user.click(
      screen.getByRole("button", { name: "Photo 1 from one.test" })
    )
    await user.click(await use())
    expect(onPick).toHaveBeenCalledWith("https://a.test/one.jpg")
  })

  it("searches the same words again after a failure", async () => {
    vi.mocked(searchPhotos).mockRejectedValueOnce(
      new ApiError(502, "error.photo.search_failed")
    )
    const { user } = open()
    await screen.findByText(/try again/i)
    await user.click(screen.getByRole("button", { name: "Search" }))
    expect(await screen.findByTestId("frame")).toHaveTextContent("one.jpg")
  })

  it("loads the original first, then its preview", async () => {
    open()
    await screen.findByTestId("frame")
    expect(fetchFirstImage).toHaveBeenCalledWith([
      "https://a.test/one.jpg",
      "https://t.test/one",
    ])
  })

  it("says so when a photo cannot be loaded at all", async () => {
    vi.mocked(fetchFirstImage).mockRejectedValue(
      new ApiError(502, "error.image.url_fetch_failed")
    )
    open()
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This photo cannot be loaded"
    )
    expect(await use()).toBeDisabled()
  })

  it("searches other words on Enter", async () => {
    const { user } = open()
    const box = await screen.findByRole("searchbox")
    await user.clear(box)
    await user.type(box, "Hummus{Enter}")
    await waitFor(() =>
      expect(searchPhotos).toHaveBeenLastCalledWith("Hummus", "en")
    )
    expect(searchPhotos).toHaveBeenCalledTimes(2)
  })

  it("takes a pasted link and a pasted photo", async () => {
    open()
    await screen.findByTestId("frame")
    const paste = (files: File[], text: string) =>
      fireEvent.paste(document.body, {
        clipboardData: { files, getData: () => text },
      })

    paste([], "https://b.test/link.png")
    await waitFor(() =>
      expect(screen.getByTestId("frame")).toHaveTextContent("link.png")
    )
    paste([new File(["x"], "mine.png", { type: "image/png" })], "")
    await waitFor(() =>
      expect(screen.getByTestId("frame")).toHaveTextContent("mine.png")
    )
  })

  it("still takes an own photo without a search server", async () => {
    vi.mocked(searchPhotos).mockResolvedValue({ configured: false, photos: [] })
    const { onPick, user } = open()
    expect(
      await screen.findByText(/photo search is not set up/i)
    ).toBeInTheDocument()
    await user.upload(
      screen.getByLabelText("Upload"),
      new File(["x"], "mine.jpg", { type: "image/jpeg" })
    )
    await user.click(await use())
    expect(onPick).toHaveBeenCalledWith("mine.jpg")
  })

  it("stays open when saving fails", async () => {
    const { onClose, user } = open({
      onPick: vi.fn().mockRejectedValue(new ApiError(500, "error.server")),
    })
    await screen.findByTestId("frame")
    await user.click(await use())
    await waitFor(async () => expect(await use()).toBeEnabled())
    expect(onClose).not.toHaveBeenCalled()
  })
})

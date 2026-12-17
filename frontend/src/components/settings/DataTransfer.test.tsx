import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import i18n from "@/lib/i18n"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/data", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/data")>()),
  importData: vi.fn(),
  getImportStatus: vi.fn(),
}))

import { getImportStatus, importData } from "@/lib/api/data"

import { DataTransferRows } from "./DataTransfer"

const copy = () =>
  new File([new Uint8Array(2_500_000)], "plantry-2026-12-17.zip", {
    type: "application/zip",
  })

async function chooseCopy() {
  const user = userEvent.setup()
  const reload = vi.fn()
  renderWithRouter(<DataTransferRows reload={reload} />)
  await user.upload(await screen.findByTestId("data-import-file"), copy())
  return { user, reload }
}

describe("DataTransferRows", () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await i18n.changeLanguage("en")
  })

  it("links the export download", async () => {
    renderWithRouter(<DataTransferRows />)
    expect(
      await screen.findByRole("link", { name: /download copy/i })
    ).toHaveAttribute("href", "/api/data/export")
  })

  it("asks first, names what this server keeps, then waits for the restart and reloads", async () => {
    vi.mocked(importData).mockResolvedValue({ id: "x", state: "pending" })
    vi.mocked(getImportStatus)
      .mockRejectedValueOnce(new ApiError(0, "error.network")) // restarting
      .mockResolvedValueOnce({ id: "x", state: "pending" })
      .mockResolvedValue({ id: "x", state: "done" })
    const { user, reload } = await chooseCopy()

    const dialog = await screen.findByTestId("data-import-dialog")
    expect(dialog).toHaveTextContent("plantry-2026-12-17.zip (2.5 MB)")
    expect(dialog).toHaveTextContent("API keys")
    expect(dialog).toHaveTextContent("error log and problem reports")
    expect(importData).not.toHaveBeenCalled()

    await user.click(screen.getByTestId("data-import-confirm"))
    await waitFor(() => expect(reload).toHaveBeenCalledOnce(), {
      timeout: 4000,
    })
    expect(importData).toHaveBeenCalledWith(expect.any(File))
    expect(getImportStatus).toHaveBeenCalledTimes(3)
  })

  it("says the data is unchanged when the server could not apply the copy", async () => {
    vi.mocked(importData).mockResolvedValue({ id: "x", state: "pending" })
    vi.mocked(getImportStatus).mockResolvedValue({ id: "x", state: "failed" })
    const { user, reload } = await chooseCopy()
    await user.click(await screen.findByTestId("data-import-confirm"))
    expect(
      await screen.findByText(
        "The copy could not be applied. Your data is unchanged.",
        undefined,
        { timeout: 3000 }
      )
    ).toBeInTheDocument()
    expect(reload).not.toHaveBeenCalled()
  })

  it("shows why a file was refused", async () => {
    vi.mocked(importData).mockRejectedValue(
      new ApiError(400, "error.data_import.invalid")
    )
    const { user } = await chooseCopy()
    await user.click(await screen.findByTestId("data-import-confirm"))
    expect(
      await screen.findByText("This file is not a Plantry copy.")
    ).toBeInTheDocument()
    expect(getImportStatus).not.toHaveBeenCalled()
  })

  it("names a small copy's size in kB", async () => {
    const user = userEvent.setup()
    renderWithRouter(<DataTransferRows reload={vi.fn()} />)
    await user.upload(
      await screen.findByTestId("data-import-file"),
      new File([new Uint8Array(49_717)], "small.zip", {
        type: "application/zip",
      })
    )
    expect(await screen.findByTestId("data-import-dialog")).toHaveTextContent(
      "small.zip (50 kB)"
    )
  })

  it("cancel closes without uploading", async () => {
    const { user } = await chooseCopy()
    await user.click(await screen.findByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(screen.queryByTestId("data-import-dialog")).toBeNull()
    )
    expect(importData).not.toHaveBeenCalled()
  })
})

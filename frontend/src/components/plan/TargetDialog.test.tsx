import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"

import { TargetDialog, type TargetMode } from "./TargetDialog"

vi.mock("@/lib/dates", async (orig) => ({
  ...(await orig<typeof import("@/lib/dates")>()),
  todayISO: () => "2026-11-01",
}))

function renderGrid(mode: TargetMode) {
  const board = buildBoard(mockPlan, i18n)
  const from = board.days
    .flatMap((d) => d.cells)
    .find((c) => c.key === "2026-11-01|3")!
  const onChoose = vi.fn()
  const onClose = vi.fn()
  render(
    <TargetDialog
      board={board}
      cell={from}
      mode={mode}
      where={() => "Sun Dinner"}
      onClose={onClose}
      onChoose={onChoose}
    />
  )
  const target = (key: string) =>
    screen
      .getAllByTestId("target-cell")
      .find((b) => b.dataset.targetKey === key)!
  return { from, onChoose, onClose, target }
}

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("TargetDialog", () => {
  it("shows the week as a 7×3 grid and moves onto a taken slot (a swap)", async () => {
    const { from, onChoose, onClose, target } = renderGrid("move")
    expect(screen.getAllByTestId("target-cell")).toHaveLength(21)
    const taken = target("2026-11-02|3")
    expect(taken).toBeEnabled()
    await userEvent.click(taken)
    expect(onChoose).toHaveBeenCalledWith(
      from,
      expect.objectContaining({ key: "2026-11-02|3" })
    )
    expect(onClose).toHaveBeenCalled()
  })

  it("keeps the meal's own slot and past days off", () => {
    const { target } = renderGrid("move")
    expect(target("2026-11-01|3")).toBeDisabled()
    expect(target("2026-10-31|3")).toBeDisabled()
  })

  it("copies only to a free slot", () => {
    const { target } = renderGrid("copy")
    expect(target("2026-11-02|3")).toBeDisabled()
    expect(target("2026-11-02|1")).toBeEnabled()
  })
})

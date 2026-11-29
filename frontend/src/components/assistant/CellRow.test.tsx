import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { groupRows } from "@/lib/assistant/cells"
import i18n from "@/lib/i18n"
import { mockCellState, mockChangeCell } from "@/test/fixtures"

import { CellRow } from "./CellRow"

const win = { start: "2026-11-23", end: "2026-11-29" }
const slotKeys = new Map([[2, "slot.lunch"]])

function row(
  cells = [mockChangeCell({ date: "2026-11-24", key: "2026-11-24|3" })],
  props: Partial<React.ComponentProps<typeof CellRow>> = {}
) {
  const handlers = { onJump: vi.fn(), onKeep: vi.fn(), onUndo: vi.fn() }
  render(
    <CellRow
      group={groupRows({ cells })[0]}
      window={win}
      slotKeys={slotKeys}
      state={null}
      keepable
      undoable
      {...handlers}
      {...props}
    />
  )
  return handlers
}

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("CellRow", () => {
  it("shows the chip, the diff and named Keep and Undo", () => {
    row()
    expect(screen.getByTestId("assistant-cell-chip")).toHaveTextContent(
      "Tue 24 · Dinner"
    )
    expect(
      screen.getByRole("button", {
        name: "Show Tuesday, November 24, dinner on the board",
      })
    ).toBeInTheDocument()
    expect(screen.getByTestId("assistant-cell-diff")).toHaveTextContent(
      "Lentil curry → Chili sin carne"
    )
    expect(
      screen.getByRole("button", { name: "Keep Tuesday dinner" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("button", {
        name: "Undo Tuesday dinner: Lentil curry → Chili sin carne",
      })
    ).toBeInTheDocument()
  })

  it("jumps, keeps and undoes", async () => {
    const user = userEvent.setup()
    const h = row()
    await user.click(screen.getByTestId("assistant-cell-chip"))
    expect(h.onJump).toHaveBeenCalledWith(
      expect.objectContaining({ key: "2026-11-24|3" })
    )
    await user.click(screen.getByTestId("assistant-cell-keep"))
    expect(h.onKeep).toHaveBeenCalledTimes(1)
    await user.click(screen.getByTestId("assistant-cell-undo"))
    expect(h.onUndo).toHaveBeenCalledTimes(1)
  })

  it("names the other cells of a linked group on the one Undo", () => {
    row([
      mockChangeCell({ date: "2026-11-24", key: "2026-11-24|3" }),
      mockChangeCell({
        date: "2026-11-25",
        key: "2026-11-25|2",
        slot_id: 2,
        slot_key: "slot.lunch",
        before: mockCellState("Dal"),
        after: mockCellState("Lentil curry"),
      }),
    ])
    expect(screen.getAllByTestId("assistant-cell-chip")).toHaveLength(2)
    expect(screen.getAllByTestId("assistant-cell-undo")).toHaveLength(1)
    expect(screen.getByTestId("assistant-cell-undo")).toHaveTextContent(
      "Undo, also Wed lunch"
    )
  })

  it("shows Undoing… and disables the buttons while it runs", () => {
    row(undefined, { state: "undoing" })
    expect(screen.getByTestId("assistant-cell-undo")).toBeDisabled()
    expect(screen.getByTestId("assistant-cell-undo")).toHaveTextContent(
      "Undoing…"
    )
    expect(screen.queryByTestId("assistant-cell-keep")).toBeNull()
  })

  it("an undone group reads muted and struck, without actions", () => {
    row(undefined, { state: "undone" })
    expect(screen.getByTestId("assistant-cell-diff")).toHaveClass(
      "line-through",
      "text-ink-muted"
    )
    expect(screen.getByText("Undone")).toBeInTheDocument()
    expect(screen.queryByTestId("assistant-cell-undo")).toBeNull()
  })

  it("409 stale and confirmed come per group, and the server state counts", () => {
    row(undefined, { state: "stale" })
    expect(screen.getByTestId("assistant-cell-stale")).toBeInTheDocument()
    expect(screen.queryByTestId("assistant-cell-undo")).toBeNull()
  })

  it("puts the short state caption beside the chip and the diff on its own row", () => {
    row(undefined, { state: "stale" })
    expect(screen.getByTestId("assistant-cell-stale")).toHaveTextContent(
      /^Changed since$/
    )
    const chip = screen.getByTestId("assistant-cell-chip")
    const diff = screen.getByTestId("assistant-cell-diff")
    expect(chip.parentElement).toContainElement(
      screen.getByTestId("assistant-cell-stale")
    )
    expect(chip.parentElement).not.toContainElement(diff)
  })

  it("shows no caption when the header says the state", () => {
    row(undefined, { state: "stale", hideState: true })
    expect(screen.queryByTestId("assistant-cell-stale")).toBeNull()
  })

  it("takes a confirmed group from the server without a line state", () => {
    row([mockChangeCell({ state: "confirmed" })])
    expect(screen.getByTestId("assistant-cell-blocked")).toBeInTheDocument()
    expect(screen.queryByTestId("assistant-cell-undo")).toBeNull()
  })

  it("hides Keep when the turn is no longer the latest", () => {
    row(undefined, { keepable: false })
    expect(screen.queryByTestId("assistant-cell-keep")).toBeNull()
    expect(screen.getByTestId("assistant-cell-undo")).toBeInTheDocument()
  })
})

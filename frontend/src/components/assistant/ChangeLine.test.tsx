import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import "@/lib/i18n"
import { mockChange, mockChangeCell } from "@/test/fixtures"

import { ChangeLine } from "./ChangeLine"

const ops = ["Gurke", "Reis", "Dal", "Brot", "Tee"].map((food) => ({
  op: "add",
  food,
  date: "2026-11-03",
}))

describe("ChangeLine", () => {
  it("shows three ops and expands to the full list", async () => {
    const user = userEvent.setup()
    render(
      <ChangeLine
        change={mockChange({
          text_key: "apply_changes",
          params: { count: 5, ops },
        })}
        state={null}
        onUndo={vi.fn()}
      />
    )
    const text = screen.getByTestId("assistant-change-text")
    expect(text).toHaveTextContent("add Dal (Tuesday)")
    expect(text).not.toHaveTextContent("Brot")
    const more = screen.getByTestId("assistant-change-more")
    expect(more).toHaveTextContent("+2 more")
    expect(more).toHaveAttribute("aria-expanded", "false")

    await user.click(more)
    expect(text).toHaveTextContent("add Brot (Tuesday); add Tee (Tuesday)")
    expect(more).toHaveAttribute("aria-expanded", "true")
    expect(more).toHaveTextContent("show less")

    await user.click(more)
    expect(text).not.toHaveTextContent("Brot")
  })

  it("has no toggle for three ops or fewer", () => {
    render(
      <ChangeLine
        change={mockChange({
          text_key: "apply_changes",
          params: { count: 3, ops: ops.slice(0, 3) },
        })}
        state={null}
        onUndo={vi.fn()}
      />
    )
    expect(screen.queryByTestId("assistant-change-more")).toBeNull()
  })
})

describe("ChangeLine with cells", () => {
  const cells = (over: Partial<import("./ChangeLine").CellsContext> = {}) => ({
    window: { start: "2026-11-23", end: "2026-11-29" },
    slotKeys: new Map([[3, "slot.dinner"]]),
    groupStates: {},
    keepable: () => true,
    onJump: vi.fn(),
    onKeep: vi.fn(),
    onUndoGroup: vi.fn(),
    ...over,
  })

  it("lists a row per group, Undo all in the header, and a week label for another week", () => {
    render(
      <ChangeLine
        change={mockChange({
          cells: [
            mockChangeCell({ key: "a", date: "2026-11-24", group: 1 }),
            mockChangeCell({ key: "b", date: "2026-12-02", group: 2 }),
          ],
        })}
        state={null}
        onUndo={vi.fn()}
        cells={cells()}
      />
    )
    expect(screen.getAllByTestId("assistant-cell-row")).toHaveLength(2)
    expect(screen.getByTestId("assistant-change-undo")).toHaveTextContent(
      "Undo all"
    )
    // Only one row is outside the shown week: no label (the chip adds the month).
    expect(screen.queryByText("Week of Nov 30")).toBeNull()
    expect(screen.getByTestId("assistant-change-text")).toHaveTextContent(
      "Changed 2 meals"
    )
  })

  it("labels the week only when every cell is outside the shown window", () => {
    render(
      <ChangeLine
        change={mockChange({
          cells: [
            mockChangeCell({ key: "a", date: "2026-12-01", group: 1 }),
            mockChangeCell({ key: "b", date: "2026-12-02", group: 2 }),
          ],
        })}
        state={null}
        onUndo={vi.fn()}
        cells={cells()}
      />
    )
    expect(screen.getByText("Week of Nov 30")).toBeInTheDocument()
  })

  it("keeps the op chain for a change without cells", () => {
    render(
      <ChangeLine
        change={mockChange({
          text_key: "apply_changes",
          params: { count: 2, ops: ops.slice(0, 2) },
        })}
        state={null}
        onUndo={vi.fn()}
        cells={cells()}
      />
    )
    expect(screen.getByTestId("assistant-change-text")).toHaveTextContent(
      "2 changes: add Gurke (Tuesday); add Reis (Tuesday)"
    )
  })

  it("hides Undo all once every group is settled, and undoes per group", async () => {
    const onUndoGroup = vi.fn()
    const { rerender } = render(
      <ChangeLine
        change={mockChange({ cells: [mockChangeCell({ group: 1 })] })}
        state={null}
        onUndo={vi.fn()}
        cells={cells({ onUndoGroup })}
      />
    )
    await userEvent.click(screen.getByTestId("assistant-cell-undo"))
    expect(onUndoGroup).toHaveBeenCalledWith(
      5,
      expect.objectContaining({ group: 1 })
    )
    rerender(
      <ChangeLine
        change={mockChange({ cells: [mockChangeCell({ group: 1 })] })}
        state={null}
        onUndo={vi.fn()}
        cells={cells({ groupStates: { "5:1": "undone" } })}
      />
    )
    expect(screen.queryByTestId("assistant-change-undo")).toBeNull()
  })

  it("says a shared closed state once in the header, with no per-row caption and no Undo all", () => {
    render(
      <ChangeLine
        change={mockChange({
          cells: [
            mockChangeCell({ group: 1, key: "a" }),
            mockChangeCell({ group: 2, key: "b" }),
          ],
        })}
        state={null}
        onUndo={vi.fn()}
        cells={cells({ groupStates: { "5:1": "stale", "5:2": "stale" } })}
      />
    )
    expect(screen.getAllByTestId("assistant-change-stale")).toHaveLength(1)
    expect(screen.getByTestId("assistant-change-stale")).toHaveTextContent(
      "Changed since, so undo is no longer possible."
    )
    expect(screen.queryByTestId("assistant-cell-stale")).toBeNull()
    expect(screen.queryByTestId("assistant-change-undo")).toBeNull()
  })

  it("keeps the per-row Undone caption in a turn when every group was undone one by one", () => {
    render(
      <ChangeLine
        change={mockChange({
          cells: [
            mockChangeCell({ group: 1, key: "a" }),
            mockChangeCell({ group: 2, key: "b" }),
          ],
        })}
        state={null}
        onUndo={vi.fn()}
        hideUndoneLabel
        cells={cells({ groupStates: { "5:1": "undone", "5:2": "undone" } })}
      />
    )
    expect(screen.getAllByText("Undone")).toHaveLength(2)
  })

  it("keeps per-row captions when the groups differ", () => {
    render(
      <ChangeLine
        change={mockChange({
          cells: [
            mockChangeCell({ group: 1, key: "a" }),
            mockChangeCell({ group: 2, key: "b" }),
          ],
        })}
        state={null}
        onUndo={vi.fn()}
        cells={cells({ groupStates: { "5:1": "stale" } })}
      />
    )
    expect(screen.queryByTestId("assistant-change-stale")).toBeNull()
    expect(screen.getAllByTestId("assistant-cell-stale")).toHaveLength(1)
  })
})

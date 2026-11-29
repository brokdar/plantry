import { act, cleanup, render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { assistantStream } from "@/lib/stores/assistant-stream"
import {
  mockCellState,
  mockChangeCell,
  mockDraftPlan,
  mockPlan,
  mockSessionWithWarnings,
} from "@/test/fixtures"

import { PlateCell } from "./PlateCell"

function cell(key: string, plan = mockPlan): BoardCell {
  const found = buildBoard(plan, i18n)
    .days.flatMap((d) => d.cells)
    .find((c) => c.key === key)
  if (!found) throw new Error(key)
  return found
}

function renderCell(c: BoardCell, readOnly = false) {
  render(
    <PlateCell
      cell={c}
      layout="grid"
      readOnly={readOnly}
      dnd={false}
      onOpen={vi.fn()}
    />
  )
  return screen.getByTestId("plan-cell")
}

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("PlateCell", () => {
  it("draws the cook cell on the batch tint with a hairline border", () => {
    const button = renderCell(cell("2026-11-01|3"))
    expect(button.className).toMatch(/bg-batch-1-tint/)
    expect(button.className).toMatch(/border-line/)
    expect(button.className).not.toMatch(/border-dashed/)
    expect(screen.getByText("Cook × 6")).toBeInTheDocument()
    expect(screen.getByText("cook here")).toBeInTheDocument()
  })

  it("marks the cook cell of a recipe that needs a step before the day, not its leftovers", () => {
    const plan = {
      ...mockPlan,
      sessions: mockPlan.sessions.map((s) => ({
        ...s,
        prep_ahead: { kind: "marinate" as const },
      })),
    }
    renderCell(cell("2026-11-01|3", plan))
    expect(screen.getByTestId("prep-ahead")).toHaveTextContent(
      "Start the day before: marinate"
    )
    cleanup()
    renderCell(cell("2026-11-02|3", plan))
    expect(screen.queryByTestId("prep-ahead")).not.toBeInTheDocument()
  })

  it("shows no mark without a prep-ahead step", () => {
    renderCell(cell("2026-11-01|3"))
    expect(screen.queryByTestId("prep-ahead")).not.toBeInTheDocument()
  })

  it("keeps a leftover cell on the plain panel with its badge", () => {
    const button = renderCell(cell("2026-11-02|3"))
    expect(button.className).toMatch(/bg-panel/)
    expect(button.className).not.toMatch(/tint/)
    expect(screen.getByText("3/3")).toBeInTheDocument()
    expect(screen.getByText("leftover")).toBeInTheDocument()
  })

  it("shows No plate with its note, and a routine with its name", () => {
    const plan = {
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.date === "2026-11-03" && c.slot_id === 1
          ? { ...c, mode: "none" as const, note: "Hotel" }
          : c.date === "2026-11-04" && c.slot_id === 1
            ? { ...c, mode: "routine" as const, preset_name: "Oats" }
            : c
      ),
    }
    renderCell(cell("2026-11-03|1", plan))
    expect(screen.getByText("No plate")).not.toHaveClass("italic")
    expect(screen.getByText("Hotel")).toBeInTheDocument()
    cleanup()
    renderCell(cell("2026-11-04|1", plan))
    expect(screen.getByText("Routine · Oats")).toBeInTheDocument()
  })

  it("offers Add in an empty cell, except in a past window", () => {
    renderCell(cell("2026-11-03|2"))
    expect(screen.getByText("Add")).toBeInTheDocument()
    cleanup()
    renderCell(cell("2026-11-03|2"), true)
    expect(screen.queryByText("Add")).not.toBeInTheDocument()
  })

  it("fills its grid row and rises above the sticky meal column when focused", () => {
    const button = renderCell(cell("2026-11-02|3"))
    expect(button).toHaveClass("h-full")
    expect(button.closest("[data-cell-key]")).toHaveClass("focus-within:z-20")
  })

  it("draws a draft with a dashed border and no padlock", () => {
    const button = renderCell(cell("2026-11-02|3", mockDraftPlan))
    expect(button.className).toMatch(/border-dashed/)
    expect(screen.queryByTestId("cell-padlock")).not.toBeInTheDocument()
    cleanup()
    // A draft cook cell keeps its tint with a dashed border.
    const cook = renderCell(cell("2026-11-01|3", mockDraftPlan))
    expect(cook.className).toMatch(/bg-batch-1-tint/)
    expect(cook.className).toMatch(/border-dashed/)
  })

  it("draws a confirmed plate solid with a padlock", () => {
    const button = renderCell(cell("2026-11-03|3", mockDraftPlan))
    expect(button.className).not.toMatch(/border-dashed/)
    expect(screen.getByTestId("cell-padlock")).toBeInTheDocument()
  })

  it("offers Replace and Different side on a draft plate only", async () => {
    const onReplace = vi.fn()
    const onDifferentSide = vi.fn()
    const sided = {
      ...cell("2026-11-02|3", mockDraftPlan),
      sideComponentId: 77,
    }
    const props = { layout: "grid", dnd: false, onOpen: vi.fn() } as const
    render(
      <PlateCell
        {...props}
        cell={sided}
        readOnly={false}
        onReplace={onReplace}
        onDifferentSide={onDifferentSide}
      />
    )
    await userEvent.click(
      screen.getByRole("button", { name: "Something else" })
    )
    await userEvent.click(screen.getByRole("button", { name: "Change side" }))
    expect(onReplace).toHaveBeenCalledWith(sided)
    expect(onDifferentSide).toHaveBeenCalledWith(sided)
    cleanup()

    // Confirmed, or a past window: none.
    render(
      <PlateCell
        {...props}
        cell={cell("2026-11-03|3", mockDraftPlan)}
        readOnly={false}
        onReplace={onReplace}
        onDifferentSide={onDifferentSide}
      />
    )
    expect(screen.queryByTestId("cell-quick-actions")).not.toBeInTheDocument()
    cleanup()
    render(
      <PlateCell
        {...props}
        cell={sided}
        readOnly
        onReplace={onReplace}
        onDifferentSide={onDifferentSide}
      />
    )
    expect(screen.queryByTestId("cell-quick-actions")).not.toBeInTheDocument()
  })

  it("marks a cell that needs attention", () => {
    const plan = {
      ...mockPlan,
      sessions: [{ ...mockSessionWithWarnings, id: 7 }],
    }
    renderCell(cell("2026-11-02|2", plan))
    expect(screen.getByTestId("cell-warning")).toBeInTheDocument()
  })
})

describe("PlateCell changed mark", () => {
  function marked(patch: Parameters<typeof mockChangeCell>[0]): BoardCell {
    const rc = {
      ...mockChangeCell({ key: "2026-11-01|3", date: "2026-11-01", ...patch }),
      changeId: 5,
    }
    return buildBoard(mockPlan, i18n, new Map([[rc.key, rc]]))
      .days.flatMap((d) => d.cells)
      .find((c) => c.key === rc.key)!
  }

  it("shows History + was X with the old name struck, and no new colour", () => {
    const button = renderCell(marked({}))
    const mark = screen.getByTestId("cell-changed")
    expect(mark).toHaveTextContent("was Lentil curry")
    expect(mark.querySelector("svg")).not.toBeNull()
    expect(screen.getByText("Lentil curry")).toHaveClass("line-through")
    expect(mark).toHaveClass("text-ink-muted")
    expect(button.className).not.toMatch(/accent|success/)
    // The cell still holds no button inside the button.
    expect(button.querySelectorAll("button")).toHaveLength(0)
  })

  it("says New on a plate that was not there", () => {
    renderCell(marked({ before: mockCellState() }))
    expect(screen.getByTestId("cell-changed")).toHaveTextContent("New")
  })

  it("says Cooks here on a cook-only cell, with the food in the accessible name", () => {
    const c = marked({
      before: mockCellState(),
      after: {
        ...mockCellState(),
        foods: [{ name: "Chili", role: "batch" }],
      },
    })
    const button = renderCell(c)
    expect(screen.getByTestId("cell-changed")).toHaveTextContent("Cooks here")
    expect(button.getAttribute("aria-label")).toMatch(
      /Changed by the assistant: Chili is cooked here\.$/
    )
  })

  it("renders no mark for a blank change", () => {
    renderCell(marked({ before: mockCellState(), after: mockCellState() }))
    expect(screen.queryByTestId("cell-changed")).toBeNull()
  })

  it("keeps the label of an unchanged cell and adds the change to the accessible name", () => {
    expect(
      renderCell(cell("2026-11-01|3")).getAttribute("aria-label")
    ).not.toMatch(/assistant/)
    cleanup()
    expect(renderCell(marked({})).getAttribute("aria-label")).toMatch(
      /Changed by the assistant, was Lentil curry\.$/
    )
  })

  it("replays the pulse when a chip asks for it", async () => {
    const c = marked({})
    const button = renderCell(c)
    expect(button.parentElement).not.toHaveAttribute("data-pulse")
    act(() => assistantStream.pulseCell(c.key))
    await waitFor(() =>
      expect(button.parentElement).toHaveAttribute("data-pulse")
    )
    // Played once: the store forgets it, so a remount does not replay.
    expect(assistantStream.get().pulse).toBeNull()
  })
})

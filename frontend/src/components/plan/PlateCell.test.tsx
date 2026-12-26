import { act, cleanup, render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { deleteFeedback, putFeedback } from "@/lib/api/feedback"
import { setFoodFavorite } from "@/lib/api/foods"
import type { Plan } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { assistantStream } from "@/lib/stores/assistant-stream"
import { toast } from "@/lib/toast"
import {
  mockCellState,
  mockChangeCell,
  mockDraftPlan,
  mockPlan,
  mockSessionWithWarnings,
} from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { PlateCell } from "./PlateCell"

vi.mock("@/lib/api/foods", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/foods")>()),
  setFoodFavorite: vi.fn(() => Promise.resolve({})),
}))
vi.mock("@/lib/toast", () => ({ toast: vi.fn(), toastError: vi.fn() }))
vi.mock("@/lib/api/feedback", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/feedback")>()),
  putFeedback: vi.fn(() => Promise.resolve({})),
  deleteFeedback: vi.fn(() => Promise.resolve()),
}))

function cell(key: string, plan: Plan = mockPlan): BoardCell {
  const found = buildBoard(plan, i18n)
    .days.flatMap((d) => d.cells)
    .find((c) => c.key === key)
  if (!found) throw new Error(key)
  return found
}

function renderCell(c: BoardCell, readOnly = false) {
  const Wrapper = createHookWrapper()
  render(
    <Wrapper>
      <PlateCell
        cell={c}
        slotName="Dinner"
        readOnly={readOnly}
        dnd={false}
        onOpen={vi.fn()}
      />
    </Wrapper>
  )
  return screen.getByTestId("plan-cell")
}

/** The tile around the cell's button. */
const tileOf = (button: HTMLElement) =>
  button.closest("[data-cell-key]") as HTMLElement

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
})

describe("PlateCell", () => {
  it("shows the cook day of a batch as a solid badge with 1/N Cook", () => {
    const tile = tileOf(renderCell(cell("2026-11-01|3")))
    const badge = screen.getByTestId("tile-badge")
    expect(badge).toHaveAttribute("data-variant", "cook")
    expect(badge).toHaveTextContent("1/3 Cook")
    expect(badge.className).toMatch(/bg-batch-1/)
    expect(badge.getAttribute("data-tip")).toMatch(/^Cook day\|/)
    expect(tile).toHaveClass("h-[236px]")
  })

  it("shows a leftover as n/N without a word, its cook day in the tooltip", () => {
    renderCell(cell("2026-11-02|3"))
    const badge = screen.getByTestId("tile-badge")
    expect(badge).toHaveAttribute("data-variant", "leftover")
    expect(badge).toHaveTextContent(/^3\/3$/)
    expect(badge.getAttribute("data-tip")).toMatch(/^Leftover 3 of 3\|Cooked /)
  })

  it("writes a batch's quarter portions as a fraction in the tooltip", () => {
    renderCell(
      cell("2026-11-01|3", {
        ...mockPlan,
        sessions: mockPlan.sessions.map((s) => ({ ...s, portions: 3.25 })),
      })
    )
    expect(screen.getByTestId("tile-badge").getAttribute("data-tip")).toContain(
      "3¼ servings"
    )
  })

  it("names the badge to screen readers as an image with its full label", () => {
    renderCell(cell("2026-11-02|3"))
    expect(
      screen.getByRole("img", { name: "Leftover 3 of 3" })
    ).toHaveAttribute("data-testid", "tile-badge")
  })

  it("keeps the same size for no plate, routine and empty cells", () => {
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
    expect(tileOf(renderCell(cell("2026-11-03|1", plan)))).toHaveClass(
      "h-[236px]"
    )
    expect(screen.getByText("Not eating")).toBeInTheDocument()
    expect(screen.getByText("Hotel")).toBeInTheDocument()
    cleanup()
    expect(tileOf(renderCell(cell("2026-11-04|1", plan)))).toHaveClass(
      "h-[236px]"
    )
    expect(screen.getByText("Oats")).toBeInTheDocument()
    cleanup()
    expect(tileOf(renderCell(cell("2026-11-03|2")))).toHaveClass("h-[236px]")
    expect(screen.getByText("Choose a dish")).toBeInTheDocument()
    expect(screen.getByText("Nothing planned yet")).toBeInTheDocument()
  })

  it("offers no dish choice in a past window", () => {
    renderCell(cell("2026-11-03|2"), true)
    expect(screen.queryByText("Choose a dish")).not.toBeInTheDocument()
  })

  it("shows kcal and the macros in the bottom row", () => {
    const c = {
      ...cell("2026-11-01|3"),
      macros: { kcal: 612.4, protein: 31.2, carbs: 70, fat: 19.6 },
    }
    renderCell(c)
    const row = screen.getByTestId("tile-numbers")
    expect(row).toHaveTextContent("612 kcal")
    expect(row).toHaveTextContent("P 31")
    expect(row).toHaveTextContent("C 70")
    expect(row).toHaveTextContent("F 20")
  })

  it("draws an unpinned meal without a padlock and a pinned one with it", () => {
    renderCell(cell("2026-11-02|3", mockDraftPlan))
    expect(screen.queryByTestId("cell-padlock")).not.toBeInTheDocument()
    cleanup()
    renderCell(cell("2026-11-03|3", mockDraftPlan))
    expect(screen.getByTestId("cell-padlock").getAttribute("data-tip")).toBe(
      "Pinned|Stays when you re-plan or the assistant changes something."
    )
  })

  it("marks a cell that needs attention", () => {
    const plan = {
      ...mockPlan,
      sessions: [{ ...mockSessionWithWarnings, id: 7 }],
    }
    renderCell(cell("2026-11-02|2", plan))
    expect(screen.getByTestId("cell-warning")).toBeInTheDocument()
  })

  it("marks the cooking meal of a day with too many cooking times", () => {
    const plan: Plan = {
      ...mockPlan,
      issues: [
        {
          rule: "H2",
          code: "too_many_cook_occasions",
          severity: "violation",
          date: "2026-11-01",
          params: { count: 3, max: 2 },
        },
      ],
    }
    renderCell(cell("2026-11-01|3", plan))
    expect(screen.getByTestId("cell-warning")).toBeInTheDocument()
  })

  it("shows a kept rule in grey with its explanation, not as a warning", () => {
    const plan: Plan = {
      ...mockPlan,
      issues: [
        {
          rule: "H2",
          code: "too_many_cook_occasions",
          severity: "violation",
          date: "2026-11-01",
          params: { count: 3, max: 2 },
          accepted: true,
        },
      ],
    }
    const button = renderCell(cell("2026-11-01|3", plan))
    expect(screen.queryByTestId("cell-warning")).not.toBeInTheDocument()
    const mark = screen.getByTestId("cell-kept")
    expect(mark).toHaveAccessibleName("Kept on purpose")
    expect(mark).toHaveAttribute(
      "data-tip",
      "Kept on purpose|3 cooking occasions on this day; your limit is 2.|It no longer counts as needing attention."
    )
    expect(mark).not.toHaveClass("text-warning")
    expect(button).toHaveAccessibleName(/kept on purpose$/)
  })

  it("leaves a day's issue without a cause off the tile", () => {
    const plan: Plan = {
      ...mockPlan,
      issues: [
        {
          rule: "H9",
          code: "kcal_below_floor",
          severity: "violation",
          date: "2026-11-01",
          params: { kcal: 900, floor_kcal: 1500 },
        },
      ],
    }
    const c = cell("2026-11-01|3", plan)
    // The board still knows it (the detail and the attention count).
    expect(c.warnings.map((w) => w.code)).toContain("kcal_below_floor")
    renderCell(c)
    expect(screen.queryByTestId("cell-warning")).not.toBeInTheDocument()
  })

  it("carries the edit notice's outline while the notice is about it", () => {
    const Wrapper = createHookWrapper()
    render(
      <Wrapper>
        <PlateCell
          cell={cell("2026-11-01|3")}
          slotName="Dinner"
          readOnly={false}
          dnd={false}
          onOpen={vi.fn()}
          noticed
        />
      </Wrapper>
    )
    expect(tileOf(screen.getByTestId("plan-cell"))).toHaveAttribute(
      "data-edit-notice"
    )
  })

  it("sets a favourite from the pill and takes it back with Undo", async () => {
    const user = userEvent.setup()
    const c = cell("2026-11-01|3")
    renderCell(c)
    await user.click(screen.getByTestId("tile-fav"))
    expect(setFoodFavorite).toHaveBeenCalledWith(c.mainFoodId, true)
    await waitFor(() => expect(toast).toHaveBeenCalled())
    const [message, opts] = vi.mocked(toast).mock.calls[0]
    expect(message).toBe("Marked as favourite")
    const action = (opts as { action: { label: string; onClick: () => void } })
      .action
    expect(action.label).toBe("Undo")
    act(() => action.onClick())
    await waitFor(() =>
      expect(setFoodFavorite).toHaveBeenLastCalledWith(c.mainFoodId, false)
    )
  })

  it("rates a past meal from the pill", async () => {
    const user = userEvent.setup()
    const c = cell("2026-11-01|3")
    renderCell(c)
    await user.click(screen.getByTestId("tile-rate-loved"))
    expect(putFeedback).toHaveBeenCalledWith(c.plate!.id, { status: "loved" })
  })

  it("moves a given rating to the marker zone, where a click takes it back", async () => {
    const user = userEvent.setup()
    const c: BoardCell = { ...cell("2026-11-01|3"), rating: "loved" }
    renderCell(c)
    expect(screen.queryByTestId("tile-rate-loved")).not.toBeInTheDocument()
    const marker = screen.getByTestId("tile-rating")
    // 20 px to see; on touch a 44 px hit area (20 + 2 × 12).
    expect(marker).toHaveClass("size-5", "pointer-coarse:after:-inset-3")
    await user.click(marker)
    expect(deleteFeedback).toHaveBeenCalledWith(c.plate!.id)
  })

  it("keeps a set favourite visible and has no pill in a past window", () => {
    const c = { ...cell("2026-11-01|3"), favorite: true }
    renderCell(c)
    expect(screen.getByTestId("tile-quick")).toHaveClass("opacity-100")
    cleanup()
    renderCell(c, true)
    expect(screen.queryByTestId("tile-quick")).not.toBeInTheDocument()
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

  it("shows Assistant + was X with the old name struck, an outline, and no new colour (D18)", () => {
    const button = renderCell(marked({}))
    const mark = screen.getByTestId("cell-changed")
    expect(mark).toHaveTextContent("Assistant·was Lentil curry")
    expect(tileOf(button)).toHaveAttribute("data-assistant-changed")
    expect(mark.querySelector("svg")).not.toBeNull()
    expect(screen.getByText("Lentil curry")).toHaveClass("line-through")
    expect(mark).toHaveClass("text-ink-muted")
    expect(tileOf(button).className).not.toMatch(/accent|success/)
    // The tile's button holds no other button.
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
    const tile = tileOf(renderCell(c))
    expect(tile).not.toHaveAttribute("data-pulse")
    act(() => assistantStream.pulseCell(c.key))
    await waitFor(() => expect(tile).toHaveAttribute("data-pulse"))
    // Played once: the store forgets it, so a remount does not replay.
    expect(assistantStream.get().pulse).toBeNull()
  })
})

describe("PlateCell: a soft hint", () => {
  const extra = (accepted: boolean): Plan => ({
    ...mockPlan,
    soft: [
      {
        rule: "S9",
        code: "add_on_excess",
        severity: "soft",
        date: "2026-11-01",
        slot_id: 3,
        params: { name: "Apple", grams: 150, reason: "duplicates_main" },
        accepted,
      },
    ],
  })

  it("is a grey mark, lower than a warning, that explains itself", () => {
    const button = renderCell(cell("2026-11-01|3", extra(false)))
    const mark = screen.getByTestId("cell-hint")
    expect(mark).toHaveClass("text-ink-muted")
    expect(mark).not.toHaveClass("text-warning")
    expect(mark).toHaveAttribute(
      "data-tip",
      "Hint|Apple (150 g) is already in the main dish."
    )
    expect(mark).toHaveAccessibleName(
      "Hint Apple (150 g) is already in the main dish."
    )
    // No warning, no attention.
    expect(screen.queryByTestId("cell-warning")).not.toBeInTheDocument()
    expect(button).toHaveAccessibleName(/has a hint$/)
    expect(button).not.toHaveAccessibleName(/needs attention/)
  })

  it("is gone from the tile once kept", () => {
    const button = renderCell(cell("2026-11-01|3", extra(true)))
    expect(screen.queryByTestId("cell-hint")).not.toBeInTheDocument()
    expect(button).not.toHaveAccessibleName(/hint/)
  })
})

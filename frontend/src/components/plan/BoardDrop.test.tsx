import { act, render, waitFor } from "@testing-library/react"
import type { DragEndEvent, DragStartEvent } from "@dnd-kit/core"
import { beforeEach, describe, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { edited, mockPlan, mockPlate } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

// jsdom cannot drag: DndContext hands its onDragEnd to the test, which
// calls it with the events the sensors would produce.
const dnd = vi.hoisted(() => ({
  onDragEnd: null as null | ((e: DragEndEvent) => void),
  onDragStart: null as null | ((e: DragStartEvent) => void),
}))
vi.mock("@dnd-kit/core", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@dnd-kit/core")>()),
  DndContext: ({
    onDragEnd,
    onDragStart,
    children,
  }: {
    onDragEnd: (e: DragEndEvent) => void
    onDragStart: (e: DragStartEvent) => void
    children: React.ReactNode
  }) => {
    dnd.onDragEnd = onDragEnd
    dnd.onDragStart = onDragStart
    return children
  },
}))
vi.mock("@/lib/api/meal", () => ({
  movePlate: vi.fn(),
  copyPlate: vi.fn(),
  revertPlan: vi.fn(),
}))
vi.mock("@/lib/api/plan", () => ({ restorePlan: vi.fn() }))
vi.mock("@/lib/dates", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/dates")>()),
  todayISO: () => "2026-10-31",
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { copyPlate, movePlate } from "@/lib/api/meal"

import { BatchHighlightProvider } from "@/components/batch/BatchHighlightProvider"

import { Board } from "./Board"

const slotName = (id: number) => ["", "Breakfast", "Lunch", "Dinner"][id]
const board = buildBoard(mockPlan, i18n)
const cells = board.days.flatMap((d) => d.cells)
const cellAt = (key: string) => cells.find((c) => c.key === key)!

const SUNDAY_DINNER = "2026-11-01|3" // plate 1, cooks the batch
const MONDAY_LUNCH = "2026-11-02|2" // plate 2, taken
const MONDAY_BREAKFAST = "2026-11-02|1" // free

function drop(from: BoardCell, to: BoardCell) {
  act(() =>
    dnd.onDragEnd!({
      active: { data: { current: { cell: from } } },
      over: {
        data: { current: { cell: to } },
      },
    } as unknown as DragEndEvent)
  )
}

function renderBoard() {
  return render(
    <Board
      plan={mockPlan}
      slotName={slotName}
      board={board}
      targets={mockPlan.targets}
      label="Meal plan"
      onOpenCell={vi.fn()}
      onMarkNoPlate={vi.fn()}
    />,
    { wrapper: createHookWrapper() }
  )
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(movePlate).mockResolvedValue(
    edited({ plates: [mockPlate()], session_ids: [] })
  )
  vi.mocked(copyPlate).mockResolvedValue(
    edited({ plates: [mockPlate()], session_ids: [] })
  )
})

describe("Board drop", () => {
  it("a drop on an empty cell previews, moves and offers Undo", async () => {
    renderBoard()
    drop(cellAt(MONDAY_LUNCH), cellAt(MONDAY_BREAKFAST))
    await waitFor(() =>
      expect(movePlate).toHaveBeenCalledWith(
        2,
        { date: "2026-11-02", slot_id: 1, occupant: undefined },
        true
      )
    )
    await waitFor(() => expect(movePlate).toHaveBeenCalledTimes(2))
    expect(movePlate).toHaveBeenLastCalledWith(2, {
      date: "2026-11-02",
      slot_id: 1,
      occupant: undefined,
    })
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith("Meal moved", expect.anything())
    )
  })

  it("a drop on a taken cell swaps the two meals at once (D17)", async () => {
    renderBoard()
    drop(cellAt(SUNDAY_DINNER), cellAt(MONDAY_LUNCH))
    await waitFor(() =>
      expect(movePlate).toHaveBeenLastCalledWith(1, {
        date: "2026-11-02",
        slot_id: 2,
        occupant: "swap",
      })
    )
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith("Meals swapped", expect.anything())
    )
  })

  it("a drop with Ctrl held copies the meal to an empty cell (D17)", async () => {
    renderBoard()
    act(() =>
      dnd.onDragStart!({
        active: { data: { current: { cell: cellAt(MONDAY_LUNCH) } } },
        activatorEvent: new MouseEvent("pointerdown", { ctrlKey: true }),
      } as unknown as DragStartEvent)
    )
    drop(cellAt(MONDAY_LUNCH), cellAt(MONDAY_BREAKFAST))
    await waitFor(() =>
      expect(copyPlate).toHaveBeenCalledWith(
        2,
        [{ date: "2026-11-02", slot_id: 1 }],
        "fresh"
      )
    )
    expect(movePlate).not.toHaveBeenCalled()
    // Undo, as for every change.
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Meal copied",
        expect.objectContaining({ action: expect.anything() })
      )
    )
  })

  it("keeps the dragged meal's batch highlighted until the drop (D17)", () => {
    render(
      <BatchHighlightProvider>
        <Board
          plan={mockPlan}
          slotName={slotName}
          board={board}
          targets={mockPlan.targets}
          label="Meal plan"
          onOpenCell={vi.fn()}
          onMarkNoPlate={vi.fn()}
        />
      </BatchHighlightProvider>,
      { wrapper: createHookWrapper() }
    )
    const lit = () => document.querySelectorAll("[data-highlighted]").length
    expect(lit()).toBe(0)
    act(() =>
      dnd.onDragStart!({
        active: { data: { current: { cell: cellAt(SUNDAY_DINNER) } } },
        activatorEvent: new MouseEvent("pointerdown"),
      } as unknown as DragStartEvent)
    )
    expect(lit()).toBeGreaterThan(1)
    drop(cellAt(SUNDAY_DINNER), cellAt(SUNDAY_DINNER))
    expect(lit()).toBe(0)
  })

  it("a drop onto a No plate cell is refused before any request", () => {
    const none = { ...cellAt(MONDAY_BREAKFAST), mode: "none" as const }
    renderBoard()
    drop(cellAt(MONDAY_LUNCH), none)
    expect(toastMock.error).toHaveBeenCalled()
    expect(movePlate).not.toHaveBeenCalled()
  })
})

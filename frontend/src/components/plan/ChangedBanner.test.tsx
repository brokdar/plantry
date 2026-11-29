import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { undoChange } from "@/lib/api/ai"
import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { assistantStream } from "@/lib/stores/assistant-stream"
import { mockCellState, mockChangeCell, mockPlan } from "@/test/fixtures"

import { ChangedBanner } from "./ChangedBanner"

vi.mock("@/lib/api/ai", () => ({ undoChange: vi.fn() }))
vi.mock("@/lib/toast", () => ({ toastError: vi.fn(), toast: vi.fn() }))

function changedCell(
  patch: Partial<ReturnType<typeof mockChangeCell>> = {}
): BoardCell {
  const rc = {
    ...mockChangeCell({ key: "2026-11-01|3", date: "2026-11-01", ...patch }),
    changeId: 5,
  }
  return buildBoard(mockPlan, i18n, new Map([[rc.key, rc]]))
    .days.flatMap((d) => d.cells)
    .find((c) => c.key === rc.key)!
}

function renderBanner(cell: BoardCell) {
  const qc = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={qc}>
      <ChangedBanner cell={cell} />
    </QueryClientProvider>
  )
}

beforeEach(async () => {
  vi.clearAllMocks()
  assistantStream.clear()
  await i18n.changeLanguage("en")
})

describe("ChangedBanner", () => {
  it("renders nothing for an unchanged cell", () => {
    const cell = buildBoard(mockPlan, i18n)
      .days.flatMap((d) => d.cells)
      .find((c) => c.key === "2026-11-01|3")!
    renderBanner(cell)
    expect(screen.queryByTestId("plate-changed-banner")).toBeNull()
  })

  it("says what the plate was before", () => {
    renderBanner(changedCell())
    expect(screen.getByTestId("plate-changed-banner")).toHaveTextContent(
      "The assistant changed this plate. Before: Lentil curry."
    )
  })

  it("Keep marks the cell kept in the store, with no request", async () => {
    renderBanner(changedCell())
    await userEvent.click(screen.getByTestId("plate-changed-keep"))
    expect(assistantStream.get().kept.has("2026-11-01|3@5")).toBe(true)
    expect(undoChange).not.toHaveBeenCalled()
  })

  it("Undo undoes that cell's group only", async () => {
    vi.mocked(undoChange).mockResolvedValue({
      plate_ids: [],
      session_ids: [],
    })
    renderBanner(changedCell({ group: 2, before: mockCellState("Dal") }))
    await userEvent.click(screen.getByTestId("plate-changed-undo"))
    await waitFor(() =>
      expect(undoChange).toHaveBeenCalledWith(5, ["2026-11-01|3"])
    )
  })
})

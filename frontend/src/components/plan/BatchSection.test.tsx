import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { Plan } from "@/lib/api/plan"
import type { Session } from "@/lib/api/sessions"
import i18n from "@/lib/i18n"
import { ApiError } from "@/lib/api/client"
import {
  edited,
  mockPlan,
  mockPlate,
  mockRemovedBatch,
  mockSession,
  noIssues,
} from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/sessions", () => ({
  getLeftoverCells: vi.fn(),
  addLeftovers: vi.fn(),
  updateSession: vi.fn(),
  deleteSession: vi.fn(),
}))
vi.mock("@/lib/api/plan", () => ({ restorePlan: vi.fn() }))
vi.mock("@/lib/api/meal", () => ({ moveCook: vi.fn(), revertPlan: vi.fn() }))
// The fixtures are AC-1's 31 Oct - 6 Nov; "today" is the window's start.
vi.mock("@/lib/dates", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/dates")>()),
  todayISO: () => "2026-10-31",
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
const toastErrorMock = vi.hoisted(() => vi.fn())
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: toastErrorMock }))

import { moveCook } from "@/lib/api/meal"
import { restorePlan } from "@/lib/api/plan"
import {
  addLeftovers,
  deleteSession,
  getLeftoverCells,
  updateSession,
} from "@/lib/api/sessions"

import { BatchSection } from "./BatchSection"

const SLOTS: Record<number, string> = {
  1: "Breakfast",
  2: "Lunch",
  3: "Dinner",
}

/** A fresh Sunday-dinner Chili for two, not yet a batch. */
const single: Session = {
  ...mockSession,
  portions: 2,
  consumed: 2,
  links: [mockSession.links[0]],
  meals: 1,
}

async function renderSection(
  session: Session,
  componentId: number,
  opts: { freezing?: boolean; readOnly?: boolean; plan?: Plan } = {}
) {
  const onOpenCell = vi.fn()
  const onClose = vi.fn()
  renderWithRouter(
    <BatchSection
      session={session}
      componentId={componentId}
      colour={1}
      slotName={(id) => SLOTS[id]}
      freezing={opts.freezing ?? false}
      readOnly={opts.readOnly ?? false}
      plan={opts.plan}
      onOpenCell={onOpenCell}
      onClose={onClose}
    />
  )
  // RouterProvider renders asynchronously.
  if (!opts.readOnly) await screen.findByTestId("batch-section")
  return { onOpenCell, onClose }
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(getLeftoverCells).mockImplementation(async (_id, count) => ({
    cells: [
      { date: "2026-11-02", slot_id: 2 },
      { date: "2026-11-02", slot_id: 3 },
      { date: "2026-11-03", slot_id: 2 },
    ].slice(0, count),
  }))
  vi.mocked(addLeftovers).mockResolvedValue(noIssues(mockSession))
  vi.mocked(updateSession).mockResolvedValue(noIssues(mockSession))
  vi.mocked(deleteSession).mockResolvedValue(noIssues(mockRemovedBatch))
})

describe("BatchSection on a fresh single meal", () => {
  it("cooks as a batch of 3 meals with the suggested cells preselected", async () => {
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Meals" })
    )
    await waitFor(() => expect(getLeftoverCells).toHaveBeenCalledWith(7, 2))
    const boxes = await screen.findAllByRole("checkbox")
    expect(boxes).toHaveLength(2)
    boxes.forEach((b) => expect(b).toBeChecked())
    expect(screen.getByTestId("batch-coverage")).toHaveTextContent(
      "Covers Sun dinner, Mon lunch, Mon dinner"
    )

    await userEvent.click(screen.getByRole("button", { name: "Create batch" }))
    await waitFor(() =>
      expect(addLeftovers).toHaveBeenCalledWith(7, [
        { date: "2026-11-02", slot_id: 2 },
        { date: "2026-11-02", slot_id: 3 },
      ])
    )
  })

  it("leaves out an unticked cell", async () => {
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    await userEvent.click(
      await screen.findByRole("checkbox", { name: "Mon lunch" })
    )
    expect(screen.getByTestId("batch-coverage")).toHaveTextContent(
      "Covers Sun dinner"
    )
    expect(screen.getByRole("button", { name: "Create batch" })).toBeDisabled()
  })

  it("Meals follows the ticked cells: unticking one lowers it", async () => {
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Meals" })
    )
    const meals = screen.getByRole("group", { name: "Meals" })
    expect(meals).toHaveTextContent("3")
    await userEvent.click(
      await screen.findByRole("checkbox", { name: "Mon lunch" })
    )
    expect(meals).toHaveTextContent("2")
    expect(screen.getByTestId("batch-coverage")).toHaveTextContent(
      "Covers Sun dinner, Mon dinner"
    )
  })

  it("changing Meals keeps the user's unticks", async () => {
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Meals" })
    )
    await userEvent.click(
      await screen.findByRole("checkbox", { name: "Mon lunch" })
    )
    const meals = screen.getByRole("group", { name: "Meals" })
    expect(meals).toHaveTextContent("2")

    // + adds the next suggested cell; Mon lunch stays unticked.
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Meals" })
    )
    expect(meals).toHaveTextContent("3")
    expect(
      await screen.findByRole("checkbox", { name: "Tue lunch" })
    ).toBeChecked()
    expect(
      screen.getByRole("checkbox", { name: "Mon lunch" })
    ).not.toBeChecked()
    expect(screen.getByRole("checkbox", { name: "Mon dinner" })).toBeChecked()

    // − drops the last ticked cell; Mon lunch still stays unticked.
    await userEvent.click(
      screen.getByRole("button", { name: "Decrease Meals" })
    )
    expect(meals).toHaveTextContent("2")
    await waitFor(() =>
      expect(screen.queryByRole("checkbox", { name: "Tue lunch" })).toBeNull()
    )
    expect(
      screen.getByRole("checkbox", { name: "Mon lunch" })
    ).not.toBeChecked()
    expect(screen.getByRole("checkbox", { name: "Mon dinner" })).toBeChecked()
    await userEvent.click(screen.getByRole("button", { name: "Create batch" }))
    await waitFor(() =>
      expect(addLeftovers).toHaveBeenCalledWith(7, [
        { date: "2026-11-02", slot_id: 3 },
      ])
    )
  })

  it("+ asks for no more cells once the server has run out", async () => {
    vi.mocked(getLeftoverCells).mockImplementation(async (_id, count) => ({
      cells: [
        { date: "2026-11-02", slot_id: 2 },
        { date: "2026-11-02", slot_id: 3 },
      ].slice(0, count),
    }))
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    const increase = screen.getByRole("button", { name: "Increase Meals" })
    await userEvent.click(increase)
    await waitFor(() => expect(getLeftoverCells).toHaveBeenCalledWith(7, 2))
    // Asked for 3 cells, got 2: the server is out of free cells.
    await userEvent.click(increase)
    await waitFor(() => expect(getLeftoverCells).toHaveBeenCalledWith(7, 3))
    await screen.findByRole("checkbox", { name: "Mon dinner" })
    await userEvent.click(increase)
    expect(getLeftoverCells).not.toHaveBeenCalledWith(7, 4)
    expect(screen.getByRole("group", { name: "Meals" })).toHaveTextContent("3")
  })

  it("starts again from 2 meals after Cancel", async () => {
    await renderSection(single, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Meals" })
    )
    expect(screen.getByRole("group", { name: "Meals" })).toHaveTextContent("3")
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }))
    await userEvent.click(
      screen.getByRole("button", { name: "Cook as a batch" })
    )
    expect(screen.getByRole("group", { name: "Meals" })).toHaveTextContent("2")
  })

  it("is hidden in a past window", async () => {
    await renderSection(single, 9, { readOnly: true })
    expect(
      screen.queryByRole("button", { name: "Cook as a batch" })
    ).not.toBeInTheDocument()
  })
})

describe("BatchSection on the cook cell of a batch", () => {
  it("sets the portions and shows the spare ones", async () => {
    await renderSection({ ...mockSession, portions: 8, surplus: 2 }, 9)
    expect(screen.getByTestId("batch-coverage")).toHaveTextContent(
      "Covers Sun dinner, Mon lunch, Mon dinner · 2 spare"
    )
    expect(screen.getByText("Use by Wed, Nov 4")).toBeVisible()
    // While the edit is in flight the text follows the stepper live.
    vi.mocked(updateSession).mockReturnValue(new Promise(() => {}))
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Portions of Chili to cook" })
    )
    expect(screen.getByTestId("batch-coverage")).toHaveTextContent("3 spare")
    await waitFor(() =>
      expect(updateSession).toHaveBeenCalledWith(7, {
        portions: 9,
        frozen_portions: 0,
        note: null,
      })
    )
  })

  it("shows the freeze stepper only with freezing on", async () => {
    await renderSection(mockSession, 9)
    expect(
      screen.queryByRole("group", { name: "Portions of Chili to freeze" })
    ).not.toBeInTheDocument()
  })

  it.each([null, false])(
    "shows a hint instead of the stepper when freezable is %s",
    async (freezable) => {
      await renderSection({ ...mockSession, freezable }, 9, { freezing: true })
      expect(screen.getByTestId("batch-freeze-hint")).toHaveTextContent(
        "Mark this recipe as freezable to freeze portions."
      )
      expect(
        screen.queryByRole("group", { name: "Portions of Chili to freeze" })
      ).not.toBeInTheDocument()
    }
  )

  it("shows the stepper, no hint, for a freezable recipe", async () => {
    await renderSection(mockSession, 9, { freezing: true })
    expect(
      screen.getByRole("group", { name: "Portions of Chili to freeze" })
    ).toBeInTheDocument()
    expect(screen.queryByTestId("batch-freeze-hint")).not.toBeInTheDocument()
  })

  it("freezes portions when freezing is on", async () => {
    await renderSection({ ...mockSession, portions: 8 }, 9, { freezing: true })
    await userEvent.click(
      screen.getByRole("button", {
        name: "Increase Portions of Chili to freeze",
      })
    )
    await waitFor(() =>
      expect(updateSession).toHaveBeenCalledWith(7, {
        portions: 8,
        frozen_portions: 1,
        note: null,
      })
    )
  })

  it("asks before Remove batch, then closes the sheet and offers Undo", async () => {
    const { onClose } = await renderSection(mockSession, 9)
    await userEvent.click(
      screen.getByRole("button", { name: "Remove the Chili batch" })
    )
    const dialog = await screen.findByRole("dialog", {
      name: "Remove this batch?",
    })
    expect(dialog).toHaveTextContent("2 other plates")
    expect(deleteSession).not.toHaveBeenCalled()
    await userEvent.click(
      screen.getAllByRole("button", { name: "Remove batch" }).at(-1)!
    )
    await waitFor(() => expect(deleteSession).toHaveBeenCalledWith(7))
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    await waitFor(() => expect(toastMock).toHaveBeenCalled())
    const [message, opts] = toastMock.mock.calls.at(-1)!
    expect(message).toBe("Batch removed")
    ;(opts as { action: { onClick: () => void } }).action.onClick()
    await waitFor(() =>
      expect(restorePlan).toHaveBeenCalledWith(mockRemovedBatch.removed)
    )
  })
})

describe("BatchSection on a leftover", () => {
  it("says where it comes from and links its cook day (D8)", async () => {
    const { onOpenCell } = await renderSection(mockSession, 10)
    expect(screen.getByText("From Sun · Chili (2 of 3)")).toBeVisible()
    await userEvent.click(
      screen.getByRole("button", { name: "Go to the cook day (Sun Dinner)" })
    )
    expect(onOpenCell).toHaveBeenCalledWith("2026-11-01|3")
  })
})

describe("BatchSection: Cook on another day", () => {
  const sunday = mockSession
  const free = (name: string) => screen.findByRole("button", { name })

  it("is offered only with the board's plan", async () => {
    await renderSection(sunday, 9)
    expect(
      screen.queryByRole("button", { name: "Cook on another day" })
    ).not.toBeInTheDocument()
  })

  it("lists the cells before the first meal and moves the cook with one call", async () => {
    vi.mocked(moveCook).mockResolvedValue(
      edited({ plates: [mockPlate()], session_ids: [7] })
    )
    const { onClose } = await renderSection(sunday, 9, { plan: mockPlan })
    await userEvent.click(
      screen.getByRole("button", { name: "Cook on another day" })
    )
    const list = await screen.findByTestId("cell-list")
    // Only Saturday and Sunday's earlier meals come before the first meal.
    expect(
      within(list)
        .getAllByRole("button")
        .map((b) => b.textContent)
    ).toEqual([
      "Sat breakfast",
      "Sat lunch",
      "Sat dinner",
      "Sun breakfast",
      "Sun lunch",
    ])
    await userEvent.click(await free("Sat lunch"))
    await waitFor(() =>
      expect(moveCook).toHaveBeenCalledWith(7, {
        date: "2026-10-31",
        slot_id: 2,
      })
    )
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(toastMock).toHaveBeenCalledWith("Cooking moved", expect.anything())
  })

  it("shows the backend's refusal and keeps the dialog open", async () => {
    vi.mocked(moveCook).mockRejectedValue(
      new ApiError(400, "error.session.cook_after_meal")
    )
    const { onClose } = await renderSection(sunday, 9, { plan: mockPlan })
    await userEvent.click(
      screen.getByRole("button", { name: "Cook on another day" })
    )
    await userEvent.click(await free("Sat lunch"))
    await waitFor(() => expect(toastErrorMock).toHaveBeenCalled())
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByTestId("move-cook")).toBeInTheDocument()
  })
})

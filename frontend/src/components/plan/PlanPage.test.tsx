import { act, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { useState } from "react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { Plan } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import {
  mockPlan,
  edited,
  mockRemovedBatch,
  mockSessionWithWarnings,
  mockUndo,
  noIssues,
} from "@/test/fixtures"
import { assistantStream } from "@/lib/stores/assistant-stream"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/plan", () => ({
  getPlan: vi.fn(),
  clearPlan: vi.fn(),
  restorePlan: vi.fn(),
}))
vi.mock("@/lib/api/meal", () => ({
  getAlternatives: vi.fn(),
  setAway: vi.fn(),
  revertPlan: vi.fn(),
  getRegeneratePreview: vi.fn(),
}))
vi.mock("@/lib/api/availability", () => ({
  setAvailabilityOverride: vi.fn(),
  clearAvailabilityOverride: vi.fn(),
}))
vi.mock("@/lib/api/setup", () => ({
  getSetupStatus: vi.fn().mockResolvedValue({
    completed: true,
    recipe_count: 12,
    recipe_target: 10,
  }),
}))
vi.mock("@/lib/api/settings", () => ({
  listSettings: vi
    .fn()
    .mockResolvedValue({ items: [], cipher_available: true }),
}))
vi.mock("@/lib/api/foods", () => ({
  listFoods: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  listFoodMacros: vi.fn().mockResolvedValue({ foods: [] }),
  getFood: vi.fn(),
}))
vi.mock("@/lib/api/presets", () => ({
  getPresets: vi
    .fn()
    .mockResolvedValue({ items: [], total: 0, known_tags: [] }),
}))
const navigateMock = vi.hoisted(() => vi.fn())
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}))
// The assistant panel has its own tests; here only its opening matters.
vi.mock("@/components/assistant/AssistantPanel", () => ({
  AssistantPanel: ({
    open,
    enabled,
    onClose,
    focus,
  }: {
    open: boolean
    enabled: boolean
    onClose: () => void
    focus: { label: string } | null
  }) =>
    open ? (
      <aside
        data-testid="assistant-panel"
        data-enabled={String(enabled)}
        data-focus={focus?.label ?? ""}
      >
        <button onClick={onClose}>close panel</button>
      </aside>
    ) : null,
}))

const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { setAvailabilityOverride } from "@/lib/api/availability"
import { getAlternatives, revertPlan, setAway } from "@/lib/api/meal"
import { clearPlan, getPlan, restorePlan } from "@/lib/api/plan"
import { listSettings } from "@/lib/api/settings"

import { PlanPage } from "./PlanPage"

interface ToastOptions {
  action: { label: string; onClick: () => void }
}

function lastToast() {
  const call = toastMock.mock.calls.at(-1)!
  return { message: call[0] as string, opts: call[1] as ToastOptions }
}

const emptyPlan: Plan = {
  ...mockPlan,
  cells: mockPlan.cells.map((c) => ({ ...c, plate: null })),
  sessions: [],
  stats: { plates: 0, cook_days: 0, warnings: 0 },
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(getPlan).mockResolvedValue(mockPlan)
  vi.mocked(restorePlan).mockResolvedValue({ plate_ids: [1, 2, 3] })
})

describe("PlanPage", () => {
  it("shows a skeleton grid while the plan loads", async () => {
    vi.mocked(getPlan).mockReturnValue(new Promise(() => {}))
    renderWithRouter(<PlanPage />)
    expect(
      await screen.findByRole("status", { name: "Loading the plan" })
    ).toBeInTheDocument()
  })

  it("opens the anchored window without start and the given one with it", async () => {
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    expect(getPlan).toHaveBeenCalledWith(undefined)

    renderWithRouter(<PlanPage start="2026-11-07" />)
    await waitFor(() => expect(getPlan).toHaveBeenCalledWith("2026-11-07"))
  })

  it("renders the toolbar, the week summary and the AC-1 badges", async () => {
    renderWithRouter(<PlanPage />)
    const grid = await screen.findByRole("grid")
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(/31.*6/)
    expect(screen.getByText("3 plates, 1 cook day")).toBeInTheDocument()
    expect(screen.getByTestId("week-summary")).toBeInTheDocument()
    expect(within(grid).getByText("1/3")).toBeInTheDocument()
    expect(within(grid).getByText("2/3")).toBeInTheDocument()
    expect(within(grid).getByText("3/3")).toBeInTheDocument()
  })

  it("links the week arrows and This week, and opens the shopping list", async () => {
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    expect(screen.getByRole("link", { name: "Previous week" })).toHaveAttribute(
      "href",
      "/plan?start=2026-10-24"
    )
    expect(screen.getByRole("link", { name: "Next week" })).toHaveAttribute(
      "href",
      "/plan?start=2026-11-07"
    )
    const thisWeek = screen.getByRole("link", { name: "This week" })
    expect(thisWeek).toHaveAttribute("href", "/plan?start=2026-10-31")
    expect(thisWeek).toHaveAttribute("aria-current", "page")
    // The shopping list opens over the board (D3) and links to /shop.
    await userEvent.click(screen.getByRole("button", { name: "Shopping list" }))
    const overlay = await screen.findByTestId("shopping-overlay")
    expect(
      within(overlay).getByRole("link", { name: "Open in Shop" })
    ).toHaveAttribute("href", "/shop?from=2026-10-31&to=2026-11-06")
  })

  // DoD nit: with a "next shopping day" anchor the board opens on the
  // upcoming window, but This week is the window holding today, as on Today.
  it("This week is the window holding today, not the upcoming anchored one", async () => {
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      window: {
        ...mockPlan.window,
        start: "2026-11-07",
        end: "2026-11-13",
        today: "2026-11-01",
        is_current: false,
        prev_start: "2026-10-31",
        next_start: "2026-11-14",
      },
    })
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    const thisWeek = screen.getByRole("link", { name: "This week" })
    expect(thisWeek).toHaveAttribute("href", "/plan?start=2026-10-31")
    expect(thisWeek).not.toHaveAttribute("aria-current")
  })

  it("F3-AC6: Clear this week removes the window and Undo restores it with its batches", async () => {
    const user = userEvent.setup()
    vi.mocked(clearPlan).mockResolvedValue(noIssues(mockRemovedBatch))
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")

    await user.click(screen.getByRole("button", { name: "More plan actions" }))
    await user.click(
      await screen.findByRole("menuitem", { name: "Clear this week" })
    )
    await waitFor(() =>
      expect(clearPlan).toHaveBeenCalledWith("2026-10-31", "2026-11-06")
    )
    await waitFor(() => expect(toastMock).toHaveBeenCalled())
    const { message, opts } = lastToast()
    expect(message).toBe("Plan cleared")

    opts.action.onClick()
    await waitFor(() =>
      expect(restorePlan).toHaveBeenCalledWith(mockRemovedBatch.removed)
    )
    expect(mockRemovedBatch.removed.sessions).toHaveLength(1)
  })

  it("N marks a focused draft cell away after the preview, and Undo reverts it", async () => {
    const user = userEvent.setup()
    // A confirmed plate goes through the re-plan sheet instead (F4).
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.plate ? { ...c, plate: { ...c.plate, state: "draft" } } : c
      ),
    })
    vi.mocked(setAway).mockResolvedValue(
      edited({ removed: mockRemovedBatch.removed })
    )
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [], session_ids: [] })
    renderWithRouter(<PlanPage />)
    ;(
      await screen.findByRole("button", {
        name: "Monday lunch, Chili, leftover 2 of 3",
      })
    ).focus()
    await user.keyboard("n")
    const cells = [{ date: "2026-11-02", slot_id: 2 }]
    // The dry run first; nothing else changes, so it commits at once.
    await waitFor(() => expect(setAway).toHaveBeenCalledWith({ cells }, true))
    await waitFor(() => expect(setAway).toHaveBeenCalledWith({ cells }))
    await waitFor(() => expect(toastMock).toHaveBeenCalled())
    expect(lastToast().message).toBe("Marked as No plate")
    lastToast().opts.action.onClick()
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(mockUndo))
  })

  it("R on a cell switches an already open plate sheet to the list, again after Back", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.plate ? { ...c, plate: { ...c.plate, state: "draft" } } : c
      ),
    })
    vi.mocked(getAlternatives).mockResolvedValue({ alternatives: [] })
    renderWithRouter(<PlanPage />)
    const cell = await screen.findByRole("button", {
      name: "Monday lunch, Chili, leftover 2 of 3",
    })
    await user.click(cell)
    const sheet = await screen.findByTestId("plan-sheet")
    expect(within(sheet).queryByTestId("alternatives")).not.toBeInTheDocument()

    // The open sheet traps focus, so the key goes straight to the cell.
    fireEvent.keyDown(cell, { key: "r" })
    expect(await within(sheet).findByTestId("alternatives")).toBeInTheDocument()

    await user.click(within(sheet).getByRole("button", { name: "Back" }))
    await waitFor(() =>
      expect(
        within(sheet).queryByTestId("alternatives")
      ).not.toBeInTheDocument()
    )
    fireEvent.keyDown(cell, { key: "r" })
    expect(await within(sheet).findByTestId("alternatives")).toBeInTheDocument()
  })

  it("the day menu's Away all day previews, marks the day away and offers Undo", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.plate ? { ...c, plate: { ...c.plate, state: "draft" } } : c
      ),
    })
    vi.mocked(setAway).mockResolvedValue(
      edited({ removed: mockRemovedBatch.removed })
    )
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [], session_ids: [] })
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", { name: "Actions for Monday 2" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Away all day" })
    )
    const input = { date: "2026-11-02" }
    await waitFor(() => expect(setAway).toHaveBeenCalledWith(input, true))
    await waitFor(() => expect(setAway).toHaveBeenCalledWith(input))
    await waitFor(() => expect(toastMock).toHaveBeenCalled())
    expect(lastToast().message).toBe("Away all day")
    lastToast().opts.action.onClick()
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(mockUndo))
  })

  it("the day menu's Plan this day clears the day's No plate cells", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      cells: mockPlan.cells.map((c) =>
        c.date === "2026-11-02"
          ? { ...c, mode: "none", source: "default", plate: null }
          : c
      ),
    })
    vi.mocked(setAvailabilityOverride).mockResolvedValue({
      ...mockPlan.cells[0],
      mode: "plan",
    } as never)
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", { name: "Actions for Monday 2" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Plan this day" })
    )
    await waitFor(() =>
      expect(setAvailabilityOverride).toHaveBeenCalledTimes(3)
    )
    expect(setAvailabilityOverride).toHaveBeenCalledWith("2026-11-02", 1, {
      mode: "plan",
    })
  })

  it("teaches an empty window; Plan this week opens the wizard, or plan by hand focuses the first open cell", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(emptyPlan)
    renderWithRouter(<PlanPage />)
    expect(
      await screen.findByRole("link", { name: "Plan this week" })
    ).toHaveAttribute("href", `/plan/new?start=${emptyPlan.window.start}`)
    await user.click(
      await screen.findByRole("button", { name: "or plan by hand" })
    )
    expect(document.activeElement).toHaveAccessibleName(
      "Saturday breakfast, nothing planned"
    )
    expect(
      screen.getByRole("button", { name: "Copy a previous week" })
    ).toBeInTheDocument()
  })

  it("the empty window offers the assistant only when a provider is set", async () => {
    vi.mocked(getPlan).mockResolvedValue(emptyPlan)
    vi.mocked(listSettings).mockResolvedValue({
      items: [{ key: "ai.provider", value: "fake" }],
      cipher_available: true,
    } as Awaited<ReturnType<typeof listSettings>>)
    const { unmount } = renderWithRouter(<PlanPage />)
    expect(
      await screen.findByText(/The assistant can adjust the result/)
    ).toBeVisible()
    unmount()
    vi.mocked(listSettings).mockResolvedValue({
      items: [],
      cipher_available: true,
    } as Awaited<ReturnType<typeof listSettings>>)
    renderWithRouter(<PlanPage />)
    // Until the settings load the provider is unknown, not missing.
    await screen.findByTestId("plan-empty")
    await waitFor(() =>
      expect(
        screen.queryByText(/The assistant can adjust the result/)
      ).toBeNull()
    )
    expect(screen.getByText(/Plan the whole week in a few steps/)).toBeVisible()
  })

  it("the no-provider hint links to Settings → Assistant", async () => {
    vi.mocked(listSettings).mockResolvedValue({
      items: [],
      cipher_available: true,
    } as Awaited<ReturnType<typeof listSettings>>)
    renderWithRouter(<PlanPage />)
    expect(
      await screen.findByTestId("assistant-disabled-reason")
    ).toHaveAttribute("href", "/settings/assistant")
  })

  describe("assistant", () => {
    const withProvider = (value: string) =>
      vi.mocked(listSettings).mockResolvedValue({
        items: [{ key: "ai.provider", value }],
        cipher_available: true,
      } as Awaited<ReturnType<typeof listSettings>>)

    /** The search the last navigation would produce from `?start=x`. */
    function navigatedSearch() {
      const { search } = navigateMock.mock.calls.at(-1)![0] as {
        search: (prev: object) => object
      }
      return search({ start: "x" })
    }

    it("Ask assistant puts ?assistant=1 on the URL", async () => {
      withProvider("fake")
      const user = userEvent.setup()
      renderWithRouter(<PlanPage />)
      const ask = await screen.findByRole("button", { name: "Ask assistant" })
      await waitFor(() => expect(ask).not.toHaveAttribute("aria-disabled"))
      await user.click(ask)
      expect(navigatedSearch()).toEqual({ start: "x", assistant: 1 })
    })

    it("shows the panel from ?assistant=1 in place of the Ask button, and its close closes it", async () => {
      withProvider("fake")
      const user = userEvent.setup()
      renderWithRouter(<PlanPage assistant />)
      expect(await screen.findByTestId("assistant-panel")).toBeInTheDocument()
      // The floating button stands in for the panel while it is closed.
      expect(screen.queryByRole("button", { name: "Ask assistant" })).toBeNull()
      await user.click(screen.getByRole("button", { name: "close panel" }))
      expect(navigatedSearch()).toEqual({ start: "x", assistant: undefined })
    })

    it("forgets the meal it was opened from when it closes (D18)", async () => {
      withProvider("fake")
      const user = userEvent.setup()
      function Harness() {
        const [open, setOpen] = useState(true)
        return (
          <>
            <button onClick={() => setOpen((o) => !o)}>toggle panel</button>
            <PlanPage assistant={open} />
          </>
        )
      }
      renderWithRouter(<Harness />)
      const panel = await screen.findByTestId("assistant-panel")
      expect(panel).toHaveAttribute("data-focus", "")
      // Ask about a meal from its menu.
      await screen.findByRole("grid")
      const sunday = document.querySelector<HTMLElement>(
        '[data-cell-key="2026-11-01|3"]'
      )!
      await user.click(within(sunday).getByTestId("tile-menu"))
      await user.click(
        await screen.findByRole("menuitem", { name: "Ask the assistant" })
      )
      await waitFor(() =>
        expect(screen.getByTestId("assistant-panel").dataset.focus).not.toBe("")
      )
      // Closed and opened again: about the week, not the old meal.
      await user.click(screen.getByRole("button", { name: "close panel" }))
      await user.click(screen.getByRole("button", { name: "toggle panel" }))
      await user.click(screen.getByRole("button", { name: "toggle panel" }))
      expect(await screen.findByTestId("assistant-panel")).toHaveAttribute(
        "data-focus",
        ""
      )
    })

    it("a plate sheet replaces the panel on a phone", async () => {
      withProvider("fake")
      const matchMedia = vi.fn().mockImplementation((query: string) => ({
        matches: query.includes("max-width: 767px"),
        media: query,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      }))
      vi.stubGlobal("matchMedia", matchMedia)
      try {
        const user = userEvent.setup()
        renderWithRouter(<PlanPage assistant />)
        expect(await screen.findByTestId("assistant-panel")).toBeInTheDocument()
        await user.click((await screen.findAllByTestId("plan-cell"))[0])
        await waitFor(() =>
          expect(screen.queryByTestId("assistant-panel")).toBeNull()
        )
        expect(await screen.findByTestId("plan-sheet")).toBeInTheDocument()
      } finally {
        vi.unstubAllGlobals()
      }
    })

    it("drops a focus request whose cell is not on the rendered board", async () => {
      withProvider("fake")
      renderWithRouter(<PlanPage />)
      await screen.findAllByTestId("plan-cell")
      const date = (await screen.findAllByTestId("plan-cell"))[0]
        .closest("[data-cell-key]")!
        .getAttribute("data-cell-key")!
      // A day inside the shown week, but with no cell of that slot.
      const missing = `${date.split("|")[0]}|99999`
      act(() => assistantStream.requestFocus(missing))
      await waitFor(() => expect(assistantStream.get().focusRequest).toBeNull())
      expect(assistantStream.get().pulse).toBeNull()
    })

    it("A toggles it, except in inputs and dialogs", async () => {
      withProvider("fake")
      const user = userEvent.setup()
      renderWithRouter(<PlanPage />)
      const ask = await screen.findByRole("button", { name: "Ask assistant" })
      await waitFor(() => expect(ask).not.toHaveAttribute("aria-disabled"))

      await user.keyboard("a")
      expect(navigatedSearch()).toEqual({ start: "x", assistant: 1 })

      navigateMock.mockClear()
      const input = document.createElement("input")
      document.body.append(input)
      input.focus()
      await user.keyboard("a")
      input.remove()
      const dialog = document.createElement("div")
      dialog.setAttribute("role", "dialog")
      const inner = document.createElement("button")
      dialog.append(inner)
      document.body.append(dialog)
      inner.focus()
      await user.keyboard("a")
      dialog.remove()
      expect(navigateMock).not.toHaveBeenCalled()
    })

    it("without a provider the button is disabled with a tooltip and A is inert", async () => {
      withProvider("")
      const user = userEvent.setup()
      renderWithRouter(<PlanPage />)
      const ask = await screen.findByRole("button", { name: "Ask assistant" })
      // The provider is unknown until the settings load, then missing.
      await waitFor(() => expect(ask).toHaveAttribute("aria-disabled", "true"))
      await user.hover(ask)
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        /AI provider/
      )
      await user.click(ask)
      await user.keyboard("a")
      expect(navigateMock).not.toHaveBeenCalled()
    })
  })

  it("the warning count steps through the cells that need attention", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      sessions: [{ ...mockSessionWithWarnings, id: 7 }],
    })
    renderWithRouter(<PlanPage />)
    const count = await screen.findByRole("button", {
      name: "2 plates need attention",
    })
    // One press focuses the next cell, the second opens its sheet (F2).
    await user.click(count)
    expect(document.activeElement).toHaveAccessibleName(/^Sunday dinner, Chili/)
    await user.click(count)
    expect(await screen.findByTestId("plan-sheet")).toHaveTextContent(
      "Sunday dinner"
    )
    await user.keyboard("{Escape}")
    await waitFor(() =>
      expect(screen.queryByTestId("plan-sheet")).not.toBeInTheDocument()
    )
    await user.click(count)
    expect(document.activeElement).toHaveAccessibleName(/^Monday lunch, Chili/)
    await user.click(count)
    expect(await screen.findByTestId("plan-sheet")).toHaveTextContent(
      "Monday lunch"
    )
    await user.keyboard("{Escape}")
    await waitFor(() =>
      expect(screen.queryByTestId("plan-sheet")).not.toBeInTheDocument()
    )
    await user.click(count)
    expect(document.activeElement).toHaveAccessibleName(/^Sunday dinner, Chili/)
  })

  it("keeps 44 px toolbar targets except for a fine pointer from 768 px", async () => {
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      sessions: [{ ...mockSessionWithWarnings, id: 7 }],
    })
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    const controls = [
      screen.getByRole("button", { name: "Shopping list" }),
      screen.getByRole("button", { name: "More plan actions" }),
      screen.getByRole("link", { name: "Previous week" }),
      screen.getByRole("link", { name: "This week" }),
      screen.getByRole("link", { name: "Next week" }),
      screen.getByTestId("plan-warnings"),
    ]
    for (const el of controls) {
      const classes = el.className.split(/\s+/)
      expect(classes.some((c) => /^(h|min-h|size)-11$/.test(c))).toBe(true)
      // Any smaller size applies only to a fine pointer.
      for (const c of classes.filter((c) => /^md:/.test(c))) {
        expect(c).toMatch(/^md:pointer-fine:/)
      }
    }
  })

  it("? opens the keyboard shortcuts", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    await user.keyboard("?")
    expect(
      await screen.findByRole("dialog", { name: "Keyboard shortcuts" })
    ).toHaveTextContent("Mark as No plate")
  })

  it("keeps a past window read-only", async () => {
    vi.mocked(getPlan).mockResolvedValue({
      ...emptyPlan,
      window: { ...mockPlan.window, today: "2026-12-01", is_current: false },
    })
    renderWithRouter(<PlanPage start="2026-10-31" />)
    await screen.findByRole("grid")
    expect(
      screen.getByText("This week is over. You can still rate its meals.")
    ).toBeInTheDocument()
    expect(screen.queryByTestId("plan-empty")).not.toBeInTheDocument()
    expect(screen.queryByText("Add")).not.toBeInTheDocument()
  })

  it("a plate cell opens its plate sheet, and Open batch moves to the cook cell", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", {
        name: "Monday dinner, Chili, leftover 3 of 3, pinned",
      })
    )
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    expect(sheet).toHaveTextContent("Monday dinner")
    expect(sheet).toHaveTextContent("From Sun · Chili (3 of 3)")
    await user.click(
      within(sheet).getByRole("button", { name: /^Go to the cook day \(/ })
    )
    await waitFor(() =>
      expect(screen.getByRole("dialog", { name: "Chili" })).toHaveTextContent(
        "Sunday dinner"
      )
    )
    expect(
      screen.getByRole("button", { name: "Increase Portions of Chili to cook" })
    ).toBeInTheDocument()
  })

  it("an empty cell opens its sheet, and Add food switches to the picker in place", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", {
        name: "Tuesday lunch, nothing planned",
      })
    )
    const sheet = await screen.findByRole("dialog", { name: "Tuesday lunch" })
    await user.click(within(sheet).getByRole("button", { name: "Add food" }))
    expect(
      await screen.findByRole("dialog", { name: "Add food" })
    ).toContainElement(screen.getByTestId("food-picker"))
    expect(screen.getAllByRole("dialog")).toHaveLength(1)
    await user.click(screen.getByRole("button", { name: "Back" }))
    expect(
      await screen.findByRole("dialog", { name: "Tuesday lunch" })
    ).toBeInTheDocument()
  })

  it("a past window opens no sheet for an empty cell", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      window: { ...mockPlan.window, today: "2026-12-01", is_current: false },
    })
    renderWithRouter(<PlanPage start="2026-10-31" />)
    await user.click(
      await screen.findByRole("button", {
        name: "Tuesday lunch, nothing planned",
      })
    )
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
  })

  it("returns focus to the cell when the sheet closes", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    const cell = await screen.findByRole("button", {
      name: "Monday dinner, Chili, leftover 3 of 3, pinned",
    })
    cell.focus()
    await user.keyboard("{Enter}")
    expect(await screen.findByRole("dialog", { name: "Chili" })).toBeVisible()
    await user.keyboard("{Escape}")
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    )
    expect(cell).toHaveFocus()
  })

  it("has a translated close button, 44 px on touch", async () => {
    const user = userEvent.setup()
    await i18n.changeLanguage("de")
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", { name: /Chili, Rest 3 von 3/ })
    )
    const close = await screen.findByTestId("overlay-close")
    expect(close).toHaveAccessibleName("Schließen")
    expect(close.className.split(/\s+/)).toContain("pointer-coarse:size-11")
    expect(screen.queryAllByRole("button", { name: "Close" })).toHaveLength(0)
  })

  it("opens the cell given in ?cell=", async () => {
    renderWithRouter(<PlanPage cell="2026-11-02|2" />)
    expect(
      await screen.findByRole("dialog", { name: "Chili" })
    ).toHaveTextContent("Monday lunch")
  })

  it("focuses the first cell of the day given in ?day= (Today's week strip)", async () => {
    renderWithRouter(<PlanPage start="2026-10-31" day="2026-11-02" />)
    await screen.findByRole("grid")
    await waitFor(() =>
      expect(document.activeElement).toHaveAccessibleName(
        "Monday breakfast, nothing planned"
      )
    )
  })

  it("carries the compact Generate button on phones only (D31)", async () => {
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    const generate = screen.getByTestId("generate-plan-compact")
    expect(generate.parentElement).toHaveClass("md:hidden")
  })

  it("Open batch to a cook cell before the window opens it in the previous window", async () => {
    const user = userEvent.setup()
    // The window starts on Monday; the batch cooked on Sunday is in the
    // previous window.
    const days = [
      "2026-11-02",
      "2026-11-03",
      "2026-11-04",
      "2026-11-05",
      "2026-11-06",
      "2026-11-07",
      "2026-11-08",
    ]
    vi.mocked(getPlan).mockResolvedValue({
      ...mockPlan,
      window: {
        ...mockPlan.window,
        start: "2026-11-02",
        end: "2026-11-08",
        prev_start: "2026-10-26",
        next_start: "2026-11-09",
      },
      cells: days.flatMap((date) =>
        [1, 2, 3].map(
          (slot_id) =>
            mockPlan.cells.find(
              (c) => c.date === date && c.slot_id === slot_id
            ) ?? { ...mockPlan.cells[0], date, slot_id, plate: null }
        )
      ),
      days: mockPlan.days.filter((d) => days.includes(d.date)),
    })
    renderWithRouter(<PlanPage start="2026-11-02" />)
    await user.click(
      await screen.findByRole("button", {
        name: "Monday lunch, Chili, leftover 2 of 3, pinned",
      })
    )
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    await user.click(
      within(sheet).getByRole("button", { name: /^Go to the cook day \(/ })
    )
    expect(navigateMock).toHaveBeenCalledWith({
      to: "/plan",
      search: { start: "2026-10-26", cell: "2026-11-01|3" },
    })
  })
})

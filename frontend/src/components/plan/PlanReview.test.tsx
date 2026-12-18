import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { Plan } from "@/lib/api/plan"
import type { Plate } from "@/lib/api/plates"
import i18n from "@/lib/i18n"
import { mockDraftPlan, mockPlateComponent, mockRun } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

// Phase 3 F2: the board's pin and re-plan actions (D33–D35), without accept
// or discard (plan redesign D1).

vi.mock("@/lib/api/plan", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/plan")>()),
  getPlan: vi.fn(),
  restorePlan: vi.fn(),
  getReplanPreview: vi.fn(),
  replan: vi.fn(),
}))
vi.mock("@/lib/api/plates", () => ({
  confirmPlate: vi.fn(),
  unlockPlate: vi.fn(),
}))
vi.mock("@/lib/api/meal", () => ({
  getRegeneratePreview: vi.fn(),
  revertPlan: vi.fn(),
  getAlternatives: vi.fn(),
}))
vi.mock("@/lib/api/generation", () => ({
  generatePlan: vi.fn(),
  regeneratePlan: vi.fn(),
  getPlanRun: vi.fn(),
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
  listFoodMacros: vi.fn().mockResolvedValue({ foods: [] }),
  getFood: vi.fn(),
}))
const navigateMock = vi.hoisted(() => vi.fn())
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}))
vi.mock("@/components/assistant/AssistantPanel", () => ({
  AssistantPanel: () => null,
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { getPlanRun, regeneratePlan } from "@/lib/api/generation"
import {
  getAlternatives,
  getRegeneratePreview,
  revertPlan,
} from "@/lib/api/meal"
import { getPlan, getReplanPreview, replan } from "@/lib/api/plan"
import { confirmPlate, unlockPlate } from "@/lib/api/plates"

import { PlanPage } from "./PlanPage"

interface ToastOptions {
  action: { label: string; onClick: () => void }
}

function lastToast() {
  const call = toastMock.mock.calls.at(-1)!
  return { message: call[0] as string, opts: call[1] as ToastOptions }
}

const WINDOW = { from: "2026-10-31", to: "2026-11-06" }
const CHILI_CLOSURE = { plate_ids: [1, 2, 3], session_ids: [7] }

/** mockDraftPlan after the Chili batch was confirmed. */
const confirmedPlan: Plan = {
  ...mockDraftPlan,
  cells: mockDraftPlan.cells.map((c) =>
    c.plate ? { ...c, plate: { ...c.plate, state: "confirmed" } } : c
  ),
  sessions: mockDraftPlan.sessions.map((s) => ({ ...s, state: "confirmed" })),
  issues: [],
}

/** mockDraftPlan with rice as a side on Monday dinner (plate 3). */
const sidedPlan: Plan = {
  ...mockDraftPlan,
  cells: mockDraftPlan.cells.map((c) =>
    c.plate?.id === 3
      ? {
          ...c,
          plate: {
            ...c.plate,
            components: [
              ...c.plate.components,
              mockPlateComponent({
                id: 50,
                plate_id: 3,
                food_id: 5,
                food_name: "Rice",
                role: "side_starch",
                cook_session_id: undefined,
                sort_order: 1,
              }),
            ],
          } satisfies Plate,
        }
      : c
  ),
}

const cellButton = (name: RegExp) => screen.findByRole("button", { name })
const MONDAY_DINNER = /^Monday dinner, Chili/

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(getPlan).mockResolvedValue(mockDraftPlan)
  vi.mocked(regeneratePlan).mockResolvedValue({ run_id: 13 })
  vi.mocked(getPlanRun).mockResolvedValue(mockRun("ok"))
})

describe("plan toolbar (plan redesign D1)", () => {
  it("a generated plan simply stands: no draft label, review panel or Accept", async () => {
    renderWithRouter(<PlanPage />)
    expect(await screen.findByTestId("plan-summary")).toHaveTextContent(
      "4 plates, 2 cook days"
    )
    expect(screen.queryByTestId("draft-panel")).not.toBeInTheDocument()
    expect(screen.queryByTestId("draft-bar")).not.toBeInTheDocument()
    expect(screen.queryByTestId("plan-notes")).not.toBeInTheDocument()
    expect(screen.queryByText(/accept|draft/i)).not.toBeInTheDocument()
    const user = userEvent.setup()
    await user.click(screen.getByRole("button", { name: "More plan actions" }))
    expect(
      await screen.findByRole("menuitem", { name: "Regenerate week" })
    ).toBeInTheDocument()
    expect(
      screen.queryByRole("menuitem", { name: /discard/i })
    ).not.toBeInTheDocument()
  })

  it("Regenerate week regenerates the window (D7)", async () => {
    const user = userEvent.setup()
    const { generatePlan } = await import("@/lib/api/generation")
    vi.mocked(generatePlan).mockResolvedValue({ run_id: 14 })
    renderWithRouter(<PlanPage />)
    await user.click(
      await screen.findByRole("button", { name: "More plan actions" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Regenerate week" })
    )
    await waitFor(() =>
      expect(generatePlan).toHaveBeenCalledWith({ start: WINDOW.from })
    )
    expect(navigateMock).toHaveBeenCalledWith({
      to: "/plan",
      search: { start: WINDOW.from, run: 14 },
    })
  })

  it("a past window has no pin or re-plan actions", async () => {
    vi.mocked(getPlan).mockResolvedValue({
      ...mockDraftPlan,
      window: { ...mockDraftPlan.window, today: "2026-12-01" },
    })
    const user = userEvent.setup()
    renderWithRouter(<PlanPage start="2026-10-31" />)
    await user.click(await cellButton(MONDAY_DINNER))
    await screen.findByRole("dialog", { name: "Chili" })
    expect(screen.queryByTestId("sheet-review")).not.toBeInTheDocument()
    expect(screen.queryByTestId("cell-quick-actions")).not.toBeInTheDocument()
  })
})

describe("plate sheet review actions", () => {
  it("F2-AC2: Pin on a leftover pins the whole batch, and Undo unpins it", async () => {
    const user = userEvent.setup()
    vi.mocked(confirmPlate).mockResolvedValue(CHILI_CLOSURE)
    vi.mocked(unlockPlate).mockResolvedValue(CHILI_CLOSURE)
    renderWithRouter(<PlanPage />)
    const grid = await screen.findByRole("grid")
    // Only the confirmed Tofu bowl has a padlock.
    expect(within(grid).getAllByTestId("cell-padlock")).toHaveLength(1)

    await user.click(await cellButton(MONDAY_DINNER))
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    vi.mocked(getPlan).mockResolvedValue(confirmedPlan)
    await user.click(within(sheet).getByRole("button", { name: "Pin" }))

    expect(confirmPlate).toHaveBeenCalledWith(3)
    await waitFor(() =>
      expect(within(grid).getAllByTestId("cell-padlock")).toHaveLength(4)
    )
    for (const key of ["2026-11-01|3", "2026-11-02|2", "2026-11-02|3"]) {
      expect(
        grid.querySelector(
          `[data-cell-key="${key}"] [data-testid="cell-padlock"]`
        )
      ).not.toBeNull()
    }
    // The sheet closed so the Undo toast is in reach.
    expect(
      screen.queryByRole("dialog", { name: "Chili" })
    ).not.toBeInTheDocument()

    const { message, opts } = lastToast()
    expect(message).toBe("3 meals pinned.")
    opts.action.onClick()
    await waitFor(() => expect(unlockPlate).toHaveBeenCalledWith(3))
  })

  it("F2-AC3: Unpin acts on the batch closure at once, and Undo pins it again", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(confirmedPlan)
    vi.mocked(unlockPlate).mockResolvedValue(CHILI_CLOSURE)
    vi.mocked(confirmPlate).mockResolvedValue(CHILI_CLOSURE)
    renderWithRouter(<PlanPage />)
    await user.click(await cellButton(MONDAY_DINNER))
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    expect(sheet).toHaveTextContent(
      "Pinned. Stays when you re-plan or the assistant changes something."
    )
    expect(within(sheet).getByTestId("closure-hint")).toHaveTextContent(
      "Unpins 3 meals of this batch."
    )
    await user.click(within(sheet).getByRole("button", { name: "Unpin" }))
    await waitFor(() => expect(unlockPlate).toHaveBeenCalledWith(3))
    // No dialog: Undo takes it back.
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument()
    await waitFor(() =>
      expect(lastToast().message).toBe("3 meals no longer pinned.")
    )
    lastToast().opts.action.onClick()
    await waitFor(() => expect(confirmPlate).toHaveBeenCalledWith(3))
  })

  it("shows Why this? and the cell's issues", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...mockDraftPlan,
      issues: [
        ...mockDraftPlan.issues,
        {
          rule: "H8",
          code: "variety_repeat",
          severity: "violation",
          date: "2026-11-01",
          slot_id: 3,
          session_id: 7,
          params: { food_id: 42, last_eaten: "2026-10-20" },
        },
        {
          rule: "H7",
          code: "unknown_food",
          severity: "violation",
          date: "2026-11-01",
          slot_id: 3,
          params: { food_id: 99 },
        },
      ],
    })
    renderWithRouter(<PlanPage />)
    await user.click(await cellButton(/^Sunday dinner, Chili/))
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    expect(within(sheet).getByTestId("sheet-why")).toHaveTextContent(
      "Leftovers from the cook day"
    )
    const issues = within(sheet).getByTestId("sheet-issues")
    expect(issues).toHaveTextContent(
      "2 cooking occasions on this day; your limit is 1."
    )
    expect(issues).toHaveTextContent("You had this recently, on Oct 20.")
    expect(issues).toHaveTextContent("A food in the plan does not exist.")
  })

  it("Regenerate day previews the day, then regenerates it", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(sidedPlan)
    vi.mocked(getRegeneratePreview).mockResolvedValue({
      replaced: [3],
      also_changed: [],
      confirmed_affected: [],
    })
    renderWithRouter(<PlanPage />)

    const scopes = [
      ["Regenerate day", { kind: "day", date: "2026-11-02" }],
    ] as const
    for (const [action, scope] of scopes) {
      await user.click(await cellButton(MONDAY_DINNER))
      const sheet = await screen.findByRole("dialog", { name: "Chili" })
      await user.click(within(sheet).getByRole("button", { name: action }))
      await waitFor(() =>
        expect(regeneratePlan).toHaveBeenLastCalledWith({
          scope,
          start: WINDOW.from,
        })
      )
      // Regenerating closes the sheet; the board follows the run.
      await waitFor(() =>
        expect(
          screen.queryByRole("dialog", { name: "Chili" })
        ).not.toBeInTheDocument()
      )
    }
    expect(navigateMock).toHaveBeenCalledWith({
      to: "/plan",
      search: { start: WINDOW.from, run: 13 },
    })
  })

  it("a pinned meal offers no Something else", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    await user.click(await cellButton(/^Tuesday dinner, Tofu bowl/))
    const sheet = await screen.findByRole("dialog", { name: "Tofu bowl" })
    expect(
      within(sheet).queryByRole("button", { name: "Something else" })
    ).not.toBeInTheDocument()
    expect(
      within(sheet).getByRole("button", { name: "Regenerate day" })
    ).toBeInTheDocument()
  })
})

describe("keyboard (F2-AC7)", () => {
  it("R and S on a focused unpinned cell open its alternatives lists; on a pinned one nothing", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(sidedPlan)
    vi.mocked(getAlternatives).mockResolvedValue({ alternatives: [] })
    renderWithRouter(<PlanPage />)
    ;(await cellButton(MONDAY_DINNER)).focus()
    await user.keyboard("r")
    const first = await screen.findByTestId("alternatives")
    expect(
      within(first).getByRole("heading", { name: "Something else" })
    ).toBeInTheDocument()
    await waitFor(() =>
      expect(getAlternatives).toHaveBeenLastCalledWith(
        WINDOW.from,
        expect.objectContaining({ plate_id: 3, what: "meal" })
      )
    )
    await user.keyboard("{Escape}")
    await waitFor(() =>
      expect(screen.queryByTestId("alternatives")).not.toBeInTheDocument()
    )
    ;(await cellButton(MONDAY_DINNER)).focus()
    await user.keyboard("S")
    const second = await screen.findByTestId("alternatives")
    expect(second).toBeInTheDocument()
    await waitFor(() =>
      expect(getAlternatives).toHaveBeenLastCalledWith(
        WINDOW.from,
        expect.objectContaining({
          what: "side",
          plate_component_id: 50,
        })
      )
    )
    expect(regeneratePlan).not.toHaveBeenCalled()
    await user.keyboard("{Escape}")
    await waitFor(() =>
      expect(screen.queryByTestId("alternatives")).not.toBeInTheDocument()
    )
    ;(await cellButton(/^Tuesday dinner, Tofu bowl/)).focus()
    await user.keyboard("r")
    expect(screen.queryByTestId("alternatives")).not.toBeInTheDocument()
  })

  it("lists R and S in the shortcuts, and no Accept", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />)
    await screen.findByRole("grid")
    await user.keyboard("?")
    const dialog = await screen.findByRole("dialog", {
      name: "Keyboard shortcuts",
    })
    expect(dialog).toHaveTextContent("Something else for the meal")
    expect(dialog).toHaveTextContent("Change the side")
    expect(dialog).not.toHaveTextContent("Accept and shop")
  })
})

describe("generation progress (D35)", () => {
  it("shows the stage while the run is running, then announces it and drops ?run", async () => {
    vi.mocked(getPlanRun)
      .mockResolvedValueOnce(mockRun("running", "checking"))
      .mockResolvedValue(mockRun("ok"))
    renderWithRouter(<PlanPage start="2026-10-31" run={12} />)
    const bar = await screen.findByRole("progressbar", { name: "Planning" })
    await waitFor(() =>
      expect(bar).toHaveAttribute(
        "aria-valuetext",
        "Checking batches and keep days"
      )
    )
    expect(screen.getByTestId("generation-progress")).toHaveTextContent(
      "Checking batches and keep days"
    )

    await waitFor(
      () =>
        expect(toastMock).toHaveBeenCalledWith(
          "Plan regenerated. 1 pinned meal kept. 1 plate needs attention."
        ),
      { timeout: 2000 }
    )
    expect(screen.queryByTestId("generation-progress")).not.toBeInTheDocument()
    expect(navigateMock).toHaveBeenCalledWith({
      to: "/plan",
      search: { start: "2026-10-31" },
      replace: true,
    })
  })

  it("the finished run's toast counts the plates needing attention as the toolbar does", async () => {
    const run = mockRun("ok")
    vi.mocked(getPlanRun).mockResolvedValue({
      ...run,
      counts: { ...run.counts, kept_confirmed: 0 },
      // A window-wide H5 besides the board's H2: two run issues, one cell.
      issues: [
        ...mockDraftPlan.issues,
        {
          rule: "H5",
          code: "meat_days_exceeded",
          severity: "violation",
          params: { days: 4, max: 3 },
        },
      ],
    })
    renderWithRouter(<PlanPage start="2026-10-31" run={12} />)
    const count = await screen.findByTestId("plan-warnings")
    expect(count).toHaveTextContent("1 plate needs attention")
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Planned 3 plates, 1 cook day. 1 plate needs attention."
      )
    )
  })

  it("re-attaches to the window's running generation without ?run", async () => {
    vi.mocked(getPlan).mockResolvedValue({
      ...mockDraftPlan,
      running_run_id: 12,
    })
    vi.mocked(getPlanRun).mockResolvedValue(mockRun("running", "choosing"))
    renderWithRouter(<PlanPage />)
    const bar = await screen.findByRole("progressbar", { name: "Planning" })
    await waitFor(() =>
      expect(bar).toHaveAttribute("aria-valuetext", "Choosing recipes")
    )
    expect(getPlanRun).toHaveBeenCalledWith(12)
  })

  it("announces a failed run with its error", async () => {
    vi.mocked(getPlanRun).mockResolvedValue(mockRun("error"))
    renderWithRouter(<PlanPage start="2026-10-31" run={12} />)
    await waitFor(() => expect(toastMock.error).toHaveBeenCalled())
    expect(screen.queryByTestId("generation-progress")).not.toBeInTheDocument()
  })

  it("gives up on a run it can't read: toast, no bar, ?run dropped", async () => {
    vi.mocked(getPlanRun).mockRejectedValue(new Error("404"))
    renderWithRouter(<PlanPage start="2026-10-31" run={12} />)
    await waitFor(() =>
      expect(toastMock.error).toHaveBeenCalledWith(
        "Planning didn't finish. Try again."
      )
    )
    expect(screen.queryByTestId("generation-progress")).not.toBeInTheDocument()
    expect(navigateMock).toHaveBeenCalledWith({
      to: "/plan",
      search: { start: "2026-10-31" },
      replace: true,
    })
  })

  it("regenerating waits while a run goes: no R/S, no quick actions, sheet buttons disabled", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({ ...sidedPlan, running_run_id: 12 })
    vi.mocked(getPlanRun).mockResolvedValue(mockRun("running", "choosing"))
    renderWithRouter(<PlanPage />)
    await screen.findByRole("progressbar", { name: "Planning" })
    expect(screen.queryByTestId("cell-quick-actions")).not.toBeInTheDocument()
    ;(await cellButton(MONDAY_DINNER)).focus()
    await user.keyboard("rs")
    expect(regeneratePlan).not.toHaveBeenCalled()

    await user.click(await cellButton(MONDAY_DINNER))
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    for (const name of ["Something else", "Regenerate day"]) {
      expect(within(sheet).getByRole("button", { name })).toBeDisabled()
    }
  })
})

describe("on the anchored board", () => {
  it("a regenerate keeps the board on screen and the URL without start", async () => {
    const user = userEvent.setup()
    renderWithRouter(<PlanPage />, "/plan")
    await user.click(await cellButton(MONDAY_DINNER))
    const sheet = await screen.findByRole("dialog", { name: "Chili" })
    await user.click(
      within(sheet).getByRole("button", { name: "Regenerate day" })
    )
    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    const [{ to, search }] = navigateMock.mock.calls.at(-1) as [
      { to: string; search: (prev: object) => object },
    ]
    expect(to).toBe("/plan")
    expect(search({})).toEqual({ run: 13 })
    expect(
      screen.queryByRole("status", { name: "Loading the plan" })
    ).not.toBeInTheDocument()
    expect(screen.getByRole("grid")).toBeInTheDocument()
  })
})

describe("re-plan (F4)", () => {
  const menuEntry = () =>
    screen.queryByRole("menuitem", { name: "Re-plan from today" })

  async function openMenu(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", { name: "More plan actions" })
    )
    await screen.findByRole("menuitem", { name: "Copy a previous week" })
  }

  beforeEach(() => {
    vi.mocked(getReplanPreview).mockResolvedValue({
      none_cells: [],
      confirmed_affected: [],
      spare: [],
      dropped: [],
      moved: [],
    })
  })

  it("the current window's overflow opens the re-plan sheet from today", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(confirmedPlan)
    renderWithRouter(<PlanPage />)
    await openMenu(user)
    await user.click(menuEntry()!)
    const sheet = await screen.findByTestId("replan-sheet")
    expect(
      within(sheet).getByRole("heading", { name: "Re-plan from today" })
    ).toBeInTheDocument()
    await waitFor(() =>
      expect(getReplanPreview).toHaveBeenCalledWith(WINDOW.from, WINDOW.to, [])
    )
  })

  it.each([
    ["past", "2026-11-09"],
    ["future", "2026-10-20"],
  ])("F4-AC2: a %s window has no Re-plan from today", async (_, today) => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue({
      ...confirmedPlan,
      window: { ...confirmedPlan.window, today, is_current: false },
    })
    renderWithRouter(<PlanPage />)
    await openMenu(user)
    expect(menuEntry()).toBeNull()
  })

  it("one Undo takes back a re-plan and the run that filled the rest, run first", async () => {
    const user = userEvent.setup()
    const replanUndo = { first_event_id: 5, last_event_id: 7, cells: [] }
    const runUndo = { first_event_id: 8, last_event_id: 20, cells: [] }
    vi.mocked(getPlan)
      .mockResolvedValueOnce(confirmedPlan)
      // After the re-plan the board follows its run.
      .mockResolvedValue({ ...confirmedPlan, running_run_id: 12 })
    vi.mocked(getPlanRun).mockResolvedValue({
      ...mockRun("ok"),
      undo: runUndo,
    })
    vi.mocked(replan).mockResolvedValue({
      removed: { plates: [], sessions: [] },
      undo: replanUndo,
      run_id: 12,
      unassigned: 0,
    })
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [], session_ids: [] })
    renderWithRouter(<PlanPage />)
    await openMenu(user)
    await user.click(menuEntry()!)
    const sheet = await screen.findByTestId("replan-sheet")
    await user.click(
      within(sheet).getByLabelText("Re-plan the rest of the week")
    )
    const go = within(sheet).getByRole("button", { name: "Re-plan" })
    await waitFor(() => expect(go).toBeEnabled())
    await user.click(go)
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Re-planned from today, the rest is filled",
        expect.objectContaining({ action: expect.anything() })
      )
    )
    lastToast().opts.action.onClick()
    await waitFor(() => expect(revertPlan).toHaveBeenCalledTimes(2))
    expect(vi.mocked(revertPlan).mock.calls).toEqual([[runUndo], [replanUndo]])
  })

  it("Mark as No plate on a confirmed plate opens the re-plan with its cell", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(confirmedPlan)
    renderWithRouter(<PlanPage />)
    await user.click(await cellButton(MONDAY_DINNER))
    await user.click(
      await within(await screen.findByTestId("plan-sheet")).findByRole(
        "button",
        { name: "Mark as No plate" }
      )
    )
    const sheet = await screen.findByTestId("replan-sheet")
    expect(within(sheet).getByLabelText("Monday dinner")).toBeChecked()
    await waitFor(() =>
      expect(getReplanPreview).toHaveBeenCalledWith(WINDOW.from, WINDOW.to, [
        { date: "2026-11-02", slot_id: 3 },
      ])
    )
    // The plate sheet that opened it is gone: focus goes back to the cell.
    await user.click(within(sheet).getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(document.activeElement).toHaveAccessibleName(MONDAY_DINNER)
    )
  })

  it("N on a confirmed cell opens the re-plan too; closing returns focus to the cell", async () => {
    const user = userEvent.setup()
    vi.mocked(getPlan).mockResolvedValue(confirmedPlan)
    renderWithRouter(<PlanPage />)
    ;(await cellButton(MONDAY_DINNER)).focus()
    await user.keyboard("n")
    const sheet = await screen.findByTestId("replan-sheet")
    expect(within(sheet).getByLabelText("Monday dinner")).toBeChecked()
    await user.click(within(sheet).getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(document.activeElement).toHaveAccessibleName(MONDAY_DINNER)
    )
  })
})

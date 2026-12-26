import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { LeafFood } from "@/lib/api/foods"
import type { EditIssues, Plan, SoftIssue } from "@/lib/api/plan"
import type { Plate } from "@/lib/api/plates"
import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import {
  mockAc1Plates,
  mockBrownRice,
  mockChili,
  mockPlan,
  mockPlateComponent,
  mockRemovedBatch,
  mockSession,
  edited,
  mockNoIssues,
  noIssues,
} from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/foods", () => ({
  getFood: vi.fn(),
  listFoodMacros: vi.fn(),
}))
vi.mock("@/lib/api/plates", () => ({
  updatePlate: vi.fn(),
  deletePlate: vi.fn(),
  updatePlateComponent: vi.fn(),
  deletePlateComponent: vi.fn(),
}))
// The fixtures are AC-1's 1–7 Nov; by default they lie in the past.
const today = vi.hoisted(() => ({ iso: "2026-11-08" }))
vi.mock("@/lib/dates", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/dates")>()),
  todayISO: () => today.iso,
}))
vi.mock("@/lib/api/feedback", () => ({
  putFeedback: vi.fn(),
  deleteFeedback: vi.fn(),
}))
vi.mock("@/lib/api/sessions", () => ({
  updateSession: vi.fn(),
  getLeftoverCells: vi.fn(),
  addLeftovers: vi.fn(),
  deleteSession: vi.fn(),
}))
vi.mock("@/lib/api/availability", () => ({
  setAvailabilityOverride: vi.fn(),
  clearAvailabilityOverride: vi.fn(),
  getAvailabilityRange: vi.fn(),
}))
vi.mock("@/lib/api/plan", async (orig) => ({
  // The issue codes the edit notice has copy for.
  ...(await orig<typeof import("@/lib/api/plan")>()),
  restorePlan: vi.fn(),
  acceptIssue: vi.fn(),
  unacceptIssue: vi.fn(),
}))
vi.mock("@/lib/api/meal", () => ({
  movePlate: vi.fn(),
  copyPlate: vi.fn(),
  getAlternatives: vi.fn(),
  replaceComponent: vi.fn(),
  revertPlan: vi.fn(),
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { setAvailabilityOverride } from "@/lib/api/availability"
import { acceptIssue, unacceptIssue, type Issue } from "@/lib/api/plan"
import { editHighlight } from "@/lib/stores/edit-notice"
import { getAlternatives } from "@/lib/api/meal"
import { deleteFeedback, putFeedback } from "@/lib/api/feedback"
import { getFood, listFoodMacros } from "@/lib/api/foods"
import {
  deletePlate,
  deletePlateComponent,
  updatePlate,
  updatePlateComponent,
} from "@/lib/api/plates"
import { updateSession } from "@/lib/api/sessions"

import { PlanCommandsProvider, type PlanCommands } from "./plan-commands"
import { PlateSheet } from "./PlateSheet"

const apple: LeafFood = {
  ...mockBrownRice,
  id: 60,
  name: "Apple",
  portions: [{ food_id: 60, unit: "piece", grams: 150 }],
}

const SUNDAY = "2026-11-01|3"

function planWith(plate: Plate, patch: Partial<Plan> = {}): Plan {
  return {
    ...mockPlan,
    cells: mockPlan.cells.map((c) =>
      c.date === plate.date && c.slot_id === plate.slot_id ? { ...c, plate } : c
    ),
    ...patch,
  }
}

function cellOf(plan: Plan, key: string): BoardCell & { plate: Plate } {
  const board = buildBoard(plan, i18n)
  const cell = board.days.flatMap((d) => d.cells).find((c) => c.key === key)!
  return cell as BoardCell & { plate: Plate }
}

async function renderSheet(
  plan: Plan = mockPlan,
  key = SUNDAY,
  readOnly = false,
  commands: PlanCommands | null = null
) {
  const onPick = vi.fn()
  const onOpenCell = vi.fn()
  const onClose = vi.fn()
  const view = renderWithRouter(
    <PlanCommandsProvider value={commands}>
      <PlateSheet
        cell={cellOf(plan, key)}
        plan={plan}
        readOnly={readOnly}
        running={false}
        freezing={false}
        slotName={(id) => ["", "Breakfast", "Lunch", "Dinner"][id]}
        onPick={onPick}
        onOpenCell={onOpenCell}
        onClose={onClose}
      />
    </PlanCommandsProvider>
  )
  await screen.findAllByTestId("sheet-component")
  return { onPick, onOpenCell, onClose, unmount: view.unmount }
}

beforeEach(async () => {
  vi.clearAllMocks()
  today.iso = "2026-11-08"
  await i18n.changeLanguage("en")
  vi.mocked(getFood).mockResolvedValue(apple)
  vi.mocked(listFoodMacros).mockResolvedValue({
    foods: [
      {
        food_id: 42,
        macros: {
          kcal: 520,
          protein: 28,
          fat: 18,
          carbs: 60,
          fiber: 8,
          sodium: 0,
        },
      },
      {
        food_id: 60,
        macros: {
          kcal: 52,
          protein: 0.3,
          fat: 0.2,
          carbs: 14,
          fiber: 2,
          sodium: 0,
        },
      },
    ],
  })
  vi.mocked(updatePlate).mockResolvedValue(edited(mockAc1Plates[0]))
  vi.mocked(updatePlateComponent).mockResolvedValue(edited(mockAc1Plates[0]))
  vi.mocked(deletePlateComponent).mockResolvedValue(edited(mockAc1Plates[0]))
  vi.mocked(deletePlate).mockResolvedValue(edited(mockRemovedBatch))
  vi.mocked(updateSession).mockResolvedValue(noIssues(mockSession))
  vi.mocked(putFeedback).mockResolvedValue({
    plate_id: 1,
    status: "loved",
    rated_at: "2026-11-02T20:00:00Z",
  })
  vi.mocked(deleteFeedback).mockResolvedValue(undefined)
  vi.mocked(setAvailabilityOverride).mockResolvedValue({
    issues: mockNoIssues,
    cell: { ...mockPlan.cells[0], mode: "none" },
    removed: mockRemovedBatch.removed,
  })
})

describe("PlateSheet: keeping a broken rule", () => {
  const cooks = (accepted: boolean): Issue => ({
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-01",
    params: { count: 3, max: 2 },
    accepted,
  })
  const text = "3 cooking occasions on this day; your limit is 2."

  it("an open rule offers Keep it, which accepts it", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    const issue = cooks(false)
    await renderSheet({ ...mockPlan, issues: [issue] })
    const row = within(screen.getByTestId("sheet-issues")).getByRole("listitem")
    expect(row).toHaveTextContent(text)
    expect(row).toHaveClass("border-warning/60")
    expect(within(row).queryByTestId("issue-kept")).not.toBeInTheDocument()
    const keep = within(row).getByRole("button", { name: "Keep it" })
    expect(keep).toHaveAccessibleDescription(text)
    keep.focus()
    await userEvent.keyboard("{Enter}")
    await waitFor(() =>
      expect(acceptIssue).toHaveBeenCalledWith(
        mockPlan.window.start,
        issue,
        today.iso
      )
    )
  })

  it("a kept rule is grey, says so and offers to take it back", async () => {
    vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
    const issue = cooks(true)
    await renderSheet({ ...mockPlan, issues: [issue] })
    const row = within(screen.getByTestId("sheet-issues")).getByRole("listitem")
    expect(row).toHaveTextContent(text)
    expect(row).toHaveAttribute("data-kept")
    expect(row).not.toHaveClass("border-warning/60")
    expect(within(row).getByTestId("issue-kept")).toHaveTextContent(
      "Kept on purpose"
    )
    await userEvent.click(
      within(row).getByRole("button", { name: "Don't keep" })
    )
    await waitFor(() =>
      expect(unacceptIssue).toHaveBeenCalledWith(mockPlan.window.start, issue)
    )
  })

  it("says so when keeping fails", async () => {
    vi.mocked(acceptIssue).mockRejectedValue(new Error("offline"))
    await renderSheet({ ...mockPlan, issues: [cooks(false)] })
    await userEvent.click(screen.getByRole("button", { name: "Keep it" }))
    await waitFor(() =>
      expect(toastMock.error).toHaveBeenCalledWith(
        "Couldn't keep it. The problem is still open."
      )
    )
  })

  it("a past week explains the rule and offers nothing", async () => {
    await renderSheet({ ...mockPlan, issues: [cooks(false)] }, SUNDAY, true)
    expect(screen.getByTestId("sheet-issues")).toHaveTextContent(text)
    expect(
      screen.queryByRole("button", { name: "Keep it" })
    ).not.toBeInTheDocument()
  })

  it("a past week still says that a rule was kept", async () => {
    await renderSheet({ ...mockPlan, issues: [cooks(true)] }, SUNDAY, true)
    expect(screen.getByTestId("issue-kept")).toHaveTextContent(
      "Kept on purpose"
    )
    expect(
      screen.queryByRole("button", { name: "Don't keep" })
    ).not.toBeInTheDocument()
  })
})

describe("PlateSheet", () => {
  it("shows the batch badge, the components and the batch controls", async () => {
    await renderSheet()
    expect(screen.getByText("Cook × 6")).toBeVisible()
    expect(screen.getByText("Chili")).toBeVisible()
    expect(screen.getByRole("group", { name: "Eaters" })).toHaveTextContent("2")
    expect(screen.getByTestId("batch-section")).toHaveTextContent(
      "Covers Sun dinner, Mon lunch, Mon dinner"
    )
  })

  it("edits eaters in steps of a half", async () => {
    await renderSheet()
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Eaters" })
    )
    await waitFor(() =>
      expect(updatePlate).toHaveBeenCalledWith(1, { eaters: 2.5 })
    )
  })

  it("offers Undo for a change of eaters, back to the value before the clicks", async () => {
    await renderSheet()
    const more = screen.getByRole("button", { name: "Increase Eaters" })
    await userEvent.click(more)
    await waitFor(() =>
      expect(updatePlate).toHaveBeenCalledWith(1, { eaters: 2.5 })
    )
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Eaters changed",
        expect.objectContaining({ id: "eaters-1" })
      )
    )
    const { action } = toastMock.mock.calls.at(-1)![1] as {
      action: { onClick: () => void }
    }
    action.onClick()
    await waitFor(() =>
      expect(updatePlate).toHaveBeenLastCalledWith(1, { eaters: 2 })
    )
  })

  it("a change of eaters that breaks a rule shows one notice; its Undo raises none", async () => {
    editHighlight.clear()
    const broke: EditIssues = {
      new: [
        {
          rule: "H9",
          code: "kcal_below_floor",
          severity: "violation",
          date: "2026-11-01",
          params: { kcal: 900, floor_kcal: 1500 },
        },
      ],
      worsened: [],
      checked: true,
    }
    // The Undo's own response names a rule too (the edit had fixed it).
    vi.mocked(updatePlate).mockResolvedValue(
      edited(mockAc1Plates[0], undefined, broke)
    )
    await renderSheet()
    await userEvent.click(
      screen.getByRole("button", { name: "Increase Eaters" })
    )
    await waitFor(() => expect(toastMock).toHaveBeenCalledTimes(1))
    const [title, opts] = toastMock.mock.calls[0] as [
      string,
      { duration: number; action: { onClick: () => void } },
    ]
    expect(title).toMatch(/This day is under the minimum/)
    expect(opts.duration).toBe(Infinity)
    opts.action.onClick()
    await waitFor(() =>
      expect(updatePlate).toHaveBeenLastCalledWith(1, { eaters: 2 })
    )
    await waitFor(() => expect(updatePlate).toHaveBeenCalledTimes(2))
    expect(toastMock).toHaveBeenCalledTimes(1)
    expect(editHighlight.get()).toBeNull()
  })

  it("edits a recipe's portions per eater in quarters", async () => {
    await renderSheet()
    await userEvent.click(
      screen.getByRole("button", {
        name: "Increase Portions of Chili per eater",
      })
    )
    await waitFor(() =>
      expect(updatePlateComponent).toHaveBeenCalledWith(1, 9, {
        portions: 1.25,
      })
    )
  })

  it("marks a recipe that needs a step before the cook day", async () => {
    vi.mocked(getFood).mockResolvedValue({
      ...mockChili,
      prep_ahead: { kind: "marinate", hours: 4 },
    })
    await renderSheet()
    expect((await screen.findAllByTestId("prep-ahead"))[0]).toHaveTextContent(
      "Start 4 h ahead: marinate"
    )
  })

  // F4-AC8: kcal for one eater follow portions, not eaters.
  it("shows macros for one eater", async () => {
    const plate = mockAc1Plates[0]
    await renderSheet(planWith({ ...plate, eaters: 3 }))
    expect(await screen.findByTestId("sheet-kcal")).toHaveTextContent(
      "520 kcal"
    )
  })

  it("scales the macros with portions", async () => {
    const plate = mockAc1Plates[0]
    const larger = {
      ...plate,
      components: [{ ...plate.components[0], portions: 1.5 }],
    }
    await renderSheet(planWith(larger))
    expect(await screen.findByTestId("sheet-kcal")).toHaveTextContent(
      "780 kcal"
    )
  })

  // F4-AC8: a leaf's amount and unit per eater.
  it("edits a leaf's amount and saves it", async () => {
    const plate = {
      ...mockAc1Plates[0],
      components: [
        ...mockAc1Plates[0].components,
        mockPlateComponent({
          id: 30,
          plate_id: 1,
          food_id: 60,
          food_name: "Apple",
          kind: "leaf",
          role: null,
          portions: undefined,
          cook_session_id: undefined,
          amount: 150,
          unit: "g",
          grams: 150,
          sort_order: 1,
        }),
      ],
    }
    await renderSheet(planWith(plate))
    const amount = await screen.findByTestId("quantity-unit-amount")
    expect(amount).toHaveValue(150)
    expect(await screen.findByTestId("sheet-kcal")).toHaveTextContent(
      "598 kcal"
    )
    await userEvent.clear(amount)
    await userEvent.type(amount, "200")
    await userEvent.click(screen.getByRole("button", { name: "Update amount" }))
    await waitFor(() =>
      expect(updatePlateComponent).toHaveBeenCalledWith(1, 30, {
        amount: 200,
        unit: "g",
      })
    )
  })

  it("swaps and removes components", async () => {
    const { onPick } = await renderSheet()
    await userEvent.click(screen.getByRole("button", { name: "Swap Chili" }))
    expect(onPick).toHaveBeenCalledWith({
      kind: "swap",
      plateId: 1,
      componentId: 9,
      name: "Chili",
    })
    await userEvent.click(screen.getByRole("button", { name: "Remove Chili" }))
    await waitFor(() => expect(deletePlateComponent).toHaveBeenCalledWith(1, 9))
    await userEvent.click(screen.getByRole("button", { name: "Add food" }))
    expect(onPick).toHaveBeenLastCalledWith({ kind: "add", plateId: 1 })
  })

  // F4-AC9: the two statuses (no "Didn't eat it", plan redesign D4), and a
  // second tap clears.
  it.each([
    ["Loved", "loved"],
    ["Not again", "disliked"],
  ] as const)("records %s as %s", async (label, status) => {
    await renderSheet()
    await userEvent.click(screen.getByRole("button", { name: label }))
    await waitFor(() => expect(putFeedback).toHaveBeenCalledWith(1, { status }))
  })

  it("clears the active feedback", async () => {
    const plate = {
      ...mockAc1Plates[0],
      feedback: {
        status: "disliked" as const,
        note: null,
        rated_at: "2026-11-02T20:00:00Z",
      },
    }
    await renderSheet(planWith(plate))
    const active = screen.getByRole("button", { name: "Not again" })
    expect(active).toHaveAttribute("aria-pressed", "true")
    await userEvent.click(active)
    await waitFor(() => expect(deleteFeedback).toHaveBeenCalledWith(1))
    expect(putFeedback).not.toHaveBeenCalled()
  })

  it("asks How was it? only for a plate dated today or earlier", async () => {
    today.iso = "2026-10-31"
    const { unmount } = await renderSheet()
    expect(screen.queryByTestId("feedback-loved")).toBeNull()
    unmount()

    today.iso = "2026-11-01"
    await renderSheet()
    expect(screen.getByTestId("feedback-loved")).toBeVisible()
  })

  it("offers Cook N more for a deficit", async () => {
    const short = {
      ...mockSession,
      portions: 4,
      consumed: 6,
      warnings: [{ code: "deficit" as const, plate_id: null }],
    }
    await renderSheet({ ...mockPlan, sessions: [short] })
    const warnings = screen.getByTestId("sheet-warnings")
    expect(warnings).toHaveTextContent("Chili is 2 portions short.")
    await userEvent.click(
      within(warnings).getByRole("button", { name: "Cook 2 more" })
    )
    await waitFor(() =>
      expect(updateSession).toHaveBeenCalledWith(7, {
        portions: 6,
        frozen_portions: 0,
        note: null,
      })
    )
  })

  it("formats a fractional deficit", async () => {
    const short = {
      ...mockSession,
      portions: 4,
      consumed: 4.5,
      warnings: [{ code: "deficit" as const, plate_id: null }],
    }
    await renderSheet({ ...mockPlan, sessions: [short] })
    const warnings = screen.getByTestId("sheet-warnings")
    expect(warnings).toHaveTextContent("Chili is ½ portions short.")
    expect(warnings).not.toHaveTextContent("0.5")
    expect(
      within(warnings).getByRole("button", { name: "Cook ½ more" })
    ).toBeInTheDocument()
  })

  it("deletes the plate and offers Undo", async () => {
    const { onClose } = await renderSheet()
    await userEvent.click(screen.getByRole("button", { name: "More actions" }))
    await userEvent.click(
      await screen.findByRole("menuitem", { name: "Remove from the plan" })
    )
    await waitFor(() => expect(deletePlate).toHaveBeenCalledWith(1))
    expect(onClose).toHaveBeenCalled()
    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith(
        "Plate removed",
        expect.objectContaining({ duration: 6000 })
      )
    )
  })

  it("hands move, copy and save as routine to the page, closing first", async () => {
    const run = vi.fn()
    const plan = mockPlan
    const { onClose } = await renderSheet(plan, SUNDAY, false, {
      run,
      canAsk: true,
    })
    for (const [name, command] of [
      ["Move to…", "move"],
      ["Copy to…", "copy"],
      ["Save as routine", "routine"],
    ] as const) {
      await userEvent.click(
        screen.getByRole("button", { name: "More actions" })
      )
      await userEvent.click(await screen.findByRole("menuitem", { name }))
      expect(run).toHaveBeenLastCalledWith(
        expect.objectContaining({ key: SUNDAY }),
        command
      )
    }
    await userEvent.click(
      screen.getByRole("button", { name: "Ask the assistant" })
    )
    expect(run).toHaveBeenLastCalledWith(
      expect.objectContaining({ key: SUNDAY }),
      "ask"
    )
    expect(onClose).toHaveBeenCalledTimes(4)
  })

  it("allows only feedback in a past window", async () => {
    await renderSheet(mockPlan, SUNDAY, true)
    expect(
      screen.queryByRole("button", { name: "Remove Chili" })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Delete plate" })
    ).not.toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "Increase Eaters" })
    ).toBeDisabled()
    await userEvent.click(screen.getByRole("button", { name: "Loved" }))
    await waitFor(() =>
      expect(putFeedback).toHaveBeenCalledWith(1, { status: "loved" })
    )
  })

  it("saves a typed note when the sheet closes without a blur (Escape)", async () => {
    const { unmount } = await renderSheet()
    await userEvent.type(screen.getByTestId("sheet-note"), "Make it spicy")
    expect(updatePlate).not.toHaveBeenCalled()
    unmount()
    await waitFor(() =>
      expect(updatePlate).toHaveBeenCalledWith(1, { note: "Make it spicy" })
    )
  })

  it("saves a note once when it blurs and then closes", async () => {
    const { unmount } = await renderSheet()
    await userEvent.type(screen.getByTestId("sheet-note"), "Spicy")
    await userEvent.tab()
    unmount()
    await waitFor(() => expect(updatePlate).toHaveBeenCalledTimes(1))
  })
})

describe("PlateSheet: meal actions", () => {
  const MONDAY_LUNCH = "2026-11-02|2"

  beforeEach(() => {
    today.iso = "2026-10-31"
    vi.mocked(getAlternatives).mockResolvedValue({ alternatives: [] })
  })

  it("Something else opens the meal's alternatives, not a planner run", async () => {
    const draft = { ...mockAc1Plates[1], state: "draft" as const }
    await renderSheet(planWith(draft), MONDAY_LUNCH)
    await userEvent.click(
      screen.getByRole("button", { name: "Something else" })
    )
    expect(await screen.findByTestId("alternatives")).toBeInTheDocument()
    await waitFor(() =>
      expect(getAlternatives).toHaveBeenCalledWith(
        mockPlan.window.start,
        expect.objectContaining({ plate_id: draft.id, what: "meal" })
      )
    )
  })

  it("opens straight on the alternatives list when asked (R and S)", async () => {
    const draft = { ...mockAc1Plates[1], state: "draft" as const }
    const plan = planWith(draft)
    const onClose = vi.fn()
    renderWithRouter(
      <PlateSheet
        cell={cellOf(plan, MONDAY_LUNCH)}
        plan={plan}
        readOnly={false}
        running={false}
        freezing={false}
        slotName={(id) => ["", "Breakfast", "Lunch", "Dinner"][id]}
        onPick={vi.fn()}
        onOpenCell={vi.fn()}
        initialAlt="meal"
        onClose={onClose}
      />
    )
    expect(
      await screen.findByRole("heading", { name: "Something else" })
    ).toBeInTheDocument()
  })
})

describe("PlateSheet: the meal's hints", () => {
  const text = "Apple (150 g) is already in the main dish."
  const extra = (accepted: boolean): SoftIssue => ({
    rule: "S9",
    code: "add_on_excess",
    severity: "soft",
    date: "2026-11-01",
    slot_id: 3,
    params: { name: "Apple", grams: 150, reason: "duplicates_main" },
    accepted,
  })
  const cooks: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-01",
    params: { count: 2, max: 1 },
    accepted: false,
  }

  beforeEach(async () => {
    vi.clearAllMocks()
    await i18n.changeLanguage("en")
  })

  it("come below the broken rules, grey, and can be kept", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    const hint = extra(false)
    await renderSheet({ ...mockPlan, issues: [cooks], soft: [hint] })
    const rows = within(screen.getByTestId("sheet-issues")).getAllByRole(
      "listitem"
    )
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveClass("border-warning/60")
    expect(rows[1]).toHaveAttribute("data-testid", "sheet-hint")
    expect(rows[1]).toHaveTextContent(`Hint: ${text}`)
    expect(rows[1]).not.toHaveClass("border-warning/60")
    const keep = within(rows[1]).getByRole("button", { name: "Keep it" })
    expect(keep).toHaveAccessibleDescription(`Hint: ${text}`)
    await userEvent.click(keep)
    await waitFor(() =>
      expect(acceptIssue).toHaveBeenCalledWith(
        mockPlan.window.start,
        hint,
        today.iso
      )
    )
  })

  it("a kept hint says so and can be taken back", async () => {
    vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
    const hint = extra(true)
    await renderSheet({ ...mockPlan, soft: [hint] })
    const row = screen.getByTestId("sheet-hint")
    expect(row).toHaveAttribute("data-kept")
    expect(within(row).getByTestId("issue-kept")).toHaveTextContent(
      "Kept on purpose"
    )
    await userEvent.click(
      within(row).getByRole("button", { name: "Don't keep" })
    )
    await waitFor(() =>
      expect(unacceptIssue).toHaveBeenCalledWith(mockPlan.window.start, hint)
    )
  })

  it("a past week explains the hint and offers nothing", async () => {
    await renderSheet({ ...mockPlan, soft: [extra(false)] }, SUNDAY, true)
    expect(screen.getByTestId("sheet-hint")).toHaveTextContent(text)
    expect(
      screen.queryByRole("button", { name: "Keep it" })
    ).not.toBeInTheDocument()
  })
})

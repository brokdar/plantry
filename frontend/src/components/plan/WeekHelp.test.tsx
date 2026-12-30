import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import type { WeekHelp, WeekWay } from "@/lib/api/meal"
import type { Plan, WeekVerdict } from "@/lib/api/plan"
import i18n from "@/lib/i18n"
import { buildBoard } from "@/lib/plan/board"
import { edited, mockPlan, mockPlate, mockUndo } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/meal", () => ({
  getWeekHelp: vi.fn(),
  replaceComponent: vi.fn(),
  revertPlan: vi.fn(),
}))
vi.mock("@/lib/api/plates", () => ({
  addPlateComponent: vi.fn(),
  deletePlateComponent: vi.fn(),
  updatePlateComponent: vi.fn(),
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), {
    success: vi.fn(),
    error: vi.fn(),
    dismiss: vi.fn(),
  })
)
const toastErrorMock = vi.hoisted(() => vi.fn())
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: toastErrorMock }))

import { getWeekHelp, replaceComponent, revertPlan } from "@/lib/api/meal"
import { updatePlateComponent } from "@/lib/api/plates"

import { WeekSummary } from "./WeekSummary"

// The answers of a running backend, moved to the fixture's meals: Chili
// (food 42) on plates 1 (Sun dinner), 2 and 3 (Mon lunch and dinner).
const portion: WeekWay = {
  plate_id: 2,
  date: "2026-11-02",
  slot_id: 2,
  kind: "portion",
  food_id: 42,
  food: "Chili",
  from: 1.5,
  to: 1.25,
  unit: "portion",
  day_before: { kcal: 2713, protein_g: 127.5 },
  day_after: { kcal: 2542, protein_g: 117.3 },
  week_state_after: "off",
  ops: [{ op: "set_quantity", plate_component_id: 95, portions: 1.25 }],
}
const swap: WeekWay = {
  plate_id: 1,
  date: "2026-11-01",
  slot_id: 3,
  kind: "swap_main",
  food_id: 78,
  food: "Prawn fried rice",
  replaces: 42,
  to: 0.75,
  unit: "portion",
  day_before: { kcal: 2099, protein_g: 153.4 },
  day_after: { kcal: 1973, protein_g: 163.9 },
  week_state_after: "off",
  check_label: [{ name: "Prawns, marinated", allergens: ["celery"] }],
  ops: [
    {
      op: "replace",
      plate_id: 1,
      plate_component_id: 106,
      food_id: 78,
      portions: 0.75,
      session_id: 31,
    },
  ],
}
const add: WeekWay = {
  plate_id: 3,
  date: "2026-11-02",
  slot_id: 3,
  kind: "add",
  food_id: 47,
  food: "Cauliflower",
  to: 100,
  unit: "g",
  day_before: { kcal: 2071, protein_g: 156.8 },
  day_after: { kcal: 2095, protein_g: 157.2 },
  week_state_after: "fits",
  ops: [{ op: "add", plate_id: 3, food_id: 47, amount: 100, unit: "g" }],
}
const library = {
  code: "library_protein" as const,
  params: { enough: 7, mains: 14 },
}
const empty = {
  code: "meals_empty" as const,
  params: { batch: false, cooking_days: 2, cooks_per_day: 1, empty: 12 },
}

/** The fixture with its Sunday short of protein and its Monday over in
 *  calories. */
function planOf(state: WeekVerdict["state"]): Plan {
  const day = (quantity: "kcal" | "protein", s: "low" | "high") => ({
    state: "off" as const,
    figures: [{ quantity, state: s, value: 1, target: 2, unit: "g" as const }],
  })
  return {
    ...mockPlan,
    verdict: { ...mockPlan.verdict!, state, days: 7 },
    days: mockPlan.days.map((d) => ({
      ...d,
      verdict:
        d.date === "2026-11-01"
          ? day("protein", "low")
          : d.date === "2026-11-02"
            ? day("kcal", "high")
            : null,
    })),
  }
}

function renderSummary(state: WeekVerdict["state"] = "off", running = false) {
  const plan = planOf(state)
  const onMark = vi.fn()
  renderWithRouter(
    <WeekSummary
      plan={plan}
      board={buildBoard(plan, i18n)}
      freezing={false}
      running={running}
      onMark={onMark}
    />
  )
  return onMark
}

const button = () =>
  screen.findByRole("button", { name: /What helps|Was hilf/ })
const answer = (help: Partial<WeekHelp>) =>
  vi.mocked(getWeekHelp).mockResolvedValue({ ways: [], causes: [], ...help })

async function open(help: Partial<WeekHelp>) {
  answer(help)
  const user = userEvent.setup()
  const onMark = renderSummary()
  await user.click(await button())
  await waitFor(() =>
    expect(screen.getByTestId("week-help")).toHaveAttribute(
      "aria-busy",
      "false"
    )
  )
  return { user, onMark }
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
})

describe("What helps", () => {
  it.each([
    ["off", false, true],
    ["unjudged", false, true],
    ["near", false, false],
    ["fits", false, false],
    ["off", true, false],
  ] as const)(
    "a week that is %s (running: %s) offers it: %s",
    async (state, running, offered) => {
      renderSummary(state, running)
      await screen.findByTestId("week-verdict")
      expect(screen.queryByTestId("week-hint-help") !== null).toBe(offered)
      expect(getWeekHelp).not.toHaveBeenCalled()
    }
  )

  it("asks on a tap and says each change, what it does to the day and what to read", async () => {
    const { user } = await open({ ways: [swap, portion, add] })
    expect(getWeekHelp).toHaveBeenCalledExactlyOnceWith(mockPlan.window.start)
    expect(screen.getAllByTestId("week-way").map((r) => r.textContent)).toEqual(
      [
        "Sun dinner: ¾ portion of Prawn fried rice instead of Chili.Sun: protein 153 → 164 g, then it fits.Check the label: Prawns, marinated\u00a0(celery)Apply",
        "Mon lunch: 1¼ instead of 1½ portions of Chili.Mon: 2,713 → 2,542 kcal, then it fits.Apply",
        "Mon dinner: Add 100 g of Cauliflower.Mon: 2,071 → 2,095 kcal, then it fits. The whole week fits then.Apply",
      ]
    )
    await user.click(await button())
    expect(screen.queryByTestId("week-help")).toBeNull()
  })

  it("speaks German", async () => {
    await i18n.changeLanguage("de")
    await open({ ways: [swap, portion, add], causes: [library, empty] })
    const text = screen.getByTestId("week-help").textContent
    for (const part of [
      "¾ Portion Prawn fried rice statt Chili.",
      "Eiweiß 153 → 164 g, passt dann.",
      "Schau aufs Etikett: Prawns, marinated\u00a0(Sellerie)",
      "1¼ statt 1½ Portionen Chili.",
      "Dazu 100 g Cauliflower.",
      "Damit passt die ganze Woche.",
      "7 deiner 14 Hauptgerichte haben genug Eiweiß für dein Ziel.",
      "12 Mahlzeiten bleiben leer. Eingestellt: Kochtermine pro Tag 1, Kochtage pro Woche 2, Vorkochen aus.",
    ])
      expect(text).toContain(part)
  })

  it("says so when nothing helps, then the facts with their links", async () => {
    await open({ causes: [library, empty] })
    const region = screen.getByRole("region", { name: "What helps?" })
    expect(region).toHaveTextContent(
      /^Plantry found no single change that brings a day into your range\./
    )
    expect(
      within(region).getByRole("link", { name: "See main dishes" })
    ).toHaveAttribute("href", "/recipes?role=main")
    expect(
      within(region).getByRole("link", { name: "Change cooking" })
    ).toHaveAttribute("href", "/settings/cooking")
  })

  it("marks the meal of the row pointed at or focused", async () => {
    const { user, onMark } = await open({ ways: [swap] })
    await user.hover(screen.getByTestId("week-way"))
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
    await user.unhover(screen.getByTestId("week-way"))
    expect(onMark).toHaveBeenLastCalledWith(null)
    await user.tab()
    expect(onMark).toHaveBeenLastCalledWith(["2026-11-01|3"])
  })

  it("applies a way once on a double tap, asks again and offers one Undo", async () => {
    let save = () => {}
    vi.mocked(updatePlateComponent).mockReturnValue(
      new Promise((resolve) => {
        save = () => resolve(edited(mockPlate()))
      })
    )
    const { user } = await open({ ways: [portion] })
    answer({ ways: [swap] })
    await user.dblClick(screen.getByRole("button", { name: "Apply" }))
    save()
    // The old way is not on offer while the list is asked again.
    await screen.findByText(/Prawn fried rice/)
    expect(updatePlateComponent).toHaveBeenCalledExactlyOnceWith(2, 95, {
      portions: 1.25,
    })
    expect(screen.queryByText(/instead of 1½/)).toBeNull()
    expect(getWeekHelp).toHaveBeenCalledTimes(2)
    await waitFor(() =>
      expect(screen.getByTestId("week-verdict")).toHaveFocus()
    )

    expect(toastMock).toHaveBeenCalledOnce()
    const { action } = toastMock.mock.calls[0][1] as {
      action: { onClick: () => void }
    }
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [], session_ids: [] })
    action.onClick()
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(mockUndo))
    await waitFor(() => expect(getWeekHelp).toHaveBeenCalledTimes(3))
  })

  it("hides the old list while a change of the plan is being looked at, and shows the error of a stale way", async () => {
    const gone = new ApiError(404, "error.not_found")
    vi.mocked(replaceComponent).mockRejectedValue(gone)
    const { user } = await open({ ways: [swap] })
    let answerAgain: (help: WeekHelp) => void = () => {}
    vi.mocked(getWeekHelp).mockReturnValue(
      new Promise((resolve) => (answerAgain = resolve))
    )
    await user.click(screen.getByRole("button", { name: "Apply" }))
    await waitFor(() =>
      expect(toastErrorMock).toHaveBeenCalledWith(gone, expect.anything())
    )
    expect(screen.getByTestId("week-help")).toHaveAttribute("aria-busy", "true")
    expect(screen.getByTestId("week-way").closest(".invisible")).not.toBeNull()
    answerAgain({ ways: [], causes: [] })
    await screen.findByText(/found no single change/)
    expect(screen.queryByTestId("week-way")).toBeNull()
    expect(toastMock).not.toHaveBeenCalled()
  })

  it("says that it could not look, and tries again", async () => {
    vi.mocked(getWeekHelp).mockRejectedValue(new Error("offline"))
    const user = userEvent.setup()
    renderSummary()
    await user.click(await button())
    const alert = await screen.findByRole("alert")
    expect(alert).toHaveTextContent("Plantry couldn't look up what helps.")
    answer({ ways: [portion] })
    await user.click(within(alert).getByRole("button"))
    expect(await screen.findByTestId("week-way")).toBeInTheDocument()
    expect(screen.queryByRole("alert")).toBeNull()
  })
})

import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { Alternative } from "@/lib/api/meal"
import i18n from "@/lib/i18n"
import { edited, mockPlan, mockPlate } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/meal", () => ({
  getAlternatives: vi.fn(),
  replaceComponent: vi.fn(),
  revertPlan: vi.fn(),
}))
vi.mock("@/lib/api/plates", () => ({
  addPlateComponent: vi.fn(),
  deletePlateComponent: vi.fn(),
}))
const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { getAlternatives, replaceComponent } from "@/lib/api/meal"

import { AlternativesPanel, chipConstraints } from "./AlternativesPanel"

const rows: Alternative[] = [
  {
    food_id: 11,
    name: "Dal",
    source: "fresh",
    total_minutes: 25,
    plate_kcal: 540,
    plate_protein_g: 22,
    day_kcal: 1900,
    day_pct: 86,
    cook_occasions_day: 1,
    new_issues: [
      { code: "no_such_code", rule: "S9", severity: "soft", params: {} },
    ] as unknown as Alternative["new_issues"],
    ops: [{ op: "swap", plate_component_id: 3, food_id: 11 }],
  },
  {
    food_id: 12,
    name: "Chili",
    source: "session",
    session_id: 7,
    plate_kcal: 600,
    plate_protein_g: 30,
    day_kcal: 2100,
    cook_occasions_day: 0,
    ops: [{ op: "swap", plate_component_id: 3, food_id: 12 }],
  },
]

function renderPanel(onDone = vi.fn()) {
  renderWithRouter(
    <AlternativesPanel
      plan={mockPlan}
      plateId={3}
      date="2026-11-02"
      target={{ what: "meal", title: "Something else" }}
      describe={() => undefined}
      onBack={vi.fn()}
      onDone={onDone}
    />
  )
  return onDone
}

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(getAlternatives).mockResolvedValue({ alternatives: rows })
})

describe("chipConstraints", () => {
  it("maps each chip to its constraint and nothing to undefined", () => {
    expect(chipConstraints(new Set(), 700)).toBeUndefined()
    expect(
      chipConstraints(
        new Set(["quicker", "vegetarian", "protein", "lighter"]),
        700
      )
    ).toEqual({
      max_minutes: 30,
      diet: "vegetarian",
      min_protein_g: 25,
      max_kcal: 700,
    })
  })

  it("Lighter needs a kcal share", () => {
    expect(chipConstraints(new Set(["lighter"]), undefined)).toBeUndefined()
  })
})

describe("AlternativesPanel", () => {
  it("shows each row's minutes, kcal, effect on the day and badge", async () => {
    renderPanel()
    const list = await screen.findAllByTestId("alt-row")
    expect(list).toHaveLength(2)
    expect(within(list[0]).getByText("Dal")).toBeInTheDocument()
    expect(within(list[0]).getByText("Adds a cooking")).toBeInTheDocument()
    expect(list[0]).toHaveTextContent("25 min")
    expect(list[0]).toHaveTextContent("540")
    expect(list[0]).toHaveTextContent("Day 86 %")
    expect(within(list[1]).getByText("Eats a batch")).toBeInTheDocument()
    expect(list[1]).toHaveTextContent("Day 2,100 kcal")
  })

  it("asks the backend for the plate and refetches with a chip's constraint", async () => {
    renderPanel()
    await screen.findAllByTestId("alt-row")
    expect(getAlternatives).toHaveBeenLastCalledWith(
      mockPlan.window.start,
      expect.objectContaining({ plate_id: 3, what: "meal" })
    )
    const quicker = screen.getByRole("button", { name: "Quicker" })
    await userEvent.click(quicker)
    expect(quicker).toHaveAttribute("aria-pressed", "true")
    await waitFor(() =>
      expect(getAlternatives).toHaveBeenLastCalledWith(
        mockPlan.window.start,
        expect.objectContaining({ constraints: { max_minutes: 30 } })
      )
    )
    await userEvent.click(screen.getByRole("button", { name: "Vegetarian" }))
    await waitFor(() =>
      expect(getAlternatives).toHaveBeenLastCalledWith(
        mockPlan.window.start,
        expect.objectContaining({
          constraints: { max_minutes: 30, diet: "vegetarian" },
        })
      )
    )
  })

  it("choosing a row applies it, offers Undo and closes", async () => {
    vi.mocked(replaceComponent).mockResolvedValue(
      edited({ plates: [mockPlate()], session_ids: [] })
    )
    const onDone = renderPanel()
    const list = await screen.findAllByTestId("alt-row")
    await userEvent.click(list[0])
    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(replaceComponent).toHaveBeenCalledWith(3, {
      plate_component_id: 3,
      food_id: 11,
    })
    expect(toastMock).toHaveBeenCalledWith("Meal changed", expect.anything())
  })

  it("disables the chips and rows while a row is being applied", async () => {
    vi.mocked(replaceComponent).mockReturnValue(new Promise(() => {}))
    renderPanel()
    const list = await screen.findAllByTestId("alt-row")
    await userEvent.click(list[0])
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Quicker" })).toBeDisabled()
    )
    expect(screen.getByRole("button", { name: "Vegetarian" })).toBeDisabled()
    for (const row of screen.getAllByTestId("alt-row"))
      expect(row).toBeDisabled()
  })

  it("badges a cook_at row with the cell it cooks on and applies it as one replace", async () => {
    vi.mocked(getAlternatives).mockResolvedValue({
      alternatives: [
        {
          food_id: 13,
          name: "Soup",
          source: "cook_at",
          cook_at: { date: "2026-11-03", slot_id: 3 },
          total_minutes: 35,
          plate_kcal: 450,
          plate_protein_g: 20,
          day_kcal: 1900,
          cook_occasions_day: 0,
          ops: [
            {
              op: "replace",
              plate_id: 3,
              plate_component_id: 3,
              food_id: 13,
              cook_at: { date: "2026-11-03", slot_id: 3 },
              portions: 1,
            },
          ],
        },
      ],
    })
    vi.mocked(replaceComponent).mockResolvedValue(
      edited({ plates: [mockPlate()], session_ids: [] })
    )
    const onDone = renderPanel()
    const row = await screen.findByTestId("alt-row")
    expect(within(row).getByText("Cooked with Tue dinner")).toBeInTheDocument()
    expect(row).toHaveTextContent("35 min")
    await userEvent.click(row)
    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(replaceComponent).toHaveBeenCalledTimes(1)
    expect(replaceComponent).toHaveBeenCalledWith(3, {
      plate_component_id: 3,
      food_id: 13,
      cook_at: { date: "2026-11-03", slot_id: 3 },
      portions: 1,
    })
  })

  it("says so when nothing fits", async () => {
    vi.mocked(getAlternatives).mockResolvedValue({ alternatives: [] })
    renderPanel()
    expect(
      await screen.findByText("Nothing fits. Try fewer filters.")
    ).toBeInTheDocument()
  })

  it("says why in plain words when the list is empty with a reason", async () => {
    vi.mocked(getAlternatives).mockResolvedValue({
      alternatives: [],
      empty_reason: {
        candidates: 9,
        dropped: {
          "H2.too_many_cook_occasions": 5,
          "H8.variety_repeat": 2,
          "H9.kcal_below_floor": 1,
          "H1.missing_plate": 1,
          "S7.week_meat_above_dge": 3,
        },
      },
    })
    renderPanel()
    expect(await screen.findByTestId("alt-empty")).toHaveTextContent(
      "Nothing fits. Of 9 matching dishes: would add a cooking over your limit (5), would put the week over the recommended meat amount (3), eaten recently (2), would leave a meal with no plate or too many (1), day would fall under its minimum (1)."
    )
  })

  it("shows the load error", async () => {
    vi.mocked(getAlternatives).mockRejectedValue(new Error("down"))
    renderPanel()
    expect(
      await screen.findByText("Couldn't load the alternatives.")
    ).toBeInTheDocument()
  })

  // A dish a rule keeps out of the list is shown below it with the rule, and
  // can still be chosen.
  describe("blocked dishes", () => {
    const blocked = (id: number, name: string): Alternative => ({
      food_id: id,
      name,
      source: "fresh",
      total_minutes: 40,
      plate_kcal: 700,
      plate_protein_g: 30,
      day_kcal: 2000,
      cook_occasions_day: 1,
      breaks: [
        {
          rule: "H2",
          code: "too_many_cook_occasions",
          severity: "violation",
          date: "2026-11-03",
          params: { count: 2, max: 1 },
        },
      ],
      ops: [{ op: "swap", plate_component_id: 3, food_id: id }],
    })

    it("lists them below the clean rows with the rule in the user's words", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: rows,
        blocked: [blocked(21, "Lasagne")],
      })
      renderPanel()
      expect(await screen.findAllByTestId("alt-row")).toHaveLength(2)
      const group = screen.getByTestId("alt-blocked")
      const toggle = within(group).getByRole("button", {
        name: "Breaks one of your rules (1)",
      })
      expect(toggle).toHaveAttribute("aria-expanded", "true")
      const row = within(group).getByTestId("alt-blocked-row")
      expect(row).toHaveTextContent("Lasagne")
      expect(row).toHaveTextContent(
        "Tuesday: 2 cooking occasions on this day; your limit is 1."
      )
      expect(screen.queryByTestId("alt-only-blocked")).not.toBeInTheDocument()
    })

    it("folds a long group until it is opened", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: rows,
        blocked: [21, 22, 23, 24].map((id) => blocked(id, `Dish ${id}`)),
      })
      renderPanel()
      await screen.findAllByTestId("alt-row")
      const toggle = screen.getByRole("button", {
        name: "Breaks one of your rules (4)",
      })
      expect(toggle).toHaveAttribute("aria-expanded", "false")
      expect(screen.queryAllByRole("button", { name: /Dish 2/ })).toHaveLength(
        0
      )
      await userEvent.click(toggle)
      expect(toggle).toHaveAttribute("aria-expanded", "true")
      expect(screen.getAllByTestId("alt-blocked-row")).toHaveLength(4)
    })

    it("with no clean dish the group is open and says why the list is empty", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: [],
        blocked: [21, 22, 23, 24].map((id) => blocked(id, `Dish ${id}`)),
        empty_reason: {
          candidates: 4,
          dropped: { "H2.too_many_cook_occasions": 4 },
        },
      })
      renderPanel()
      expect(await screen.findByTestId("alt-only-blocked")).toHaveTextContent(
        "Nothing here fits without breaking one of your rules."
      )
      expect(screen.queryByTestId("alt-empty")).not.toBeInTheDocument()
      expect(screen.getAllByTestId("alt-blocked-row")).toHaveLength(4)
    })

    it("choosing one replaces the meal like any other row", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: rows,
        blocked: [blocked(21, "Lasagne")],
      })
      vi.mocked(replaceComponent).mockResolvedValue(
        edited({ plates: [mockPlate()], session_ids: [] })
      )
      const onDone = renderPanel()
      await userEvent.click(await screen.findByTestId("alt-blocked-row"))
      await waitFor(() => expect(onDone).toHaveBeenCalled())
      expect(replaceComponent).toHaveBeenCalledWith(3, {
        plate_component_id: 3,
        food_id: 21,
      })
    })

    it("words the group in German", async () => {
      await i18n.changeLanguage("de")
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: [],
        blocked: [blocked(21, "Lasagne")],
      })
      renderPanel()
      const group = await screen.findByTestId("alt-blocked")
      expect(group).toHaveTextContent(
        "Hier passt nichts, ohne gegen eine deiner Regeln zu verstoßen."
      )
      expect(group).toHaveTextContent(
        "Dienstag: 2-mal kochen an diesem Tag, vorgesehen ist höchstens 1-mal."
      )
    })
  })
})

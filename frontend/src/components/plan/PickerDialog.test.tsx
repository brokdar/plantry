import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { listFoods, type Food } from "@/lib/api/foods"
import {
  getAlternatives,
  replaceComponent,
  type Alternative,
} from "@/lib/api/meal"
import { createPlate } from "@/lib/api/plates"
import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import type { DescribeAlsoChanged } from "@/lib/queries/meal"
import { toast } from "@/lib/toast"
import { mockPlan, mockUndo, mockNoIssues } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { PickerDialog } from "./PickerDialog"

vi.mock("@/lib/toast", () => ({ toast: vi.fn(), toastError: vi.fn() }))
vi.mock("@/lib/api/foods", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/foods")>()),
  listFoods: vi.fn(),
}))
vi.mock("@/lib/api/meal", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/meal")>()),
  getAlternatives: vi.fn(),
  replaceComponent: vi.fn(),
}))
vi.mock("@/lib/api/plates", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/plates")>()),
  createPlate: vi.fn(() => Promise.resolve({ id: 99 })),
}))

function food(
  id: number,
  name: string,
  kcal: number,
  protein: number,
  minutes: number
): Food {
  return {
    id,
    name,
    kind: "composed",
    role: "main",
    image_path: null,
    favorite: false,
    archived: false,
    diet_class: id === 3 ? "vegetarian" : "omnivore",
    diet_class_source: "auto",
    no_cook: false,
    no_cook_source: "derived",
    created_at: "",
    updated_at: "",
    prep_minutes: 10,
    cook_minutes: minutes - 10,
    last_eaten: null,
    times_cooked: 0,
    per_portion: { kcal, protein, complete: true },
  } as Food
}

function cell(key: string): BoardCell {
  const found = buildBoard(mockPlan, i18n)
    .days.flatMap((d) => d.cells)
    .find((c) => c.key === key)
  if (!found) throw new Error(key)
  return found
}

function renderPicker(c: BoardCell, describe?: DescribeAlsoChanged) {
  const Wrapper = createHookWrapper()
  render(
    <Wrapper>
      <PickerDialog
        plan={mockPlan}
        cell={c}
        where={() => "Sat Breakfast"}
        tab="recipe"
        onClose={vi.fn()}
        describe={describe}
      />
    </Wrapper>
  )
}

const names = async () =>
  (await screen.findAllByTestId("picker-row")).map(
    (r) => within(r).getByText(/./, { selector: "b" }).textContent
  )

beforeEach(async () => {
  vi.clearAllMocks()
  await i18n.changeLanguage("en")
  vi.mocked(listFoods).mockResolvedValue({
    items: [
      food(1, "Pancakes", 600, 20, 15),
      food(2, "Chicken pan", 440, 31, 30),
      food(3, "Falafel", 338, 16, 40),
    ],
    total: 3,
  })
})

describe("PickerDialog", () => {
  it("lists the library on an empty slot, most protein first, with the day after", async () => {
    renderPicker(cell("2026-10-31|1"))
    expect(
      screen.getByRole("dialog", { name: "Sat Breakfast: choose a dish" })
    ).toBeInTheDocument()
    expect(await names()).toEqual(["Chicken pan", "Pancakes", "Falafel"])
    // The day has no meal yet (0 kcal) of its 2,200 kcal target.
    expect(screen.getAllByTestId("picker-row")[0]).toHaveTextContent(
      "440 kcal · P 31 g · 10 min prep · 20 min cooking · day after: 20 % of target"
    )
  })

  it("loads every page of a library past one page", async () => {
    vi.mocked(listFoods)
      .mockResolvedValueOnce({
        items: [food(1, "Pancakes", 600, 20, 15)],
        total: 2,
      })
      .mockResolvedValueOnce({
        items: [food(2, "Chicken pan", 440, 31, 30)],
        total: 2,
      })
    renderPicker(cell("2026-10-31|1"))
    expect(await names()).toEqual(["Chicken pan", "Pancakes"])
    expect(vi.mocked(listFoods).mock.calls.map(([p]) => p?.offset)).toEqual([
      0, 1,
    ])
  })

  it("re-sorts by a filter chip", async () => {
    renderPicker(cell("2026-10-31|1"))
    await names()
    await userEvent.click(screen.getByRole("button", { name: "Lighter" }))
    expect(await names()).toEqual(["Falafel", "Chicken pan", "Pancakes"])
    await userEvent.click(screen.getByRole("button", { name: "Quicker" }))
    expect(await names()).toEqual(["Pancakes", "Chicken pan", "Falafel"])
  })

  it("places the picked dish on the slot", async () => {
    renderPicker(cell("2026-10-31|1"))
    await userEvent.click((await screen.findAllByTestId("picker-row"))[0])
    await waitFor(() =>
      expect(createPlate).toHaveBeenCalledWith({
        date: "2026-10-31",
        slot_id: 1,
        components: [{ food_id: 2, portions: 1 }],
      })
    )
  })

  it("lists a meal's verified alternatives", async () => {
    vi.mocked(getAlternatives).mockResolvedValue({
      alternatives: [
        {
          food_id: 2,
          name: "Chicken pan",
          source: "fresh",
          total_minutes: 30,
          plate_kcal: 440,
          plate_protein_g: 31,
          day_kcal: 1500,
          day_pct: 68,
          cook_occasions_day: 1,
          ops: [],
        },
      ],
    })
    renderPicker(cell("2026-11-01|3"))
    expect(
      screen.getByRole("dialog", { name: "Sat Breakfast: something else" })
    ).toBeInTheDocument()
    expect(await names()).toEqual(["Chicken pan"])
    expect(screen.getByTestId("picker-row")).toHaveTextContent(
      "day after: 68 % of target"
    )
    expect(getAlternatives).toHaveBeenCalledWith(
      "2026-10-31",
      expect.objectContaining({ what: "meal", limit: 10 })
    )
  })

  // Replacing the cooking meal of a batch moves the batch's cooking to its
  // next meal; the picker's toast said only "Meal changed".
  it("says in the Undo toast what a replacement changed beyond the meal", async () => {
    vi.mocked(getAlternatives).mockResolvedValue({
      alternatives: [
        {
          food_id: 2,
          name: "Chicken pan",
          source: "fresh",
          total_minutes: 30,
          plate_kcal: 440,
          plate_protein_g: 31,
          day_kcal: 1500,
          day_pct: 68,
          cook_occasions_day: 1,
          ops: [{ op: "swap", plate_component_id: 1, food_id: 2, portions: 1 }],
        },
      ],
    })
    const moved = {
      session_id: 7,
      plate_id: 2,
      date: "2026-11-02",
      slot_id: 2,
      what: "cook_moved" as const,
      from_date: "2026-11-01",
      from_slot_id: 3,
    }
    vi.mocked(replaceComponent).mockResolvedValue({
      issues: mockNoIssues,
      plates: [],
      session_ids: [],
      also_changed: [moved],
      undo: mockUndo,
    })
    const describe = vi.fn(() => "Chili will now be cooked Mon lunch")
    renderPicker(cell("2026-11-01|3"), describe)
    await userEvent.click(await screen.findByTestId("picker-row"))
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith(
        "Meal changed",
        expect.objectContaining({
          description: "Chili will now be cooked Mon lunch",
        })
      )
    )
    expect(describe).toHaveBeenCalledWith([moved])
  })

  // A dish a rule keeps out is listed below with the rule; with nothing
  // clean the group replaces "No dish fits here."
  describe("blocked dishes", () => {
    const lasagne: Alternative = {
      food_id: 9,
      name: "Lasagne",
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
          date: "2026-11-02",
          params: { count: 2, max: 1 },
        },
      ],
      ops: [{ op: "swap", plate_component_id: 1, food_id: 9, portions: 1 }],
    }
    const clean: Alternative = {
      food_id: 2,
      name: "Chicken pan",
      source: "fresh",
      total_minutes: 30,
      plate_kcal: 440,
      plate_protein_g: 31,
      day_kcal: 1500,
      cook_occasions_day: 1,
      ops: [],
    }

    it("lists them below the clean dishes with the rule", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: [clean],
        blocked: [lasagne],
      })
      renderPicker(cell("2026-11-01|3"))
      expect(await names()).toEqual(["Chicken pan"])
      const group = screen.getByTestId("alt-blocked")
      expect(
        within(group).getByRole("button", {
          name: "Breaks one of your rules (1)",
        })
      ).toHaveAttribute("aria-expanded", "true")
      expect(within(group).getByTestId("alt-blocked-row")).toHaveTextContent(
        "Monday: 2 cooking occasions on this day; your limit is 1."
      )
    })

    it("with no clean dish it explains the empty list and a pick replaces the meal", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: [],
        blocked: [lasagne],
      })
      vi.mocked(replaceComponent).mockResolvedValue({
        issues: mockNoIssues,
        plates: [],
        session_ids: [],
        also_changed: [],
        undo: mockUndo,
      })
      renderPicker(cell("2026-11-01|3"))
      expect(await screen.findByTestId("alt-only-blocked")).toHaveTextContent(
        "Nothing here fits without breaking one of your rules."
      )
      expect(screen.queryByText("No dish fits here.")).not.toBeInTheDocument()
      await userEvent.click(screen.getByTestId("alt-blocked-row"))
      await waitFor(() =>
        expect(replaceComponent).toHaveBeenCalledWith(
          expect.any(Number),
          expect.objectContaining({ plate_component_id: 1, food_id: 9 })
        )
      )
    })

    it("shows a blocked batch under Leftover", async () => {
      vi.mocked(getAlternatives).mockResolvedValue({
        alternatives: [],
        blocked: [{ ...lasagne, source: "session", session_id: 4 }],
      })
      renderPicker(cell("2026-11-01|3"))
      await waitFor(() => expect(getAlternatives).toHaveBeenCalled())
      expect(await screen.findByText("No dish fits here.")).toBeInTheDocument()
      await userEvent.click(screen.getByTestId("picker-tab-rest"))
      expect(await screen.findByTestId("alt-blocked-row")).toHaveTextContent(
        "Lasagne"
      )
      expect(
        screen.queryByText("No batch keeps until this day.")
      ).not.toBeInTheDocument()
    })
  })
})

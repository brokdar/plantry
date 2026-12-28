import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { TooltipProvider } from "@/components/ui/tooltip"
import { mockKitchen, mockSettingsList, mockTimeSlots } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/settings", () => ({
  listSettings: vi.fn(),
  setSetting: vi.fn(),
  clearSetting: vi.fn(),
  listAIModels: vi.fn(),
  getSystemInfo: vi.fn(),
}))

vi.mock("@/lib/api/kitchen", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/kitchen")>()),
  getKitchen: vi.fn(),
}))
vi.mock("@/lib/api/slots", () => ({
  listTimeSlots: vi.fn(),
  updateTimeSlot: vi.fn(),
}))
vi.mock("@/lib/toast", () => ({ toastError: vi.fn() }))

import { getKitchen } from "@/lib/api/kitchen"
import { listSettings, setSetting } from "@/lib/api/settings"
import { listTimeSlots, updateTimeSlot } from "@/lib/api/slots"
import { toastError } from "@/lib/toast"

import { CookingSection } from "./CookingSection"

/** A settings "server": GET returns what PUT stored. */
function withValues(values: Record<string, string> = {}) {
  const stored = { ...values }
  vi.mocked(listSettings).mockImplementation(async () =>
    mockSettingsList(
      Object.entries(stored).map(([key, value]) => ({
        key,
        value,
        source: "db" as const,
      }))
    )
  )
  vi.mocked(setSetting).mockImplementation(async (key, value) => {
    stored[key] = value
  })
}

/** A slots "server": GET returns what PUT stored. */
function withSlots() {
  let slots = mockTimeSlots.map((s) => ({ ...s, takes_batch: true }))
  vi.mocked(listTimeSlots).mockImplementation(async () => ({ items: slots }))
  vi.mocked(updateTimeSlot).mockImplementation(async (id, input) => {
    slots = slots.map((s) =>
      s.id === id
        ? { ...s, ...input, takes_batch: input.takes_batch ?? s.takes_batch }
        : s
    )
    return slots.find((s) => s.id === id)!
  })
  return {
    rename: (id: number, name_key: string) => {
      slots = slots.map((s) => (s.id === id ? { ...s, name_key } : s))
    },
  }
}

const cookOn = (cook_days: number[]) =>
  vi.mocked(getKitchen).mockResolvedValue({ ...mockKitchen, cook_days })

function renderSection() {
  return renderWithRouter(
    <TooltipProvider>
      <CookingSection />
    </TooltipProvider>
  )
}

/** The setting row whose label is `label`. */
function row(label: string) {
  const el = screen.getByText(label, { selector: "p, label" })
  return el.closest(".grid") as HTMLElement
}

describe("CookingSection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    withValues()
    withSlots()
    cookOn([0, 1, 2, 3, 4, 5, 6])
  })

  it("renders every field with its default and effect line", async () => {
    renderSection()
    await screen.findByText("Cooking sessions per day")
    expect(
      screen.getByText("Plantry plans at most 1 cooking session per day.")
    ).toBeInTheDocument()
    expect(screen.getByLabelText("Batch cooking")).toBeChecked()
    expect(
      screen.getByText("Plantry cooks larger batches and plans the leftovers.")
    ).toBeInTheDocument()
    expect(
      screen.getByText("Plantry plans leftovers up to 3 days after cooking.")
    ).toBeInTheDocument()
    expect(within(row("Leftovers keep for")).getByText("3 days")).toBeVisible()
    expect(screen.getByLabelText("Freezing")).not.toBeChecked()
    expect(screen.queryByText("Frozen portions keep for")).toBeNull()
    expect(
      screen.getByText("Plantry doesn't repeat a recipe within 3 weeks.")
    ).toBeInTheDocument()
    expect(
      screen.getByText("Plantry plans only from your recipes.")
    ).toBeInTheDocument()
    expect(screen.getByText("You shop on Monday.")).toBeInTheDocument()
    expect(
      screen.getByTestId("plan-anchor-radio-next_shopping_day")
    ).toBeChecked()
    expect(screen.queryByTestId("keep-days-warning")).toBeNull()
  })

  it("changing keep days to 5 saves it and shows the food-safety warning", async () => {
    withValues({ "plan.default_keep_days": "4" })
    const user = userEvent.setup()
    renderSection()
    await user.click(
      await screen.findByRole("button", { name: "Increase Leftovers keep for" })
    )
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith("plan.default_keep_days", "5")
    )
    expect(await screen.findByTestId("keep-days-warning")).toHaveTextContent(
      "Cooked food usually keeps 3 to 4 days in the fridge."
    )
  })

  it("stepping cooking sessions saves the new count and shows Saved", async () => {
    const user = userEvent.setup()
    renderSection()
    await user.click(
      await screen.findByRole("button", {
        name: "Increase Cooking sessions per day",
      })
    )
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith(
        "plan.max_cook_occasions_per_day",
        "2"
      )
    )
    expect(
      await within(row("Cooking sessions per day")).findByText("Saved")
    ).toBeInTheDocument()
  })

  it("shows the dish limit and saves a step of it", async () => {
    const user = userEvent.setup()
    renderSection()
    await screen.findByText("A dish at most")
    expect(
      screen.getByText(
        "Plantry plans a dish as the main course at most 3 times a week."
      )
    ).toBeInTheDocument()
    await user.click(
      screen.getByRole("button", { name: "Increase A dish at most" })
    )
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith(
        "plan.max_dish_meals_per_week",
        "4"
      )
    )
  })

  it("turning freezing on reveals freezer keep days, saved on blur", async () => {
    withValues({ "plan.freezing_enabled": "true" })
    const user = userEvent.setup()
    renderSection()
    const input = await screen.findByTestId("freezer-keep-input")
    expect(input).toHaveValue(90)
    await user.clear(input)
    await user.type(input, "60")
    expect(setSetting).not.toHaveBeenCalled()
    await user.tab()
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith("plan.freezer_keep_days", "60")
    )
  })

  it("rejects a freezer keep value out of range without saving", async () => {
    withValues({ "plan.freezing_enabled": "true" })
    const user = userEvent.setup()
    renderSection()
    const input = await screen.findByTestId("freezer-keep-input")
    await user.clear(input)
    await user.type(input, "400")
    await user.tab()
    expect(
      screen.getByText("Enter a whole number from 1 to 365.")
    ).toBeInTheDocument()
    expect(setSetting).not.toHaveBeenCalled()
  })

  it("toggles batch cooking", async () => {
    const user = userEvent.setup()
    renderSection()
    await user.click(await screen.findByLabelText("Batch cooking"))
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith("plan.batch_cooking", "false")
    )
  })

  it("toggles batch variation", async () => {
    const user = userEvent.setup()
    renderSection()
    expect(
      await screen.findByText(
        "Leftover plates of a batch get a different side, within your nutrition targets."
      )
    ).toBeInTheDocument()
    await user.click(await screen.findByLabelText("Vary batch plates"))
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith("chef.batch_variation", "false")
    )
  })

  describe("cooking days per week", () => {
    it("steps down from no limit and says what the other days eat", async () => {
      const user = userEvent.setup()
      renderSection()
      expect(
        await screen.findByText("Plantry may cook on all your cooking days.")
      ).toBeInTheDocument()
      const less = screen.getByRole("button", {
        name: "Decrease Cooking days per week",
      })
      // Four quick presses count on from each other.
      for (let i = 0; i < 4; i++) await user.click(less)
      expect(
        within(row("Cooking days per week")).getByText("3")
      ).toBeInTheDocument()
      await waitFor(() =>
        expect(setSetting).toHaveBeenLastCalledWith(
          "plan.max_cook_days_per_week",
          "3"
        )
      )
      expect(
        screen.getByText(
          "Plantry cooks on at most 3 days a week and picks the days. On the others you eat leftovers or dishes made without cooking. With so few cooking days, the same dish comes up more often."
        )
      ).toBeInTheDocument()
      expect(screen.queryByTestId("week-days-conflict")).toBeNull()
    })

    it("says that a limit above the cooking days changes nothing", async () => {
      withValues({ "plan.max_cook_days_per_week": "4" })
      cookOn([2, 6])
      renderSection()
      const note = await screen.findByTestId("week-days-conflict")
      expect(note).toHaveTextContent(
        "You only have 2 cooking days anyway, so this limit changes nothing."
      )
      expect(
        within(note).getByRole("link", { name: "Open Kitchen" })
      ).toHaveAttribute("href", "/settings/kitchen")
    })

    it("a failed save toasts and shows the stored limit again", async () => {
      withValues({ "plan.max_cook_days_per_week": "5" })
      vi.mocked(setSetting).mockRejectedValue(new Error("down"))
      const user = userEvent.setup()
      renderSection()
      await user.click(
        await screen.findByRole("button", {
          name: "Decrease Cooking days per week",
        })
      )
      await waitFor(() => expect(toastError).toHaveBeenCalled())
      expect(
        await within(row("Cooking days per week")).findByText("5")
      ).toBeInTheDocument()
    })
  })

  it("batch cooking off beside days without cooking is said at once", async () => {
    cookOn([2, 6])
    const user = userEvent.setup()
    renderSection()
    const batch = await screen.findByLabelText("Batch cooking")
    expect(screen.queryByTestId("batch-conflict")).toBeNull()
    await user.click(batch)
    expect(await screen.findByTestId("batch-conflict")).toHaveTextContent(
      "Batch cooking is off and you cook on 2 of 7 days, so there are no leftovers for the other days."
    )
    expect(batch).not.toBeChecked()
  })

  it("says when leftovers don't last until the next cooking day, until freezing is on", async () => {
    cookOn([5, 6])
    const user = userEvent.setup()
    renderSection()
    expect(await screen.findByTestId("freezing-conflict")).toHaveTextContent(
      "You don't cook on 5 days in a row, but leftovers keep for 3 days. Meals at the end of such a stretch can stay empty."
    )
    await user.click(screen.getByLabelText("Freezing"))
    await waitFor(() =>
      expect(screen.queryByTestId("freezing-conflict")).toBeNull()
    )
  })

  it("the same dish on one day is a choice of three", async () => {
    const user = userEvent.setup()
    renderSection()
    expect(
      await screen.findByText("A dish may be on every meal of a day.")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("radio", { name: "Once" }))
    await waitFor(() =>
      expect(setSetting).toHaveBeenCalledWith(
        "plan.max_dish_meals_per_day",
        "1"
      )
    )
    expect(
      screen.getByText(/A day can still repeat one when nothing else fits/)
    ).toBeInTheDocument()
  })

  describe("takes leftovers", () => {
    it("has a switch per meal and names the meals a day without cooking leaves out", async () => {
      cookOn([2, 6])
      const user = userEvent.setup()
      renderSection()
      const group = await screen.findByRole("group", {
        name: "Takes leftovers",
      })
      expect(within(group).getAllByRole("switch")).toHaveLength(3)
      await user.click(within(group).getByRole("switch", { name: "Breakfast" }))
      expect(screen.queryByTestId("takes-leftovers-conflict")).toBeNull()
      // Two quick changes both hold.
      await user.click(within(group).getByRole("switch", { name: "Lunch" }))
      await user.click(within(group).getByRole("switch", { name: "Dinner" }))
      expect(
        await screen.findByTestId("takes-leftovers-conflict")
      ).toHaveTextContent(
        "Lunch and Dinner take no leftovers, but you cook on 2 of 7 days."
      )
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalledTimes(3))
      for (const s of within(group).getAllByRole("switch"))
        expect(s).not.toBeChecked()
    })

    it("says that the one cooking session of a day goes to the fresh meal", async () => {
      cookOn([2, 6])
      const user = userEvent.setup()
      renderSection()
      await user.click(await screen.findByRole("switch", { name: "Dinner" }))
      expect(await screen.findByTestId("sessions-conflict")).toHaveTextContent(
        '"Cooking sessions per day" is 1, and on a cooking day that one goes to Dinner. Lunch can stay empty.'
      )
      await user.click(
        screen.getByRole("button", {
          name: "Increase Cooking sessions per day",
        })
      )
      await waitFor(() =>
        expect(screen.queryByTestId("sessions-conflict")).toBeNull()
      )
    })

    it("names the weekly limit when that keeps days from cooking", async () => {
      withValues({ "plan.max_cook_days_per_week": "3" })
      const user = userEvent.setup()
      renderSection()
      await user.click(await screen.findByRole("switch", { name: "Dinner" }))
      const note = await screen.findByTestId("takes-leftovers-conflict")
      expect(note).toHaveTextContent('but "Cooking days per week" is 3.')
      // The limit is on this page.
      expect(within(note).queryByRole("link")).toBeNull()
    })

    it("sends the slot as the server has it, with this one field changed", async () => {
      const server = withSlots()
      const user = userEvent.setup()
      renderSection()
      const dinner = await screen.findByRole("switch", { name: "Dinner" })
      // Another tab renamed the meal since.
      server.rename(3, "slot.supper")
      await user.click(dinner)
      await waitFor(() =>
        expect(updateTimeSlot).toHaveBeenCalledWith(3, {
          name_key: "slot.supper",
          icon: "Moon",
          sort_order: 2,
          active: true,
          kind: "meal",
          takes_batch: false,
        })
      )
    })

    it("a failed save toasts and the switch goes back", async () => {
      vi.mocked(updateTimeSlot).mockRejectedValue(new Error("down"))
      const user = userEvent.setup()
      renderSection()
      const dinner = await screen.findByRole("switch", { name: "Dinner" })
      await user.click(dinner)
      await waitFor(() => expect(toastError).toHaveBeenCalled())
      await waitFor(() => expect(dinner).toBeChecked())
    })
  })

  describe("plan anchor and shopping day", () => {
    it("saves plan.anchor when the anchor radio changes", async () => {
      const user = userEvent.setup()
      renderSection()
      await user.click(await screen.findByTestId("plan-anchor-radio-today"))
      await waitFor(() =>
        expect(setSetting).toHaveBeenCalledWith("plan.anchor", "today")
      )
    })

    it("saves plan.shopping_day when the shopping day changes", async () => {
      const user = userEvent.setup()
      renderSection()
      await user.click(await screen.findByTestId("plan-shopping-day-select"))
      await user.click(
        await screen.findByRole("option", { name: /wednesday/i })
      )
      await waitFor(() =>
        expect(setSetting).toHaveBeenCalledWith("plan.shopping_day", "2")
      )
    })

    it("offers exactly the two anchors", async () => {
      renderSection()
      await screen.findByTestId("plan-anchor-radio-today")
      const anchors = screen.getByRole("group", { name: "Plan view starts" })
      expect(
        within(anchors)
          .getAllByRole("radio")
          .map((r) => r.getAttribute("value"))
      ).toEqual(["today", "next_shopping_day"])
      expect(screen.queryByTestId("plan-week-starts-on-select")).toBeNull()
    })
  })
})

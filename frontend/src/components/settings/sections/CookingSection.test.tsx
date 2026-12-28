import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { Toaster } from "@/components/ui/sonner"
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
vi.mock("@/lib/toast", async (orig) => ({
  ...(await orig<typeof import("@/lib/toast")>()),
  toastError: vi.fn(),
}))

import { getKitchen } from "@/lib/api/kitchen"
import { listSettings, setSetting } from "@/lib/api/settings"
import { listTimeSlots, updateTimeSlot, type TimeSlot } from "@/lib/api/slots"
import { toastError } from "@/lib/toast"

import { TimeSlotsEditor } from "../TimeSlotsEditor"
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

/** A slots "server": GET returns what PUT stored, and days in a row are
 *  refused where the real one refuses them. */
function withSlots(days: Record<number, number> = {}) {
  let slots: TimeSlot[] = mockTimeSlots.map((s) => ({
    ...s,
    takes_batch: true,
    same_dish_days: days[s.id] ?? 0,
  }))
  vi.mocked(listTimeSlots).mockImplementation(async () => ({ items: slots }))
  vi.mocked(updateTimeSlot).mockImplementation(async (id, input) => {
    const old = slots.find((s) => s.id === id)!
    const next = {
      ...old,
      ...input,
      takes_batch: input.takes_batch ?? old.takes_batch,
      same_dish_days: input.same_dish_days ?? old.same_dish_days,
    }
    if (next.same_dish_days && (!next.takes_batch || next.kind !== "meal"))
      throw new Error("error.slot.invalid_same_dish")
    slots = slots.map((s) => (s.id === id ? next : s))
    return next
  })
  const set = (id: number, change: Partial<TimeSlot>) => {
    slots = slots.map((s) => (s.id === id ? { ...s, ...change } : s))
  }
  return {
    set,
    rename: (id: number, name_key: string) => set(id, { name_key }),
    stored: (id: number) => slots.find((s) => s.id === id)!,
  }
}

const cookOn = (cook_days: number[]) =>
  vi.mocked(getKitchen).mockResolvedValue({ ...mockKitchen, cook_days })

function renderSection() {
  return renderWithRouter(
    <TooltipProvider>
      <CookingSection />
      <Toaster />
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

  describe("the same dish several days in a row", () => {
    const LABEL = "The same dish several days in a row"
    const meal = async (name: string) =>
      within(await screen.findByRole("group", { name: LABEL })).getByRole(
        "combobox",
        { name }
      )
    const takes = (name: string) => screen.getByRole("switch", { name })
    const choose = async (
      user: ReturnType<typeof userEvent.setup>,
      name: string,
      option: string
    ) => {
      await user.click(await meal(name))
      await user.click(await screen.findByRole("option", { name: option }))
    }

    it("is a choice per lunch and dinner, saved over what the server has", async () => {
      const server = withSlots({ 3: 2 })
      const user = userEvent.setup()
      renderSection()
      expect(await meal("Lunch")).toHaveTextContent("Plantry decides")
      expect(await meal("Dinner")).toHaveTextContent("2 days")
      expect(
        within(screen.getByRole("group", { name: LABEL })).getAllByRole(
          "combobox"
        )
      ).toHaveLength(2)
      // Another tab renamed the lunch and took the dinner's days away.
      server.rename(2, "slot.supper")
      server.set(3, { same_dish_days: 0 })
      await choose(user, "Lunch", "4 days")
      expect(await within(row(LABEL)).findByText("Saved")).toBeInTheDocument()
      expect(server.stored(2)).toMatchObject({
        name_key: "slot.supper",
        same_dish_days: 4,
      })
      expect(server.stored(3).same_dish_days).toBe(0)
      expect(await meal("Dinner")).toHaveTextContent("Plantry decides")
    })

    it("two quick choices for one meal: the last one stays", async () => {
      const server = withSlots()
      const save = vi.mocked(updateTimeSlot).getMockImplementation()!
      let release = () => {}
      vi.mocked(updateTimeSlot).mockImplementationOnce(async (...args) => {
        await new Promise<void>((done) => (release = done))
        return save(...args)
      })
      const user = userEvent.setup()
      renderSection()
      await choose(user, "Lunch", "5 days")
      await choose(user, "Lunch", "3 days")
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalledTimes(1))
      release()
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalledTimes(2))
      await waitFor(() => expect(server.stored(2).same_dish_days).toBe(3))
      expect(await meal("Lunch")).toHaveTextContent("3 days")
    })

    it("a meal that takes no leftovers can't choose, and says why", async () => {
      const user = userEvent.setup()
      renderSection()
      expect(await meal("Dinner")).toBeEnabled()
      await user.click(takes("Dinner"))
      const dinner = await meal("Dinner")
      expect(dinner).toBeDisabled()
      expect(dinner).toHaveAccessibleDescription(
        'Dinner: not available while "Takes leftovers" is off.'
      )
      expect(await meal("Lunch")).toBeEnabled()
      // It had no days, so none are gone.
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalled())
      expect(screen.queryByText(/no longer the same dish/)).toBeNull()
    })

    it("switching leftovers off ends the days in the same save, says so and undoes both", async () => {
      const server = withSlots({ 3: 4 })
      const user = userEvent.setup()
      renderSection()
      expect(await meal("Dinner")).toHaveTextContent("4 days")
      await user.click(takes("Dinner"))
      expect(await meal("Dinner")).toHaveTextContent("Plantry decides")
      // The next change right after must not swallow the message.
      await user.click(takes("Breakfast"))
      expect(
        await screen.findByText(
          "Dinner: no longer the same dish 4 days in a row"
        )
      ).toBeInTheDocument()
      expect(server.stored(3)).toMatchObject({
        takes_batch: false,
        same_dish_days: 0,
      })
      await user.click(screen.getByRole("button", { name: "Undo" }))
      await waitFor(() =>
        expect(server.stored(3)).toMatchObject({
          takes_batch: true,
          same_dish_days: 4,
        })
      )
      expect(await meal("Dinner")).toHaveTextContent("4 days")
      expect(takes("Dinner")).toBeChecked()
      expect(takes("Breakfast")).not.toBeChecked()
      expect(toastError).not.toHaveBeenCalled()
    })

    it("Undo leaves a meal light that became one after leftovers went off", async () => {
      const server = withSlots({ 3: 4 })
      const user = userEvent.setup()
      renderWithRouter(
        <TooltipProvider>
          <CookingSection />
          <TimeSlotsEditor />
          <Toaster />
        </TooltipProvider>
      )
      await meal("Dinner")
      await user.click(takes("Dinner"))
      await user.click(screen.getByRole("combobox", { name: "Kind of Dinner" }))
      await user.click(
        await screen.findByRole("option", { name: "Light meal" })
      )
      await waitFor(() => expect(server.stored(3).kind).toBe("light"))
      await user.click(await screen.findByRole("button", { name: "Undo" }))
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalledTimes(3))
      // The switch is back; a light meal has no days.
      await waitFor(() =>
        expect(server.stored(3)).toMatchObject({
          kind: "light",
          takes_batch: true,
          same_dish_days: 0,
        })
      )
      expect(toastError).not.toHaveBeenCalled()
    })

    it("Undo leaves days chosen after leftovers went off and on again", async () => {
      const server = withSlots({ 3: 4 })
      const user = userEvent.setup()
      renderSection()
      await meal("Dinner")
      await user.click(takes("Dinner"))
      await user.click(takes("Dinner"))
      await choose(user, "Dinner", "2 days")
      await waitFor(() => expect(server.stored(3).same_dish_days).toBe(2))
      await user.click(await screen.findByRole("button", { name: "Undo" }))
      await waitFor(() => expect(updateTimeSlot).toHaveBeenCalledTimes(4))
      await waitFor(() =>
        expect(server.stored(3)).toMatchObject({
          takes_batch: true,
          same_dish_days: 2,
        })
      )
      expect(await meal("Dinner")).toHaveTextContent("2 days")
    })

    it("days another tab set are named too when leftovers go off here", async () => {
      const server = withSlots()
      const user = userEvent.setup()
      renderSection()
      await meal("Dinner")
      server.set(3, { same_dish_days: 3 })
      await user.click(takes("Dinner"))
      expect(
        await screen.findByText(
          "Dinner: no longer the same dish 3 days in a row"
        )
      ).toBeInTheDocument()
      expect(toastError).not.toHaveBeenCalled()
    })

    it("days for a meal another tab took the leftovers from: the reason, no error", async () => {
      const server = withSlots()
      const user = userEvent.setup()
      renderSection()
      await meal("Dinner")
      server.set(3, { takes_batch: false })
      await choose(user, "Dinner", "3 days")
      await waitFor(async () => expect(await meal("Dinner")).toBeDisabled())
      expect(await meal("Dinner")).toHaveTextContent("Plantry decides")
      expect(within(row(LABEL)).queryByText("Saved")).toBeNull()
      expect(server.stored(3).takes_batch).toBe(false)
      expect(toastError).not.toHaveBeenCalled()
    })

    it("says when batch cooking is off and when leftovers don't keep that long", async () => {
      withSlots({ 2: 4 })
      withValues({ "plan.default_keep_days": "2" })
      const user = userEvent.setup()
      renderSection()
      expect(
        await screen.findByTestId("same-dish-keep-conflict")
      ).toHaveTextContent(
        "Lunch: leftovers keep for 2 days, so a dish lasts for at most 3 days in a row unless its recipe says that it keeps longer."
      )
      await user.click(screen.getByLabelText("Batch cooking"))
      expect(
        await screen.findByTestId("same-dish-batch-conflict")
      ).toHaveTextContent("Batch cooking is off, so this has no effect.")
      expect(screen.queryByTestId("same-dish-keep-conflict")).toBeNull()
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

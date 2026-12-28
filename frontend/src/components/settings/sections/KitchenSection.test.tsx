import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { mockKitchen, mockSettingsList, mockTimeSlots } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/kitchen", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/kitchen")>()),
  getKitchen: vi.fn(),
  updateKitchen: vi.fn(),
  addBasic: vi.fn(),
  removeBasic: vi.fn(),
}))
vi.mock("@/lib/api/foods", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/foods")>()),
  listFoods: vi.fn(),
}))

vi.mock("@/lib/api/settings", () => ({ listSettings: vi.fn() }))
vi.mock("@/lib/api/slots", () => ({ listTimeSlots: vi.fn() }))
vi.mock("@/lib/toast", async (orig) => ({
  ...(await orig<typeof import("@/lib/toast")>()),
  toastError: vi.fn(),
}))

import { listFoods } from "@/lib/api/foods"
import {
  addBasic,
  getKitchen,
  removeBasic,
  updateKitchen,
  type Kitchen,
} from "@/lib/api/kitchen"

import { listSettings } from "@/lib/api/settings"
import { listTimeSlots } from "@/lib/api/slots"
import { toastError } from "@/lib/toast"

import { KitchenSection } from "./KitchenSection"

/** A kitchen "server": GET returns what the writes stored. */
function serve(initial: Partial<Kitchen> = {}) {
  let kitchen: Kitchen = { ...mockKitchen, ...initial }
  vi.mocked(getKitchen).mockImplementation(async () => kitchen)
  vi.mocked(updateKitchen).mockImplementation(async (input) => {
    kitchen = { ...kitchen, ...input }
    return kitchen
  })
  vi.mocked(addBasic).mockImplementation(async (id) => {
    kitchen = { ...kitchen, basics: [...kitchen.basics, { id, name: "Zimt" }] }
  })
  vi.mocked(removeBasic).mockImplementation(async (id) => {
    kitchen = { ...kitchen, basics: kitchen.basics.filter((b) => b.id !== id) }
  })
  return {
    stored: () => kitchen,
    /** Another tab or the assistant changed something. */
    set: (patch: Partial<Kitchen>) => {
      kitchen = { ...kitchen, ...patch }
    },
  }
}

const day = (name: string) => screen.findByRole("checkbox", { name })

function renderSection() {
  return renderWithRouter(
    <TooltipProvider>
      <KitchenSection />
      <Toaster />
    </TooltipProvider>
  )
}

describe("KitchenSection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(listFoods).mockResolvedValue({ items: [], total: 0 } as never)
    vi.mocked(listSettings).mockResolvedValue(mockSettingsList())
    vi.mocked(listTimeSlots).mockResolvedValue({ items: mockTimeSlots })
  })

  it("shows the defaults without a key and says what they do", async () => {
    serve()
    renderSection()
    expect(
      await screen.findByText(
        "Plantry prefers recipes that fit this time. On a day you cook a batch for 3 or more meals, the weekend time counts."
      )
    ).toBeInTheDocument()
    expect(screen.getByLabelText("Weekdays")).toHaveTextContent("30 min")
    expect(
      screen.getByText("Plantry may plan cooking on every day.")
    ).toBeInTheDocument()
    expect(screen.getByTestId("kitchen-minutes-weekend")).toHaveTextContent(
      "60 min"
    )
    expect(
      screen.getByText("Not set. Plantry treats you as a home cook.")
    ).toBeInTheDocument()
    expect(screen.getByLabelText("Oven")).toBeChecked()
    expect(screen.getByLabelText("Stovetop")).toBeChecked()
    expect(screen.getByLabelText("Wok")).not.toBeChecked()
    expect(screen.getByText("No basics yet.")).toBeInTheDocument()
  })

  // The server sends an unset skill or heat as "", not null.
  it("reads an empty skill and heat as not set", async () => {
    serve({ skill: "" as never, heat: "" as never })
    renderSection()
    expect(
      await screen.findByText("Not set. Plantry treats you as a home cook.")
    ).toBeInTheDocument()
    expect(
      screen.getByText("Not set. Plantry plans without a heat preference.")
    ).toBeInTheDocument()
  })

  it("saves skill, heat and a ticked tool as a full replace", async () => {
    serve()
    const u = userEvent.setup()
    renderSection()
    await u.click(await screen.findByRole("radio", { name: "Confident" }))
    await waitFor(() =>
      expect(updateKitchen).toHaveBeenLastCalledWith(
        expect.objectContaining({ skill: "confident", minutes_weekday: 30 })
      )
    )
    await u.click(screen.getByRole("radio", { name: "Medium" }))
    await u.click(screen.getByLabelText("Wok"))
    await waitFor(() =>
      expect(updateKitchen).toHaveBeenLastCalledWith(
        expect.objectContaining({
          skill: "confident",
          heat: "medium",
          equipment: ["oven", "stovetop", "wok"],
        })
      )
    )
  })

  it("counts preparation only by default and saves the other choice", async () => {
    serve()
    const u = userEvent.setup()
    renderSection()
    expect(
      await screen.findByRole("radio", { name: "Preparation only" })
    ).toBeChecked()
    expect(
      screen.getByText(
        "Only the time you are busy counts: a dish that then bakes for an hour still fits a short day."
      )
    ).toBeInTheDocument()
    await u.click(
      screen.getByRole("radio", { name: "Preparation and cooking" })
    )
    await waitFor(() =>
      expect(updateKitchen).toHaveBeenLastCalledWith(
        expect.objectContaining({ minutes_count: "total", minutes_weekday: 30 })
      )
    )
    expect(
      await screen.findByText(
        "A recipe's preparation and cooking time count together."
      )
    ).toBeInTheDocument()
  })

  describe("cooking days", () => {
    it("switches days off, two quick ones in a row too", async () => {
      const server = serve()
      const u = userEvent.setup()
      renderSection()
      await u.click(await day("Monday"))
      await u.click(await day("Tuesday"))
      await waitFor(() =>
        expect(server.stored().cook_days).toEqual([2, 3, 4, 5, 6])
      )
      expect(await day("Monday")).not.toBeChecked()
      expect(await day("Tuesday")).not.toBeChecked()
      expect(await day("Wednesday")).toBeChecked()
      expect(
        screen.getByText(/Plantry plans cooking only on these days/)
      ).toBeInTheDocument()
    })

    it("keeps the last day and says why in place", async () => {
      serve({ cook_days: [6] })
      const u = userEvent.setup()
      renderSection()
      const sunday = await day("Sunday")
      expect(sunday).toHaveAccessibleDescription(
        "One cooking day has to stay. If you don't cook on Sunday, pick another day first."
      )
      await u.click(sunday)
      expect(sunday).toBeChecked()
      expect(updateKitchen).not.toHaveBeenCalled()
      expect(toastError).not.toHaveBeenCalled()
    })

    it("sends only its own change over what the server has now", async () => {
      const server = serve()
      const u = userEvent.setup()
      renderSection()
      const monday = await day("Monday")
      server.set({ minutes_weekday: 45, skill: "beginner" })
      await u.click(monday)
      await waitFor(() =>
        expect(server.stored()).toMatchObject({
          cook_days: [1, 2, 3, 4, 5, 6],
          minutes_weekday: 45,
          skill: "beginner",
        })
      )
      expect(vi.mocked(updateKitchen).mock.calls[0]![0]).not.toHaveProperty(
        "minutes_by_day"
      )
    })

    it("keeps a day another tab switched off since", async () => {
      const server = serve()
      const u = userEvent.setup()
      renderSection()
      const tuesday = await day("Tuesday")
      server.set({ cook_days: [1, 2, 3, 4, 5, 6] })
      await u.click(tuesday)
      await waitFor(() =>
        expect(server.stored().cook_days).toEqual([2, 3, 4, 5, 6])
      )
      await waitFor(async () => expect(await day("Monday")).not.toBeChecked())
    })

    it("switching off a day another tab switched off leaves it off", async () => {
      const server = serve()
      const u = userEvent.setup()
      renderSection()
      const monday = await day("Monday")
      server.set({ cook_days: [1, 2, 3, 4, 5, 6] })
      await u.click(monday)
      await waitFor(() => expect(updateKitchen).toHaveBeenCalled())
      expect(server.stored().cook_days).toEqual([1, 2, 3, 4, 5, 6])
    })

    it("a failed save toasts and the day comes back", async () => {
      serve()
      vi.mocked(updateKitchen).mockRejectedValue(new Error("down"))
      const u = userEvent.setup()
      renderSection()
      const monday = await day("Monday")
      await u.click(monday)
      await waitFor(() => expect(toastError).toHaveBeenCalledTimes(1))
      await waitFor(() => expect(monday).toBeChecked())
    })

    it("a change after a failed one is saved without it", async () => {
      const server = serve()
      vi.mocked(updateKitchen).mockRejectedValueOnce(new Error("down"))
      const u = userEvent.setup()
      renderSection()
      await u.click(await screen.findByRole("radio", { name: "Confident" }))
      await u.click(await day("Monday"))
      await waitFor(() =>
        expect(server.stored().cook_days).toEqual([1, 2, 3, 4, 5, 6])
      )
      expect(server.stored().skill).toBeNull()
      await waitFor(() =>
        expect(
          screen.getByRole("radio", { name: "Confident" })
        ).not.toBeChecked()
      )
      expect(await day("Monday")).not.toBeChecked()
    })

    it.each([
      [
        "batch cooking is off",
        { key: "plan.batch_cooking", value: "false" },
        true,
        "Batch cooking is off and you cook on 2 of 7 days, so there are no leftovers for the other days.",
      ],
      [
        "the dinner takes no leftovers",
        { key: "plan.batch_cooking", value: "true" },
        false,
        "Dinner takes no leftovers, but you cook on 2 of 7 days.",
      ],
    ])("says what days off mean when %s", async (_, item, takes, text) => {
      serve({ cook_days: [2, 6] })
      vi.mocked(listSettings).mockResolvedValue(mockSettingsList([item]))
      vi.mocked(listTimeSlots).mockResolvedValue({
        items: mockTimeSlots.map((s) =>
          s.id === 3 ? { ...s, takes_batch: takes } : s
        ),
      })
      renderSection()
      const note = await screen.findByTestId("cook-days-conflict")
      expect(note).toHaveTextContent(text)
      // Once, under the last note.
      expect(
        screen.getByRole("link", { name: "Open Cooking & variety" })
      ).toBeInTheDocument()
    })
  })

  it("names the weekly limit when that keeps days from cooking", async () => {
    serve()
    vi.mocked(listSettings).mockResolvedValue(
      mockSettingsList([{ key: "plan.max_cook_days_per_week", value: "3" }])
    )
    vi.mocked(listTimeSlots).mockResolvedValue({
      items: mockTimeSlots.map((s) => ({ ...s, takes_batch: s.id !== 3 })),
    })
    renderSection()
    expect(await screen.findByTestId("cook-days-conflict")).toHaveTextContent(
      'Dinner takes no leftovers, but "Cooking days per week" is 3.'
    )
  })

  it("shows at most two notes, the one with the most empty meals first", async () => {
    serve({ cook_days: [6] })
    vi.mocked(listTimeSlots).mockResolvedValue({
      items: mockTimeSlots.map((s) => ({ ...s, takes_batch: s.id !== 3 })),
    })
    renderSection()
    expect(await screen.findByTestId("cook-days-conflict")).toHaveTextContent(
      "Dinner takes no leftovers"
    )
    expect(screen.getByTestId("cook-days-conflict-2")).toHaveTextContent(
      "You don't cook on 6 days in a row, but leftovers keep for 3 days."
    )
    expect(screen.queryByText(/Cooking sessions per day/)).toBeNull()
  })

  describe("cooking time", () => {
    it("opens a time for each cooking day on demand and goes back", async () => {
      const server = serve({ cook_days: [2, 6] })
      const u = userEvent.setup()
      renderSection()
      await u.click(
        await screen.findByRole("button", { name: "Set a time for each day" })
      )
      // Only the days that cook have a time, starting from what applied.
      expect(
        await screen.findByRole("combobox", { name: "Wednesday" })
      ).toHaveTextContent("30 min")
      const times = screen.getByRole("group", { name: "Cooking time" })
      expect(within(times).getAllByRole("combobox")).toHaveLength(2)
      await waitFor(() =>
        expect(server.stored().minutes_by_day).toEqual([
          30, 30, 30, 30, 30, 60, 60,
        ])
      )
      await u.click(within(times).getByRole("combobox", { name: "Wednesday" }))
      await u.click(await screen.findByRole("option", { name: "90 min" }))
      await waitFor(() =>
        expect(server.stored().minutes_by_day).toEqual([
          30, 30, 90, 30, 30, 60, 60,
        ])
      )
      await u.click(
        screen.getByRole("button", { name: "Back to weekdays and weekend" })
      )
      await waitFor(() => expect(server.stored().minutes_by_day).toEqual([]))
      expect(screen.getByLabelText("Weekend")).toHaveTextContent("60 min")
    })

    it("changes one day's time over what another tab stored", async () => {
      const server = serve({ minutes_by_day: [15, 15, 15, 15, 15, 60, 60] })
      const u = userEvent.setup()
      renderSection()
      const monday = await screen.findByRole("combobox", { name: "Monday" })
      server.set({ minutes_by_day: [15, 15, 15, 15, 15, 60, 120] })
      await u.click(monday)
      await u.click(await screen.findByRole("option", { name: "90 min" }))
      await waitFor(() =>
        expect(server.stored().minutes_by_day).toEqual([
          90, 15, 15, 15, 15, 60, 120,
        ])
      )
    })

    it("going back can be undone, with the times as they were stored", async () => {
      const server = serve({ minutes_by_day: [15, 15, 15, 15, 15, 60, 60] })
      const u = userEvent.setup()
      renderSection()
      const back = await screen.findByRole("button", {
        name: "Back to weekdays and weekend",
      })
      server.set({ minutes_by_day: [15, 15, 15, 15, 15, 60, 120] })
      await u.click(back)
      await waitFor(() => expect(server.stored().minutes_by_day).toEqual([]))
      // jsdom has no pointer capture, which the toast uses on a pointer press.
      fireEvent.click(await screen.findByRole("button", { name: "Undo" }))
      await waitFor(() =>
        expect(server.stored().minutes_by_day).toEqual([
          15, 15, 15, 15, 15, 60, 120,
        ])
      )
      expect(
        await screen.findByRole("combobox", { name: "Sunday" })
      ).toHaveTextContent("120 min")
    })

    it("is open when the household gave the days their own time", async () => {
      serve({ minutes_by_day: [15, 15, 90, 15, 15, 60, 90] })
      renderSection()
      const times = await screen.findByRole("group", { name: "Cooking time" })
      expect(within(times).getAllByRole("combobox")).toHaveLength(7)
      expect(
        within(times).getByRole("combobox", { name: "Sunday" })
      ).toHaveTextContent("90 min")
    })

    it("asks for no weekday time when only the weekend cooks", async () => {
      serve({ cook_days: [5, 6] })
      renderSection()
      expect(await screen.findByLabelText("Weekend")).toBeInTheDocument()
      expect(screen.queryByLabelText("Weekdays")).toBeNull()
    })
  })

  it("lists the basics and removes one", async () => {
    serve({ basics: [{ id: 7, name: "Salz" }] })
    const u = userEvent.setup()
    renderSection()
    expect(await screen.findByText("Salz")).toBeInTheDocument()
    await u.click(
      screen.getByRole("button", { name: "Remove Salz from the basics" })
    )
    await waitFor(() => expect(removeBasic).toHaveBeenCalledWith(7))
    expect(await screen.findByText("No basics yet.")).toBeInTheDocument()
  })

  it("adds a found ingredient to the basics", async () => {
    serve()
    vi.mocked(listFoods).mockImplementation(
      async (params) =>
        ({
          items: params?.search ? [{ id: 9, name: "Zimt", kind: "leaf" }] : [],
          total: 1,
        }) as never
    )
    const u = userEvent.setup()
    renderSection()
    await u.type(await screen.findByLabelText("Add a food"), "zim")
    await u.click(
      await screen.findByRole("button", { name: "Add Zimt to the basics" })
    )
    await waitFor(() => expect(addBasic).toHaveBeenCalledWith(9))
    expect(await screen.findByTestId("kitchen-basics")).toHaveTextContent(
      "Zimt"
    )
  })
})

import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { Toaster } from "@/components/ui/sonner"
import {
  mockAvailabilityDefaults,
  mockRoutines,
  mockTimeSlots,
} from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/availability", () => ({
  getAvailabilityDefaults: vi.fn(),
  setAvailabilityDefaults: vi.fn(),
  getAvailabilityRange: vi.fn(),
  setAvailabilityOverride: vi.fn(),
  clearAvailabilityOverride: vi.fn(),
}))
vi.mock("@/lib/api/slots", () => ({
  listTimeSlots: vi.fn(),
  createTimeSlot: vi.fn(),
  updateTimeSlot: vi.fn(),
  deleteTimeSlot: vi.fn(),
  getSlotBands: vi.fn().mockResolvedValue({ items: [], shares: {} }),
  setSlotBands: vi.fn(),
  applySlotBandPreset: vi.fn(),
}))
vi.mock("@/lib/toast", async (orig) => ({
  ...(await orig<typeof import("@/lib/toast")>()),
  toastError: vi.fn(),
}))
vi.mock("@/lib/api/presets", () => ({
  getPresets: vi.fn(),
  getKnownTags: vi.fn().mockResolvedValue({ items: [] }),
}))
vi.mock("@/lib/api/foods", () => ({
  listFoods: vi.fn().mockResolvedValue({ items: [], total: 0 }),
}))

import {
  getAvailabilityDefaults,
  setAvailabilityDefaults,
} from "@/lib/api/availability"
import { getPresets } from "@/lib/api/presets"
import { listTimeSlots, updateTimeSlot, type TimeSlot } from "@/lib/api/slots"
import { toastError } from "@/lib/toast"

import { MealsSection } from "./MealsSection"

describe("MealsSection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(listTimeSlots).mockResolvedValue({ items: mockTimeSlots })
    vi.mocked(getAvailabilityDefaults).mockResolvedValue({
      items: mockAvailabilityDefaults,
    })
    vi.mocked(setAvailabilityDefaults).mockImplementation(async (items) => ({
      items,
    }))
    vi.mocked(getPresets).mockResolvedValue({
      items: mockRoutines,
      total: mockRoutines.length,
      known_tags: [],
    })
  })

  it("renders the slot editor, the usual week from the defaults and the routines editor", async () => {
    renderWithRouter(<MealsSection />)
    expect(
      await screen.findByRole("grid", { name: "Your usual week" })
    ).toBeInTheDocument()
    expect(
      await screen.findByRole("button", { name: "Monday lunch, No plate" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "Saturday lunch, Plan" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("button", {
        name: "Tuesday breakfast, Routine · Overnight oats",
      })
    ).toBeInTheDocument()
    expect(screen.getByLabelText(/translation key/i)).toBeInTheDocument()
    expect(screen.getByTestId("routines-editor")).toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "New routine" })
    ).toBeInTheDocument()
  })

  it("saves the whole grid through PUT /defaults when a cell changes", async () => {
    const user = userEvent.setup()
    renderWithRouter(<MealsSection />)
    await user.click(
      await screen.findByRole("button", { name: "Monday dinner, Plan" })
    )
    await waitFor(() => expect(setAvailabilityDefaults).toHaveBeenCalled())
    const items = vi.mocked(setAvailabilityDefaults).mock.calls[0][0]
    expect(items).toHaveLength(21)
    expect(items).toContainEqual({
      weekday: 0,
      slot_id: 3,
      mode: "none",
      preset_id: null,
    })
    expect(items).toContainEqual({
      weekday: 1,
      slot_id: 1,
      mode: "routine",
      preset_id: 7,
    })
    expect(await screen.findByText("Saved")).toBeInTheDocument()
  })

  it("a dinner with days in a row becomes a light meal: the days go with it, and Undo brings both back", async () => {
    let dinner: TimeSlot = {
      ...mockTimeSlots[2]!,
      takes_batch: true,
      same_dish_days: 3,
    }
    vi.mocked(listTimeSlots).mockImplementation(async () => ({
      items: [...mockTimeSlots.slice(0, 2), dinner],
    }))
    vi.mocked(updateTimeSlot).mockImplementation(async (_, input) => {
      dinner = { ...dinner, ...input }
      return dinner
    })
    const user = userEvent.setup()
    renderWithRouter(
      <>
        <MealsSection />
        <Toaster />
      </>
    )
    const kind = await screen.findByRole("combobox", { name: "Kind of Dinner" })
    // Another tab chose other days and renamed the meal since.
    dinner = { ...dinner, same_dish_days: 5, name_key: "slot.supper" }
    await user.click(kind)
    await user.click(await screen.findByRole("option", { name: "Light meal" }))
    expect(
      await screen.findByText("Supper: no longer the same dish 5 days in a row")
    ).toBeInTheDocument()
    expect(dinner).toMatchObject({
      name_key: "slot.supper",
      kind: "light",
      same_dish_days: 0,
    })
    await user.click(screen.getByRole("button", { name: "Undo" }))
    await waitFor(() =>
      expect(dinner).toMatchObject({ kind: "meal", same_dish_days: 5 })
    )
    expect(toastError).not.toHaveBeenCalled()
  })
})

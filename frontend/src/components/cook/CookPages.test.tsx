import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import type { ScaledRecipe } from "@/lib/api/foods"
import i18n from "@/lib/i18n"
import {
  mockChili,
  mockPlate,
  mockPlateComponent,
  mockScaled,
  mockSession,
  mockSettingsList,
  mockTimeSlots,
  mockNoIssues,
} from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/sessions", () => ({
  getSession: vi.fn(),
  updateSession: vi.fn(),
}))
vi.mock("@/lib/api/foods", () => ({
  getFood: vi.fn(),
  getScaled: vi.fn(),
}))
vi.mock("@/lib/api/slots", () => ({ listTimeSlots: vi.fn() }))
vi.mock("@/lib/api/plates", () => ({ getPlate: vi.fn() }))
vi.mock("@/lib/api/settings", () => ({ listSettings: vi.fn() }))
vi.mock("@/lib/toast", () => ({ toast: vi.fn(), toastError: vi.fn() }))

import { getFood, getScaled } from "@/lib/api/foods"
import { getPlate } from "@/lib/api/plates"
import { listSettings } from "@/lib/api/settings"
import { getSession, updateSession } from "@/lib/api/sessions"
import { listTimeSlots } from "@/lib/api/slots"

import { CookRecipePage, CookSessionPage } from "./CookPages"

/** The scaled list for any portions: Chili is 400 g beans, 2 onions per 4. */
function scaledFor(_id: number, portions: number): Promise<ScaledRecipe> {
  const f = portions / 4
  return Promise.resolve({
    ...mockScaled,
    portions,
    factor: f,
    ingredients: [
      {
        ...mockScaled.ingredients[0],
        amount: 400 * f,
        display: { amount: 400 * f, unit: "g" },
      },
      {
        ...mockScaled.ingredients[1],
        amount: 2 * f,
        display: { amount: 2 * f, unit: "piece" },
        buy: { amount: Math.ceil(2 * f), unit: "piece" },
      },
    ],
  })
}

describe("cook pages", () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await i18n.changeLanguage("en")
    vi.mocked(getFood).mockResolvedValue({
      ...mockChili,
      instructions: [
        { id: 2, food_id: 42, step_number: 2, text: "Simmer." },
        { id: 1, food_id: 42, step_number: 1, text: "Chop." },
      ],
    })
    vi.mocked(getScaled).mockImplementation(scaledFor)
    vi.mocked(listTimeSlots).mockResolvedValue({ items: mockTimeSlots })
    vi.mocked(getSession).mockResolvedValue(mockSession)
    vi.mocked(listSettings).mockResolvedValue(
      mockSettingsList([{ key: "chef.enabled", value: "true", source: "db" }])
    )
    vi.mocked(getPlate).mockImplementation(async (id) => mockPlate({ id }))
    vi.mocked(updateSession).mockImplementation(async (_id, input) => ({
      issues: mockNoIssues,
      ...mockSession,
      ...input,
    }))
  })

  describe("session mode", () => {
    // F6-AC1 (component level; the e2e reloads).
    it("scales to the batch and writes the new portions", async () => {
      renderWithRouter(<CookSessionPage sessionId={7} />)

      const rows = await screen.findAllByTestId("cook-ingredient")
      expect(rows[0]).toHaveTextContent("600 g")
      expect(rows[1]).toHaveTextContent("3 pcs")
      expect(screen.getByTestId("cook-coverage")).toHaveTextContent(
        "Covers Sun dinner, Mon lunch, Mon dinner"
      )

      const more = screen.getByRole("button", { name: /increase portions/i })
      await userEvent.click(more)
      await userEvent.click(more)

      expect(screen.getByTestId("cook-badge")).toHaveTextContent("Cooking × 8")
      await waitFor(() =>
        expect(screen.getAllByTestId("cook-ingredient")[0]).toHaveTextContent(
          "800 g"
        )
      )
      expect(screen.getAllByTestId("cook-ingredient")[1]).toHaveTextContent(
        "4 pcs"
      )
      expect(screen.getByTestId("cook-coverage")).toHaveTextContent("2 spare")

      // Debounced: one write for both taps.
      await waitFor(() => expect(updateSession).toHaveBeenCalledTimes(1))
      expect(updateSession).toHaveBeenCalledWith(7, {
        portions: 8,
        frozen_portions: 0,
        note: null,
      })
    })

    it("has a main landmark holding the steps", async () => {
      renderWithRouter(<CookSessionPage sessionId={7} />)
      const step = await screen.findByTestId("step-text")
      expect(screen.getByRole("main")).toContainElement(step)
    })

    it("lists the steps in order", async () => {
      renderWithRouter(<CookSessionPage sessionId={7} />)
      expect(await screen.findByTestId("step-text")).toHaveTextContent("Chop.")
    })

    // Plan redesign D4: the plan is no ledger, so the last step has no
    // "Done cooking"; the close button leaves.
    it("offers no Done cooking on the last step", async () => {
      renderWithRouter(<CookSessionPage sessionId={7} />)
      await userEvent.click(await screen.findByRole("button", { name: "Next" }))
      expect(screen.queryByTestId("cook-done")).toBeNull()
      expect(screen.getByRole("link", { name: /close/i })).toBeVisible()
    })

    it("says so when the batch is gone", async () => {
      vi.mocked(getSession).mockRejectedValue(new Error("404"))
      renderWithRouter(<CookSessionPage sessionId={99} />)
      expect(
        await screen.findByText("This batch no longer exists.")
      ).toBeVisible()
    })

    it.each([0, -3, Number.NaN, 1.5])(
      "says so for the invalid id %s without fetching",
      async (id) => {
        renderWithRouter(<CookSessionPage sessionId={id} />)
        expect(
          await screen.findByText("This batch no longer exists.")
        ).toBeVisible()
        expect(getSession).not.toHaveBeenCalled()
      }
    )

    it("announces the loading skeleton", async () => {
      vi.mocked(getSession).mockReturnValue(new Promise(() => {}))
      renderWithRouter(<CookSessionPage sessionId={7} />)
      expect(
        await screen.findByRole("status", { name: "Loading the recipe" })
      ).toBeInTheDocument()
    })
  })

  it("lists the garnishes on the batch's plates to finish (a tip's Apply)", async () => {
    const lime = (plateId: number) =>
      mockPlateComponent({
        id: 50 + plateId,
        plate_id: plateId,
        food_name: "Lime wedges",
        kind: "leaf",
        position: "extra",
        grams: 10,
      })
    vi.mocked(getPlate).mockImplementation(async (id) =>
      id === 1
        ? mockPlate({
            id,
            eaters: 2,
            components: [mockPlateComponent(), lime(1)],
          })
        : mockPlate({ id, components: id === 2 ? [lime(2)] : [] })
    )
    renderWithRouter(<CookSessionPage sessionId={7} />)

    const finish = await screen.findByTestId("cook-finish")
    expect(finish).toHaveTextContent("To finish")
    expect(finish).toHaveTextContent("Lime wedges, 30 g")
    expect(getPlate).toHaveBeenCalledWith(1)
    expect(getPlate).toHaveBeenCalledWith(2)
  })

  it("shows no finish list while the Chef is off", async () => {
    vi.mocked(listSettings).mockResolvedValue(mockSettingsList())
    vi.mocked(getPlate).mockImplementation(async (id) =>
      mockPlate({
        id,
        components: [
          mockPlateComponent({
            id: 60 + id,
            plate_id: id,
            food_name: "Lime wedges",
            kind: "leaf",
            position: "extra",
            grams: 10,
          }),
        ],
      })
    )
    renderWithRouter(<CookSessionPage sessionId={7} />)
    await screen.findAllByTestId("cook-ingredient")
    await waitFor(() => expect(listSettings).toHaveBeenCalled())
    expect(screen.queryByTestId("cook-finish")).toBeNull()
    expect(getPlate).not.toHaveBeenCalled()
  })

  it("offers the Help sheet with the Chef on, today's substitute button with it off", async () => {
    renderWithRouter(<CookSessionPage sessionId={7} />)
    expect(await screen.findByTestId("help-open")).toBeInTheDocument()
    expect(screen.queryByTestId("substitute-open")).toBeNull()
  })

  it("keeps today's substitute button while the Chef is off", async () => {
    vi.mocked(listSettings).mockResolvedValue(mockSettingsList())
    renderWithRouter(<CookSessionPage sessionId={7} />)
    expect(await screen.findByTestId("substitute-open")).toBeInTheDocument()
    expect(screen.queryByTestId("help-open")).toBeNull()
  })

  it("shows no help button until the Chef switch has loaded", async () => {
    vi.mocked(listSettings).mockReturnValue(new Promise(() => {}))
    renderWithRouter(<CookSessionPage sessionId={7} />)
    await screen.findAllByTestId("cook-ingredient")
    expect(screen.queryByTestId("substitute-open")).toBeNull()
    expect(screen.queryByTestId("help-open")).toBeNull()
  })

  it("shows no finish list without garnishes", async () => {
    renderWithRouter(<CookSessionPage sessionId={7} />)
    await screen.findAllByTestId("cook-ingredient")
    await waitFor(() => expect(getPlate).toHaveBeenCalledTimes(3))
    expect(screen.queryByTestId("cook-finish")).toBeNull()
  })

  describe("recipe mode", () => {
    // F6-AC5
    it("scales to ?portions without writing anything", async () => {
      renderWithRouter(<CookRecipePage id={42} portions={2} />)

      const rows = await screen.findAllByTestId("cook-ingredient")
      expect(getScaled).toHaveBeenCalledWith(42, 2)
      expect(rows[0]).toHaveTextContent("200 g")
      expect(rows[1]).toHaveTextContent("1 pcs")
      expect(screen.queryByTestId("cook-coverage")).toBeNull()

      await userEvent.click(
        screen.getByRole("button", { name: /increase portions/i })
      )
      await waitFor(() => expect(getScaled).toHaveBeenCalledWith(42, 3))
      expect(updateSession).not.toHaveBeenCalled()
    })

    it("defaults to the recipe's reference portions", async () => {
      renderWithRouter(<CookRecipePage id={42} />)
      expect(await screen.findByTestId("cook-badge")).toHaveTextContent(
        "Cooking × 4"
      )
      expect(getScaled).toHaveBeenCalledWith(42, 4)
    })
  })
})

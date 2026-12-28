import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { mockProfile } from "@/test/fixtures"
import { renderWithRouter } from "@/test/render"

vi.mock("@/lib/api/profile", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/profile")>()),
  getProfile: vi.fn(),
  updateProfile: vi.fn(),
}))

import { getProfile, updateProfile, type Profile } from "@/lib/api/profile"

import { HouseholdSection } from "./HouseholdSection"

function echoUpdate() {
  vi.mocked(updateProfile).mockImplementation(
    async (input) =>
      ({
        ...mockProfile,
        ...input,
      }) as Profile
  )
}

describe("HouseholdSection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(getProfile).mockResolvedValue(mockProfile)
    echoUpdate()
  })

  it("renders every field with the defaults and its effect", async () => {
    renderWithRouter(<HouseholdSection />)
    expect(await screen.findByRole("radio", { name: "Omnivore" })).toBeChecked()
    expect(
      screen.getByText("Your diet rules out no recipes.")
    ).toBeInTheDocument()
    expect(
      screen.getByText(/Each plate is planned for 1 portion\./)
    ).toBeInTheDocument()
    expect(
      screen.getByText("None set. Plantry doesn't check recipes for allergens.")
    ).toBeInTheDocument()
    expect(screen.getByTestId("meat-days-select")).toHaveTextContent("No limit")
    expect(
      screen.getByText(
        /^No daily target set\. Plantry doesn't balance plates for nutrition\./
      )
    ).toBeInTheDocument()
    expect(screen.getByRole("radio", { name: "Keep my weight" })).toBeChecked()
    // One nutrition goal: the old preset cards are gone.
    expect(screen.queryByRole("radio", { name: /^Cut/ })).toBeNull()
  })

  it("labels the sex and activity groups with a visible heading", async () => {
    renderWithRouter(<HouseholdSection />)
    for (const name of ["Sex", "Activity level"]) {
      const group = await screen.findByRole("group", { name })
      expect(group.querySelector("legend")).toBeVisible()
      expect(group.querySelector("legend")).not.toHaveClass("sr-only")
    }
  })

  it("the household helper writes household_portions with the full profile", async () => {
    renderWithRouter(<HouseholdSection />)
    await userEvent.click(
      await screen.findByRole("button", { name: "Increase Children" })
    )
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({
          household_portions: 1.5,
          diet_type: "omnivore",
          meat_days_per_week_max: null,
          locale: "en",
        })
      )
    )
    expect(
      await screen.findByText(/Each plate is planned for 1\.5 portions\./)
    ).toBeInTheDocument()
    expect(await screen.findByText("Saved")).toBeInTheDocument()
  })

  it("saves the diet type and hides the meat-days limit for vegans", async () => {
    renderWithRouter(<HouseholdSection />)
    await userEvent.click(await screen.findByRole("radio", { name: "Vegan" }))
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ diet_type: "vegan" })
      )
    )
    expect(
      await screen.findByText("Plantry plans only plant-based recipes.")
    ).toBeInTheDocument()
    expect(screen.queryByTestId("meat-days-select")).toBeNull()
  })

  it("adds an allergy chip and saves dietary_restrictions", async () => {
    const user = userEvent.setup()
    renderWithRouter(<HouseholdSection />)
    await user.type(
      await screen.findByLabelText("Allergies and restrictions"),
      "peanuts{Enter}"
    )
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ dietary_restrictions: ["peanuts"] })
      )
    )
    expect(
      await screen.findByRole("button", { name: "Remove peanuts" })
    ).toBeInTheDocument()
  })

  it("sends a chip that names no allergen to Never", async () => {
    vi.mocked(getProfile).mockResolvedValue({
      ...mockProfile,
      dietary_restrictions: ["Milch", "Lachs"],
      restriction_allergens: { Milch: ["dairy"], Lachs: [] },
    })
    renderWithRouter(<HouseholdSection />)
    expect(await screen.findByText("checked as all dairy")).toBeInTheDocument()
    expect(screen.getByTestId("allergies-unchecked")).toHaveTextContent(
      /^“Lachs” names no allergen Plantry knows, so plans are not checked for it\./
    )
    expect(
      screen.getByRole("link", {
        name: "To rule out one food, add it to Never.",
      })
    ).toHaveAttribute("href", "/settings/taste")
  })

  it("saves the goal with the full profile", async () => {
    renderWithRouter(<HouseholdSection />)
    await userEvent.click(
      await screen.findByRole("radio", { name: "Lose weight" })
    )
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ goal: "lose", kcal_target: null })
      )
    )
  })

  it("saves the daily kcal target on blur", async () => {
    const user = userEvent.setup()
    renderWithRouter(<HouseholdSection />)
    await user.type(await screen.findByLabelText(/^Daily kcal target/), "2100")
    await user.tab()
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ kcal_target: 2100, goal: "maintain" })
      )
    )
    expect(
      await screen.findByText(
        /^Plantry aims for 2100 kcal a day\. Your kcal target is the goal\./
      )
    ).toBeInTheDocument()
  })

  it("asks for body data before suggesting a target", async () => {
    renderWithRouter(<HouseholdSection />)
    expect(
      await screen.findByText(/Add your weight, height, birth year/)
    ).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Use this" })).toBeNull()
  })

  const bodyProfile: Profile = {
    ...mockProfile,
    goal: "lose",
    kcal_target: 2000,
    weight_kg: 80,
    height_cm: 180,
    birth_year: new Date().getFullYear() - 40,
    sex: "male",
    activity_level: 1.6,
  }

  it("offers the estimate as a suggestion and applies it only on click", async () => {
    vi.mocked(getProfile).mockResolvedValue(bodyProfile)
    renderWithRouter(<HouseholdSection />)
    expect(
      await screen.findByText("Suggested for your goal: 2,270 kcal")
    ).toBeInTheDocument()
    // The typed target stays until the user takes the suggestion.
    expect(screen.getByLabelText(/^Daily kcal target/)).toHaveValue(2000)
    expect(updateProfile).not.toHaveBeenCalled()
    await userEvent.click(screen.getByRole("button", { name: "Use this" }))
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ kcal_target: 2270, goal: "lose" })
      )
    )
    expect(
      await screen.findByText(
        "Your target matches the estimate for your goal (2,270 kcal)."
      )
    ).toBeInTheDocument()
  })

  it("changing the goal refreshes the suggestion, not the target", async () => {
    vi.mocked(getProfile).mockResolvedValue(bodyProfile)
    renderWithRouter(<HouseholdSection />)
    await userEvent.click(
      await screen.findByRole("radio", { name: "Keep my weight" })
    )
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ goal: "maintain", kcal_target: 2000 })
      )
    )
    expect(
      await screen.findByText("Suggested for your goal: 2,770 kcal")
    ).toBeInTheDocument()
  })

  it("saves a body field on blur and clears it when emptied", async () => {
    renderWithRouter(<HouseholdSection />)
    const weight = await screen.findByLabelText(/^Weight/)
    await userEvent.type(weight, "72.5")
    await userEvent.tab()
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ weight_kg: 72.5 })
      )
    )
  })

  it("without a weight protein is a share of the kcal, checked with fat and carbs", async () => {
    vi.mocked(getProfile).mockResolvedValue({
      ...mockProfile,
      kcal_target: 2000,
      fat_pct: 50,
      carbs_pct: 30,
    })
    const user = userEvent.setup()
    renderWithRouter(<HouseholdSection />)
    expect(screen.queryByLabelText(/^Protein per kg/)).toBeNull()
    await user.type(await screen.findByLabelText(/^Protein %/), "30")
    await user.tab()
    expect(
      await screen.findByText(
        "Protein, fat and carbs add up to more than 100 %."
      )
    ).toBeInTheDocument()
    expect(updateProfile).not.toHaveBeenCalled()
    await user.clear(screen.getByLabelText(/^Protein %/))
    await user.type(screen.getByLabelText(/^Protein %/), "20")
    await user.tab()
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ protein_pct: 20 })
      )
    )
  })

  it("with a weight protein is set per kg and shows the goal default", async () => {
    vi.mocked(getProfile).mockResolvedValue({
      ...mockProfile,
      goal: "lose",
      weight_kg: 70,
      protein_pct: 30,
    })
    renderWithRouter(<HouseholdSection />)
    const factor = await screen.findByLabelText(/^Protein per kg/)
    expect(screen.queryByLabelText(/^Protein %/)).toBeNull()
    expect(factor).toHaveAttribute("placeholder", "1.6")
    expect(
      screen.getByText(/Empty uses 1\.6 g\/kg for your goal: about 112 g a day/)
    ).toBeInTheDocument()
    await userEvent.type(factor, "0.5")
    await userEvent.tab()
    expect(updateProfile).not.toHaveBeenCalled()
    await userEvent.clear(factor)
    await userEvent.type(factor, "1.8")
    await userEvent.tab()
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ protein_g_per_kg: 1.8 })
      )
    )
  })

  it("keeps fat and carbs behind a closed disclosure until one is set", async () => {
    renderWithRouter(<HouseholdSection />)
    const summary = await screen.findByText("Fat and carbs (optional)")
    expect(summary.closest("details")).not.toHaveAttribute("open")
    await userEvent.click(summary)
    await userEvent.type(screen.getByLabelText(/^Fat %/), "30")
    await userEvent.tab()
    await waitFor(() =>
      expect(updateProfile).toHaveBeenCalledWith(
        expect.objectContaining({ fat_pct: 30 })
      )
    )
  })
})

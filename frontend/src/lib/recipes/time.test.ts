import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"

import { recipeTime } from "./time"

describe("recipeTime", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  it("names preparation and cooking apart", () => {
    expect(recipeTime({ prep_minutes: 15, cook_minutes: 30 }, i18n.t)).toBe(
      "15 min prep · 30 min cooking"
    )
  })

  it("names the one it has, and nothing without any", () => {
    expect(recipeTime({ prep_minutes: 0, cook_minutes: 45 }, i18n.t)).toBe(
      "45 min cooking"
    )
    expect(recipeTime({ prep_minutes: 10, cook_minutes: null }, i18n.t)).toBe(
      "10 min prep"
    )
    expect(recipeTime({}, i18n.t)).toBeNull()
  })

  it("is German too", async () => {
    await i18n.changeLanguage("de")
    expect(recipeTime({ prep_minutes: 15, cook_minutes: 30 }, i18n.t)).toBe(
      "15 Min. Vorbereitung · 30 Min. Kochen"
    )
  })
})

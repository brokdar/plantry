import { describe, expect, it } from "vitest"

import type { PlanDay } from "@/lib/api/plan"

import { dayFit, fitOf } from "./fit"

const targets = { kcal: 2000, protein_g: 120, fat_g: 70, carbs_g: 220 }

function day(kcal: number, target_kcal: number | null = 2000): PlanDay {
  return {
    date: "2026-11-02",
    macros: { kcal, protein: 60, carbs: 220, fat: 70 },
    complete: true,
    missing: [],
    target_kcal,
  } as PlanDay
}

describe("fitOf", () => {
  it("counts energy within 10 % as fitting (D9)", () => {
    expect(fitOf("kcal", 1800, 2000)).toBe("ok")
    expect(fitOf("kcal", 2200, 2000)).toBe("ok")
    expect(fitOf("kcal", 1799, 2000)).toBe("low")
    expect(fitOf("kcal", 2201, 2000)).toBe("high")
  })

  it("never calls a value off without a target", () => {
    expect(fitOf("protein", 10, 0)).toBe("ok")
  })
})

describe("dayFit", () => {
  it("scales the macro targets with the day's kcal target", () => {
    // Breakfast skipped: the day's target is three quarters of the week's.
    const fit = dayFit(day(1500, 1500), targets)!
    expect(fit.target.kcal).toBe(1500)
    expect(fit.target.protein).toBe(90)
    expect(fit.fit.kcal).toBe("ok")
    expect(fit.fit.protein).toBe("low")
  })

  it("is null without targets or a day target", () => {
    expect(dayFit(day(1500), null)).toBeNull()
    expect(dayFit(day(1500, null), targets)).toBeNull()
  })
})

import { describe, expect, it } from "vitest"

import { macroSumValid } from "./nutrition-targets"

describe("nutrition targets", () => {
  it("accepts macro sums up to 100 %", () => {
    const base = { protein_pct: 40, fat_pct: 30 }
    expect(macroSumValid({ ...base, carbs_pct: 30 })).toBe(true)
    expect(macroSumValid({ ...base, carbs_pct: 31 })).toBe(false)
  })

  it("counts unset shares as 0", () => {
    expect(
      macroSumValid({ protein_pct: null, fat_pct: 60, carbs_pct: null })
    ).toBe(true)
  })
})

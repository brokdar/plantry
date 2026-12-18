import type { DayMacros, PlanDay, PlanTargets } from "@/lib/api/plan"

/** Whether a value sits in its range, below or above it. */
export type Fit = "ok" | "low" | "high"

export type MacroKey = "kcal" | "protein" | "carbs" | "fat"

/** The share of the target each value may stray before it counts as off:
 *  energy ±10 % (D9), the macros by how much a day may swing. */
const BANDS: Record<MacroKey, [number, number]> = {
  kcal: [0.9, 1.1],
  protein: [0.85, 1.4],
  carbs: [0.75, 1.2],
  fat: [0.8, 1.15],
}

export function fitOf(key: MacroKey, value: number, target: number): Fit {
  if (!(target > 0)) return "ok"
  const r = value / target
  const [lo, hi] = BANDS[key]
  return r < lo ? "low" : r > hi ? "high" : "ok"
}

/** A day's targets per eater: the API's kcal target for the day (skipped
 *  meals and light requests taken out), the macros scaled with it. Null
 *  without a kcal target. */
export function dayTargets(
  day: PlanDay,
  targets: PlanTargets | null
): DayMacros | null {
  if (!targets || day.target_kcal == null || !(targets.kcal > 0)) return null
  const share = day.target_kcal / targets.kcal
  return {
    kcal: day.target_kcal,
    protein: targets.protein_g * share,
    carbs: targets.carbs_g * share,
    fat: targets.fat_g * share,
  }
}

export interface DayFit {
  value: DayMacros
  target: DayMacros
  fit: Record<MacroKey, Fit>
}

/** A planned day against its targets; null without targets. */
export function dayFit(
  day: PlanDay,
  targets: PlanTargets | null
): DayFit | null {
  const target = dayTargets(day, targets)
  if (!target) return null
  const v = day.macros
  return {
    value: v,
    target,
    fit: {
      kcal: fitOf("kcal", v.kcal, target.kcal),
      protein: fitOf("protein", v.protein, target.protein),
      carbs: fitOf("carbs", v.carbs, target.carbs),
      fat: fitOf("fat", v.fat, target.fat),
    },
  }
}

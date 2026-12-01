import type { Goal } from "@/lib/api/profile"

/** The nutrition goal and daily targets as stored on the profile. */
export interface NutritionTargets {
  goal: Goal
  kcal_target: number | null
  protein_pct: number | null
  fat_pct: number | null
  carbs_pct: number | null
}

/** What a profile without a kcal target starts with (setup wizard, Skip). */
export const DEFAULT_NUTRITION: Omit<NutritionTargets, "goal"> = {
  kcal_target: 2200,
  protein_pct: 30,
  fat_pct: 30,
  carbs_pct: 40,
}

/** Client-side mirror of the server rule: macros add up to at most 100 %. */
export function macroSumValid(
  targets: Pick<NutritionTargets, "protein_pct" | "fat_pct" | "carbs_pct">
): boolean {
  const sum =
    (targets.protein_pct ?? 0) +
    (targets.fat_pct ?? 0) +
    (targets.carbs_pct ?? 0)
  return sum <= 100
}

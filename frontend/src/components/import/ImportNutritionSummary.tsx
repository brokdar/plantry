import { useQueries } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import { NutritionCompletenessWarning } from "@/components/recipes/NutritionCompletenessWarning"
import { getFoodNutrition, type MissingNutritionLeaf } from "@/lib/api/foods"
import type { LookupCandidate } from "@/lib/api/lookup"
import {
  MAX_PORTION_KCAL,
  perPortion,
  type Macros,
} from "@/lib/domain/nutrition"
import { resolveGrams } from "@/lib/domain/units"
import { foodKeys } from "@/lib/queries/keys"

import type { RowState } from "./IngredientResolveRow"

interface ImportNutritionSummaryProps {
  rows: readonly RowState[]
  /** False while any row still needs a choice; the total would under-count. */
  complete: boolean
  referencePortions: number
  sourceKcalPerServing: number | null
}

/** Grams of a row as it will be saved: a count unit goes through its
 *  grams per unit, a volume through the food's density, anything else
 *  through the shared unit defaults. */
function rowGrams(row: RowState, gramsPerMl?: number): number {
  if (row.countUnit !== null && row.unit === row.countUnit) {
    return row.amount * (row.portionGrams ?? 0)
  }
  if (row.unitGrams?.unit === row.unit) return row.amount * row.unitGrams.grams
  return resolveGrams(
    row.amount,
    row.unit,
    gramsPerMl ? [{ unit: "ml", grams: gramsPerMl }] : []
  ).grams
}

/** Per-100 g macros of a food that Save will add. */
function candidateMacros(c: LookupCandidate): Macros {
  return {
    kcal: c.kcal_100g ?? 0,
    protein: c.protein_100g ?? 0,
    fat: c.fat_100g ?? 0,
    carbs: c.carbs_100g ?? 0,
    fiber: c.fiber_100g ?? 0,
    sodium: c.sodium_100g ?? 0,
  }
}

/** kcal per portion of the recipe as it will be saved: each linked leaf's
 *  per-100 g nutrition (GET /api/foods/:id/nutrition), or a new food's own
 *  values, scaled by the row's grams through the shared `perPortion` helper. */
export function ImportNutritionSummary({
  rows,
  complete,
  referencePortions,
  sourceKcalPerServing,
}: ImportNutritionSummaryProps) {
  const { t, i18n } = useTranslation()
  const counted = rows.filter((r) => !r.removed && !r.toTaste)
  const ids = [
    ...new Set(counted.flatMap((r) => (r.foodId != null ? [r.foodId] : []))),
  ]

  const nutrition = useQueries({
    queries: ids.map((id) => ({
      queryKey: foodKeys.nutrition(id),
      queryFn: () => getFoodNutrition(id),
    })),
    combine: (results) => {
      if (results.some((r) => !r.data)) return null
      return new Map(ids.map((id, i) => [id, results[i].data!]))
    },
  })

  const whole = new Intl.NumberFormat(i18n.language, {
    maximumFractionDigits: 0,
  })

  let kcal: number | null = null
  let missing: MissingNutritionLeaf[] = []
  if (complete && nutrition && counted.length > 0) {
    kcal = perPortion({
      ingredients: counted.flatMap((r) => {
        const per_100g = r.newFood
          ? candidateMacros(r.newFood)
          : nutrition.get(r.foodId!)
        const density = nutrition.get(r.foodId ?? 0)?.grams_per_ml
        return per_100g ? [{ per_100g, grams: rowGrams(r, density) }] : []
      }),
      reference_portions: referencePortions,
    }).kcal
    const byId = new Map<number, MissingNutritionLeaf>()
    for (const n of nutrition.values()) {
      for (const leaf of n.missing) byId.set(leaf.id, leaf)
    }
    missing = [...byId.values()]
  }

  return (
    <div className="flex flex-col gap-3">
      <div
        data-testid="import-nutrition"
        className="flex flex-wrap items-baseline gap-x-6 gap-y-1"
      >
        {kcal != null ? (
          <p className="text-base font-semibold text-ink tabular-nums">
            {t("import.review.kcal_per_portion", { kcal: whole.format(kcal) })}
          </p>
        ) : (
          <p className="text-sm text-ink-muted">
            {t("import.review.kcal_pending")}
          </p>
        )}
        {sourceKcalPerServing != null && (
          <p className="text-sm text-ink-muted tabular-nums">
            {t("import.review.source_kcal", {
              kcal: whole.format(sourceKcalPerServing),
            })}
          </p>
        )}
      </div>
      {kcal != null && kcal > MAX_PORTION_KCAL && (
        <p
          id="import-portions-big"
          role="note"
          className="text-small text-warning"
        >
          {t("import.review.portion_too_big")}
        </p>
      )}
      <NutritionCompletenessWarning missing={missing} openInNewTab />
    </div>
  )
}

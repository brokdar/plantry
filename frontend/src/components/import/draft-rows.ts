import type { Draft, DraftIngredient } from "@/lib/api/import"
import { normalizeUnit, UNIT_DEFAULTS } from "@/lib/domain/units"

import type { RowState } from "./IngredientResolveRow"

/** The food the backend's match accepted for a line (MATCH-2: it checked
 *  nutrition, state and kcal band): a catalogue food, or one that is new to
 *  the library and is added on Save. Neither leaves the line for the user.
 *  Seeded here, not in the row, so a phone's collapsed rows have it too. */
function acceptedFood(
  ing: DraftIngredient
): Pick<RowState, "foodId" | "foodName" | "newFood"> {
  const m = ing.match
  const picked =
    m && m.status !== "unmatched" && m.pick >= 0
      ? m.candidates[m.pick]
      : undefined
  return {
    foodId: picked?.existing_id ?? null,
    foodName: picked?.name ?? null,
    newFood: picked && !picked.existing_id ? picked : null,
  }
}

/** What one unit of an accepted new food weighs by the match, for a volume
 *  line. A food of the library has its own density. */
function newFoodUnitGrams(ing: DraftIngredient): RowState["unitGrams"] {
  const m = ing.match
  if (!acceptedFood(ing).newFood || !m?.grams || !(ing.amount > 0)) return null
  if (UNIT_DEFAULTS[normalizeUnit(ing.unit)]?.kind !== "volume") return null
  return { unit: ing.unit, grams: m.grams / ing.amount }
}

/** The review's starting rows for a draft: a line starts linked to the
 *  backend's accepted match, otherwise it waits for one (P3: nothing is
 *  skipped; a line is matched or removed). */
export function draftRows(d: Draft): RowState[] {
  return d.ingredients.map((ing) => ({
    resolution: "existing",
    ...acceptedFood(ing),
    amount: ing.amount,
    unit: ing.unit || "g",
    countUnit: ing.portion_grams !== null || ing.needs_weight ? ing.unit : null,
    portionGrams: ing.portion_grams,
    portionEdited: false,
    unitGrams: newFoodUnitGrams(ing),
    toTaste: !!ing.to_taste,
    proposed: !!ing.proposed,
    removed: false,
    query: ing.name || ing.raw_text,
  }))
}

/** What still blocks Save on a row: a food, an amount or a weight per
 *  count unit; null when the row is ready (or removed). */
export type RowProblem = "match" | "amount" | "weight"

export function rowProblem(r: RowState): RowProblem | null {
  if (r.removed) return null
  if (!r.foodId && !r.newFood) return "match"
  if (r.toTaste) return null
  if (!(r.amount > 0)) return "amount"
  if (r.unit === r.countUnit && !((r.portionGrams ?? 0) > 0)) return "weight"
  return null
}

function likelyProblem(ing: DraftIngredient): boolean {
  return (
    ing.confidence === "unparsed" ||
    ing.match?.status === "unmatched" ||
    (!ing.to_taste && ing.amount === 0) ||
    ing.needs_weight
  )
}

/** Row indexes with the problem lines first (REV-3), otherwise in recipe
 *  order. Computed once per draft so rows do not jump while being fixed. */
export function draftOrder(d: Draft): number[] {
  const idx = d.ingredients.map((_, i) => i)
  const problems = idx.filter((i) => likelyProblem(d.ingredients[i]))
  return [...problems, ...idx.filter((i) => !problems.includes(i))]
}

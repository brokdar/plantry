import type { TFunction } from "i18next"

/**
 * A recipe's time in words, preparation and cooking apart ("15 min prep ·
 * 30 min cooking"): the preparation is the time somebody is busy, which is
 * what the kitchen minutes count by default. One time alone reads as that
 * one; null without any.
 */
export function recipeTime(
  recipe: { prep_minutes?: number | null; cook_minutes?: number | null },
  t: TFunction
): string | null {
  const parts = [
    recipe.prep_minutes
      ? t("recipe_time.prep", { n: recipe.prep_minutes })
      : null,
    recipe.cook_minutes
      ? t("recipe_time.cook", { n: recipe.cook_minutes })
      : null,
  ].filter(Boolean)
  return parts.length > 0 ? parts.join(" \u00b7 ") : null
}

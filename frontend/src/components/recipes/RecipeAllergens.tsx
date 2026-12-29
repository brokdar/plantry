import { Fragment } from "react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import type { ComposedFood, FoodAllergen } from "@/lib/api/foods"
import { allergenName } from "@/lib/i18n/allergens"

/** What the recipe contains as far as Plantry knows, each with the ingredient
 *  that brings it, linked to where it is corrected: "Contains celery
 *  (Ketchup), gluten (Spaghetti)". Nothing when nothing is known: that is no
 *  "free of". */
export function RecipeAllergens({
  allergens = [],
}: Pick<ComposedFood, "allergens">) {
  const { t, i18n } = useTranslation()
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  const byIngredient = new Map<number | undefined, FoodAllergen[]>()
  for (const a of allergens) {
    byIngredient.set(a.food_id, [...(byIngredient.get(a.food_id) ?? []), a])
  }
  if (byIngredient.size === 0) return null
  return (
    <p
      className="text-small text-ink-muted pointer-coarse:leading-8"
      data-testid="recipe-allergens"
    >
      {t("allergens.contains")}{" "}
      {[...byIngredient].map(([id, groups], i) => (
        <Fragment key={id}>
          {i > 0 && ", "}
          <span className="text-ink">
            {list.format(groups.map((g) => allergenName(g.code, t)))}
          </span>
          {"\u00a0("}
          <Link
            to="/recipes/ingredients/$id/edit"
            params={{ id: String(id) }}
            className="rounded-sm underline underline-offset-2 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:py-3.5"
          >
            {groups[0].ingredient}
          </Link>
          )
        </Fragment>
      ))}
    </p>
  )
}

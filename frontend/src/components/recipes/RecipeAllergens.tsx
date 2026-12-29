import { Fragment } from "react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import type { ComposedFood, FoodAllergen } from "@/lib/api/foods"
import { allergenName } from "@/lib/i18n/allergens"

/** The allergens in the order given, those brought by exactly the same
 *  ingredients together. */
function byIngredients(allergens: readonly FoodAllergen[]) {
  const byCode = new Map<string, FoodAllergen[]>()
  for (const a of allergens) {
    byCode.set(a.code, [...(byCode.get(a.code) ?? []), a])
  }
  const groups = new Map<string, { codes: string[]; from: FoodAllergen[] }>()
  for (const [code, from] of byCode) {
    const key = from.map((a) => a.food_id).join()
    const group = groups.get(key)
    if (group) group.codes.push(code)
    else groups.set(key, { codes: [code], from })
  }
  return [...groups]
}

/** What the recipe contains as far as Plantry knows, each with every
 *  ingredient that brings it, linked to where it is corrected: "Contains
 *  gluten (Spaghetti), celery (Ketchup, Vegetable broth)". Nothing when
 *  nothing is known: that is no "free of". */
export function RecipeAllergens({
  allergens = [],
}: Pick<ComposedFood, "allergens">) {
  const { t, i18n } = useTranslation()
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  if (allergens.length === 0) return null
  return (
    <p
      className="text-small text-ink-muted pointer-coarse:leading-8"
      data-testid="recipe-allergens"
    >
      {t("allergens.contains")}{" "}
      {byIngredients(allergens).map(([key, { codes, from }], i) => (
        <Fragment key={key}>
          {i > 0 && ", "}
          <span className="text-ink">
            {list.format(codes.map((code) => allergenName(code, t)))}
          </span>
          {"\u00a0("}
          {from.map((a, j) => (
            <Fragment key={a.food_id}>
              {j > 0 && ", "}
              <Link
                to="/recipes/ingredients/$id/edit"
                params={{ id: String(a.food_id) }}
                className="rounded-sm underline underline-offset-2 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:py-3.5"
              >
                {a.ingredient}
              </Link>
            </Fragment>
          ))}
          )
        </Fragment>
      ))}
    </p>
  )
}

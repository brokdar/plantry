import { Fragment } from "react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"

import type { ComposedFood, FoodAllergen } from "@/lib/api/foods"
import { LabelChecksFailed } from "@/components/ingredients/LabelChecksFailed"
import { allergenName } from "@/lib/i18n/allergens"
import { useLabelChecks } from "@/lib/queries/foods"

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

/** An ingredient's name, linked to where its allergens are set. */
function IngredientLink({ id, name }: { id?: number; name?: string }) {
  return (
    <Link
      to="/recipes/ingredients/$id/edit"
      params={{ id: String(id) }}
      className="rounded-sm underline underline-offset-2 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:py-3.5"
    >
      {name}
    </Link>
  )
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
              <IngredientLink id={a.food_id} name={a.ingredient} />
            </Fragment>
          ))}
          )
        </Fragment>
      ))}
    </p>
  )
}

/** The ingredients that could contain one of the household's allergens, which
 *  only their label tells: "Check the label: Ketchup (celery)". Nothing when
 *  nothing is open: that is no "free of". A failed load says so. */
export function RecipeLabelChecks({ id }: { id: number }) {
  const { t, i18n } = useTranslation()
  const checks = useLabelChecks(id)
  const items = checks.data?.items ?? []
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  if (checks.isError) {
    return <LabelChecksFailed onRetry={() => void checks.refetch()} />
  }
  if (items.length === 0) return null
  return (
    <p
      className="text-small text-ink-muted pointer-coarse:leading-8"
      data-testid="recipe-label-checks"
    >
      {t("allergens.label.recipe")}{" "}
      {items.map((item, i) => (
        <Fragment key={item.food_id}>
          {i > 0 && ", "}
          <IngredientLink id={item.food_id} name={item.name} />
          {"\u00a0("}
          <span className="text-ink">
            {list.format(item.allergens.map((code) => allergenName(code, t)))}
          </span>
          )
        </Fragment>
      ))}
    </p>
  )
}

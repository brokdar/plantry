import { Link } from "@tanstack/react-router"
import { ExternalLink, Heart, Info, Lock, UtensilsCrossed } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Skeleton } from "@/components/ui/skeleton"
import { DialogTitle } from "@/components/ui/dialog"
import type { ScaledIngredient } from "@/lib/api/foods"
import type { Plate } from "@/lib/api/plates"
import { imageURL } from "@/lib/image-url"
import type { BoardCell } from "@/lib/plan/board"
import { formatQuantity, type Formatter } from "@/lib/plan/format"
import { sourceLink } from "@/lib/recipes/source-link"
import { recipeTime } from "@/lib/recipes/time"
import { useFood, useScaled } from "@/lib/queries/foods"
import { cn } from "@/lib/utils"

import { useTileActions } from "./use-tile-actions"

type PlateCellT = BoardCell & { plate: Plate }

/**
 * The detail overlay's head (plan redesign D15): the photo with the
 * favourite heart, "Di Abendessen, 29. Dez." with a lock when pinned, the
 * dish's name (the overlay's title) and the reason line (D19).
 */
export function DetailHero({
  cell,
  where,
  readOnly,
}: {
  cell: PlateCellT
  where: string
  readOnly: boolean
}) {
  const { t } = useTranslation()
  const actions = useTileActions()
  const src = imageURL(cell.mainImage, null, 800)
  const pinned = cell.plate.state === "confirmed"
  const name = cell.mainName ?? t("plan.cell.empty_plate")
  // "New: never eaten yet" was true when the week was planned; a warning
  // that the dish was on the plan recently takes its place.
  const repeated = cell.warnings.some((w) =>
    w.issue?.code.startsWith("variety_")
  )
  // The reason stays with the plate when its dish is replaced: "Leftovers from
  // the cook day" must not stand on a meal that is no leftover any more.
  const stale =
    cell.plate.reason_code === "leftovers" && cell.subline !== "leftover"
  const reason =
    (cell.plate.reason_code === "new" && repeated) || stale
      ? null
      : cell.plate.reason_code
  return (
    <header className="flex flex-col gap-3">
      <div className="relative h-[200px] overflow-hidden rounded-[12px] bg-panel-sunken max-sm:h-[168px]">
        {src ? (
          <img src={src} alt="" className="size-full object-cover" />
        ) : (
          <span className="grid size-full place-items-center text-ink-muted">
            <UtensilsCrossed className="size-7" strokeWidth={1.5} aria-hidden />
          </span>
        )}
        {cell.mainFoodId !== null && !readOnly && (
          <button
            type="button"
            aria-pressed={cell.favorite}
            aria-label={t("plan.tile.fav")}
            data-testid="detail-fav"
            disabled={actions.pending}
            onClick={() =>
              actions.setFavorite(cell.mainFoodId!, !cell.favorite)
            }
            className="absolute top-3 left-3 grid size-9 place-items-center rounded-full bg-white/94 text-[#18201b] shadow-sm hover:bg-white focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none disabled:opacity-60 pointer-coarse:size-11"
          >
            <Heart
              className={cn("size-[18px]", cell.favorite && "fill-current")}
              strokeWidth={2}
              aria-hidden
            />
          </button>
        )}
      </div>
      <div className="flex flex-col gap-1">
        <p
          className="flex items-center gap-1.5 text-[13px] text-ink-muted"
          data-testid="detail-when"
        >
          {where}
          {pinned && (
            <span className="inline-flex items-center gap-1 text-ink">
              <Lock className="size-3.5" strokeWidth={2} aria-hidden />
              {t("plan.detail.pinned")}
            </span>
          )}
        </p>
        <DialogTitle className="text-[24px] leading-tight font-bold text-ink max-sm:text-[21px]">
          {name}
        </DialogTitle>
        {reason && (
          <p
            className="flex items-start gap-1.5 text-[13px] text-ink-muted"
            data-testid="detail-reason"
          >
            <Info
              className="mt-0.5 size-3.5 shrink-0"
              strokeWidth={2}
              aria-hidden
            />
            {t(`plan.reason.${reason}`)}
          </p>
        )}
      </div>
    </header>
  )
}

/**
 * The detail overlay's recipe (D15, right column): the main dish's
 * ingredients scaled to the portions on this plate (portions per eater ×
 * eaters), its steps with the total time, and links to the recipe page and
 * the original.
 */
export function RecipeColumn({ plate }: { plate: Plate }) {
  const { t } = useTranslation()
  const main = [...plate.components]
    .sort((a, b) => a.sort_order - b.sort_order)
    .find((c) => c.position === "main" && c.kind === "composed")
  // A meal of single foods has nothing to cook: say so, not a blank column.
  if (!main)
    return (
      <p className="text-[14px] text-ink-muted" data-testid="detail-no-recipe">
        {t("plan.detail.no_recipe")}
      </p>
    )
  const portions = (main.portions ?? 1) * plate.eaters
  return <Recipe foodId={main.food_id} portions={portions} />
}

function Recipe({ foodId, portions }: { foodId: number; portions: number }) {
  const { t, i18n } = useTranslation()
  const food = useFood(foodId)
  const scaled = useScaled(foodId, portions)
  const recipe = food.data?.kind === "composed" ? food.data : null
  const steps = [...(recipe?.instructions ?? [])].sort(
    (a, b) => a.step_number - b.step_number
  )
  const time = recipe ? recipeTime(recipe, t) : null
  const source = sourceLink(recipe?.source_url)
  const heading = "text-[15px] font-semibold text-ink"
  return (
    <div className="flex flex-col gap-6" data-testid="detail-recipe">
      <section aria-labelledby="detail-ingredients" className="flex flex-col">
        <h3 id="detail-ingredients" className={heading}>
          {t("plan.detail.ingredients", {
            count: portions,
            portions: portions.toLocaleString(i18n.language, {
              maximumFractionDigits: 2,
            }),
          })}
        </h3>
        {!scaled.data ? (
          <div className="mt-2 flex flex-col gap-2">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-6 w-full" />
            ))}
          </div>
        ) : (
          <ul
            className="mt-2 flex flex-col divide-y divide-line border-y border-line"
            data-testid="detail-ingredients"
          >
            {/* A recipe may list the same ingredient twice. */}
            {scaled.data.ingredients.map((ing, i) => (
              <Ingredient key={`${ing.child_id}:${i}`} ing={ing} f={i18n} />
            ))}
          </ul>
        )}
      </section>
      {steps.length > 0 && (
        <section aria-labelledby="detail-steps" className="flex flex-col gap-3">
          <h3 id="detail-steps" className={heading}>
            {time
              ? t("plan.detail.steps_time", { time })
              : t("recipe_detail.steps")}
          </h3>
          <ol className="flex flex-col gap-3">
            {steps.map((step, i) => (
              <li key={step.id} className="flex gap-3 text-[14px]">
                <span className="w-5 shrink-0 text-right font-semibold text-ink-muted tabular-nums">
                  {i + 1}
                </span>
                <p className="leading-relaxed whitespace-pre-line">
                  {step.text}
                </p>
              </li>
            ))}
          </ol>
        </section>
      )}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-[14px] font-semibold">
        <Link
          to="/recipes/$id"
          params={{ id: String(foodId) }}
          className="text-accent underline-offset-4 hover:underline"
          data-testid="detail-open-recipe"
        >
          {t("plan.detail.open_recipe")}
        </Link>
        {source && (
          <a
            href={source.href}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex items-center gap-1 text-ink-muted underline-offset-4 hover:text-ink hover:underline"
          >
            {t("plan.detail.original")}
            <ExternalLink className="size-3.5" strokeWidth={2} aria-hidden />
          </a>
        )}
      </div>
    </div>
  )
}

function Ingredient({ ing, f }: { ing: ScaledIngredient; f: Formatter }) {
  const { t } = useTranslation()
  const shown = ing.to_taste
    ? t("ingredient.to_taste")
    : formatQuantity(ing.display.amount, ing.display.unit, f)
  return (
    <li className="flex gap-3 py-2 text-[14px]">
      <span className="w-[5.5rem] shrink-0 text-right text-ink-muted tabular-nums">
        {shown}
      </span>
      <span>{ing.name}</span>
    </li>
  )
}

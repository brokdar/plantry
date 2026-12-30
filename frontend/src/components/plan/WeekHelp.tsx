import { Link } from "@tanstack/react-router"
import { useEffect, useRef, type ReactNode } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import type { WeekCause, WeekWay } from "@/lib/api/meal"
import type { Plan } from "@/lib/api/plan"
import { allergenName } from "@/lib/i18n/allergens"
import {
  formatAmount,
  formatNumber,
  formatQuantity,
  weekdayShort,
  type Formatter,
} from "@/lib/plan/format"
import { cellLabel } from "@/lib/plan/meal-actions"
import { figureOf, isOpenFigure } from "@/lib/plan/verdict"
import {
  useApplyAlternative,
  useWeekHelp,
  type DescribeAlsoChanged,
} from "@/lib/queries/meal"
import { slotLabel } from "@/lib/slot-label"
import { cn } from "@/lib/utils"

const action = "h-11 md:pointer-fine:h-8"

/**
 * What helps a week that does not fit (`POST /api/plan/ways`), asked when it
 * opens and again after every change of the plan: changes the server tried,
 * each applied with one Undo, and facts beside them, which are never said to
 * be the reason. While it asks, the last answer keeps its place, unseen.
 */
export function WeekHelp({
  id,
  plan,
  describe,
  onPoint,
  onApplied,
}: {
  id: string
  plan: Plan
  describe?: DescribeAlsoChanged
  /** The meal (`date|slotId`) of the row pointed at; null for none. */
  onPoint: (key: string | null) => void
  /** A change went through or failed, and the plan is read again. */
  onApplied: () => void
}) {
  const { t } = useTranslation()
  const help = useWeekHelp(plan.window.start)
  const apply = useApplyAlternative(describe)
  // A second tap can come before the buttons are drawn disabled.
  const applying = useRef(false)

  function applyWay(way: WeekWay) {
    if (applying.current) return
    applying.current = true
    const done = () => {
      applying.current = false
      onApplied()
    }
    apply.mutateAsync({ plateId: way.plate_id, alt: way }).then(done, done)
  }

  return (
    <div
      id={id}
      role="region"
      aria-label={t("plan.week.hint_help")}
      aria-busy={help.isFetching}
      data-testid="week-help"
      className="relative min-h-11 flex-[1_1_100%] text-small"
    >
      {help.isFetching && (
        <Skeleton className="absolute inset-0 max-w-[70ch] rounded-cell" />
      )}
      <div
        className={cn(
          "flex max-w-[70ch] flex-col gap-3",
          help.isFetching && "invisible"
        )}
      >
        {help.isError ? (
          <div role="alert" className="flex flex-wrap items-center gap-x-4">
            <p className="text-danger">{t("plan.week.help.error")}</p>
            <Button
              variant="outline"
              className={action}
              onClick={() => void help.refetch()}
            >
              {t("common.retry")}
            </Button>
          </div>
        ) : (
          help.data && (
            <>
              {help.data.ways.length === 0 && (
                <p className="text-ink">{t("plan.week.help.none")}</p>
              )}
              <ul className="flex flex-col gap-3">
                {help.data.ways.map((way) => (
                  <WayRow
                    key={`${way.date}-${way.kind}-${way.food_id}`}
                    id={`${id}-${way.date}`}
                    way={way}
                    plan={plan}
                    disabled={apply.isPending}
                    onPoint={onPoint}
                    onApply={() => applyWay(way)}
                  />
                ))}
                {help.data.causes.map((cause) => (
                  <CauseRow key={cause.code} cause={cause} />
                ))}
              </ul>
            </>
          )
        )}
      </div>
    </div>
  )
}

/** Side by side where there is room, else the action below (`HintList`). */
const row =
  "flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 text-ink-muted"
const rowText = "min-w-0 flex-[1_1_18rem] wrap-anywhere"

function WayRow({
  id,
  way,
  plan,
  disabled,
  onPoint,
  onApply,
}: {
  id: string
  way: WeekWay
  plan: Plan
  disabled: boolean
  onPoint: (key: string | null) => void
  onApply: () => void
}) {
  const { t, i18n } = useTranslation()
  // A row that goes under the pointer sends no leave.
  useEffect(() => () => onPoint(null), [onPoint])
  const point = () => onPoint(`${way.date}|${way.slot_id}`)
  const slotName = (slot: number) =>
    slotLabel(t, plan.slots.find((s) => s.id === slot)?.name_key ?? "")
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  return (
    <li
      data-testid="week-way"
      data-kind={way.kind}
      className={row}
      onPointerEnter={point}
      onPointerLeave={() => onPoint(null)}
      onFocus={point}
      onBlur={() => onPoint(null)}
    >
      <span id={id} className={cn(rowText, "flex flex-col")}>
        <span className="text-ink">
          <b className="font-semibold">{cellLabel(way, t, i18n, slotName)}: </b>
          {changeText(way, plan, i18n)}
        </span>
        <span className="tabular-nums">
          {effectText(way, plan, i18n)}
          {way.week_state_after === "fits" &&
            ` ${t("plan.week.help.week_fits")}`}
        </span>
        {way.check_label && (
          <span>
            {t("allergens.label.recipe")}{" "}
            {way.check_label
              .map(
                ({ name, allergens }) =>
                  `${name}\u00a0(${list.format(allergens.map((a) => allergenName(a, t)))})`
              )
              .join(", ")}
          </span>
        )}
      </span>
      <Button
        variant="outline"
        aria-describedby={id}
        className={action}
        disabled={disabled}
        onClick={onApply}
      >
        {t("plan.week.help.apply")}
      </Button>
    </li>
  )
}

function CauseRow({ cause }: { cause: WeekCause }) {
  const { t } = useTranslation()
  let text: ReactNode
  let link: ReactNode
  if (cause.code === "library_protein") {
    const { enough, mains } = cause.params
    text = t("plan.week.help.protein", { count: enough, mains })
    link = (
      <Link to="/recipes" search={{ role: "main" }}>
        {t("plan.week.help.protein_link")}
      </Link>
    )
  } else if (cause.code === "meals_empty") {
    const { empty, cooks_per_day, cooking_days, batch } = cause.params
    text = `${t("plan.week.help.empty", { count: empty })} ${t(
      `plan.week.help.empty_set_${batch ? "batch" : "fresh"}`,
      { cooks: cooks_per_day, days: cooking_days }
    )}`
    link = (
      <Link to="/settings/$section" params={{ section: "cooking" }}>
        {t("plan.week.help.empty_link")}
      </Link>
    )
  } else return null
  return (
    <li data-testid="week-cause" data-code={cause.code} className={row}>
      <span className={rowText}>{text}</span>
      <Button asChild variant="outline" className={action}>
        {link}
      </Button>
    </li>
  )
}

/** The change in words: "1¼ instead of 1½ portions of Banana shake". */
function changeText(way: WeekWay, plan: Plan, f: Formatter): string {
  const portions = way.unit === "portion"
  const amount = (n: number) =>
    portions
      ? f.t("plan.week.help.portions", {
          count: n > 1 ? 2 : 1,
          amount: formatAmount(n, f),
        })
      : formatQuantity(n, way.unit, f, 0)
  const { food, kind } = way
  if (kind === "portion") {
    return f.t("plan.week.help.way_portion", {
      food,
      from: amount(way.from ?? 0),
      to: portions ? formatAmount(way.to, f) : formatNumber(way.to, f),
    })
  }
  const old = plan.cells
    .find((c) => c.plate?.id === way.plate_id)
    ?.plate?.components.find((c) => c.food_id === way.replaces)?.food_name
  return f.t(`plan.week.help.way_${old ? "swap" : "add"}`, {
    food,
    old,
    amount: amount(way.to),
  })
}

/** The figures of the day that are off now, before and after. A way is only
 *  told when the server found its day to fit with it. */
function effectText(way: WeekWay, plan: Plan, f: Formatter): string {
  const verdict = plan.days.find((d) => d.date === way.date)?.verdict
  const off = (["kcal", "protein"] as const).filter((q) =>
    isOpenFigure(figureOf(verdict, q))
  )
  const figures = (off.length > 0 ? off : (["kcal"] as const)).map((q) => {
    const key = q === "kcal" ? "kcal" : "protein_g"
    const [before, after] = [way.day_before[key], way.day_after[key]]
    // A small step must not read as none ("157 → 157 g").
    const digits = Math.round(before) === Math.round(after) ? 1 : 0
    return f.t(`plan.week.help.fig_${q}`, {
      before: formatNumber(before, f, digits),
      after: formatNumber(after, f, digits),
    })
  })
  return f.t("plan.week.help.day_fits", {
    day: weekdayShort(way.date, f),
    figures: figures.join(", "),
  })
}

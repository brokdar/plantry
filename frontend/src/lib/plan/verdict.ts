import type {
  Quantity,
  Verdict,
  VerdictFigure,
  WeekVerdict,
} from "@/lib/api/plan"

import { formatNumber, type Formatter } from "./format"

/**
 * The server's verdict in words. Whether a day or the week fits is decided
 * by the planner's check alone (`Plan.verdict`, `PlanDay.verdict`): nothing
 * here compares a value with a target or holds a range of its own.
 */

export function figureOf(
  verdict: Verdict | null | undefined,
  quantity: Quantity
): VerdictFigure | undefined {
  return verdict?.figures.find((f) => f.quantity === quantity)
}

/** Off and still counting: not kept by the user. */
export function isOpenFigure(f: VerdictFigure | undefined): f is VerdictFigure {
  return !!f && f.state !== "ok" && !f.kept
}

/** Why an off figure is drawn calmly: the user kept it, or it is a near
 *  miss. Undefined for a figure in range and for one that needs a look. */
export function calmOf(
  f: VerdictFigure | undefined
): "kept" | "near" | undefined {
  if (!f || f.state === "ok") return undefined
  return f.kept ? "kept" : f.near ? "near" : undefined
}

/** A figure's state in a word: "fits", "too little", "just under",
 *  "too little, kept on purpose". A day under its energy minimum says so,
 *  kept or not. */
export function stateWord(f: VerdictFigure, fmt: Formatter): string {
  if (f.state === "ok") return fmt.t("plan.day.fit_ok")
  const word = f.hard
    ? fmt.t("plan.day.fit_floor")
    : f.near && !f.kept
      ? fmt.t("plan.day.fit_near")
      : fmt.t(`plan.day.fit_${f.state}`)
  return f.kept ? fmt.t("plan.day.fit_kept", { fit: word }) : word
}

/** The bound an off figure misses, else its target. */
function missed(f: VerdictFigure): number | undefined {
  if (f.state === "low") return f.low ?? f.target
  if (f.state === "high") return f.high ?? f.target
  return f.target
}

/** A figure's numbers as text. Whole numbers, with one decimal only where
 *  an off value would otherwise read the same as the bound it misses
 *  ("174.6 of 175 g", never "175 of 175 g, too little"). */
export function figureNumbers(
  f: VerdictFigure,
  fmt: Formatter
): { value: string; target: string; low: string; high: string } {
  const bound = missed(f)
  const digits =
    f.state !== "ok" &&
    bound !== undefined &&
    Math.round(f.value) === Math.round(bound)
      ? 1
      : 0
  const n = (v: number | undefined) =>
    v === undefined ? "" : formatNumber(v, fmt, digits)
  return {
    value: n(f.value),
    target: n(f.target),
    // A share's range starts at 0 when it has no lower bound.
    low: n(f.low ?? (f.unit === "pct" ? 0 : undefined)),
    high: n(f.high),
  }
}

/** The week summary's sentence, from the week's verdict alone. `planned`:
 *  the week holds a meal. */
export function weekSentence(
  verdict: WeekVerdict | null,
  planned: boolean,
  fmt: Formatter
): string {
  const { t } = fmt
  if (!verdict) return t("plan.week.verdict_no_target")
  if (!planned) return t("plan.week.verdict_empty")

  const keptCount = verdict.kept + verdict.breaks_kept
  const kept =
    keptCount > 0 && t("plan.week.verdict_kept", { count: keptCount })
  const breaks =
    verdict.breaks > 0 &&
    t("plan.week.verdict_breaks", { count: verdict.breaks })
  // A planned day the check could not judge is named: the week is never
  // called fitting on the days it could judge alone.
  const unjudged =
    verdict.unjudged_days > 0 &&
    t("plan.week.verdict_unjudged_days", { count: verdict.unjudged_days })
  const sentence = (parts: (string | false)[]) =>
    parts.filter(Boolean).join(" ")

  if (verdict.days === 0) {
    return sentence([t("plan.week.verdict_unjudged"), breaks, kept])
  }
  if (verdict.state === "fits") {
    // The server's "fits" also covers a week whose every deviation is kept.
    // Kept is not fine: such a week is never said to fit.
    return kept
      ? `${kept} ${t("plan.week.verdict_kept_only")}`
      : t("plan.week.verdict_fits")
  }
  if (verdict.state === "unjudged") {
    return sentence([unjudged || t("plan.week.verdict_few_days"), kept])
  }

  const parts: (string | false)[] = [breaks]
  if (verdict.state === "near") parts.push(t("plan.week.verdict_near"))

  const kcal = figureOf(verdict, "kcal")
  if (isOpenFigure(kcal)) {
    parts.push(
      t(`plan.week.verdict_week_kcal_${kcal.state}`, figureNumbers(kcal, fmt))
    )
  }
  if (verdict.kcal_days_off > 0) {
    parts.push(
      t("plan.week.verdict_kcal_off", { count: verdict.kcal_days_off })
    )
  }
  // Not for a kept week figure: it is off, only not counted.
  if (
    verdict.state === "off" &&
    verdict.kcal_days_off === 0 &&
    (!kcal || kcal.state === "ok")
  ) {
    parts.push(t("plan.week.verdict_kcal_ok"))
  }

  // "Too low over the week" covers its days; a near miss does not.
  const protein = figureOf(verdict, "protein")
  if (isOpenFigure(protein)) {
    parts.push(
      t(
        `plan.week.verdict_week_protein_${protein.near ? "near" : "low"}`,
        figureNumbers(protein, fmt)
      )
    )
  }
  if (
    verdict.protein_days_low > 0 &&
    !(isOpenFigure(protein) && !protein.near)
  ) {
    parts.push(
      t("plan.week.verdict_protein_low", {
        count: verdict.protein_days_low,
        planned: verdict.days,
      })
    )
  }

  const carbs = figureOf(verdict, "carbs")
  if (isOpenFigure(carbs)) {
    parts.push(
      t(
        `plan.week.verdict_week_carbs_${carbs.state}`,
        figureNumbers(carbs, fmt)
      )
    )
  }
  const fat = figureOf(verdict, "fat")
  if (isOpenFigure(fat)) {
    parts.push(
      t(`plan.week.verdict_week_fat_${fat.state}`, figureNumbers(fat, fmt))
    )
  }
  return sentence([...parts, unjudged, kept])
}

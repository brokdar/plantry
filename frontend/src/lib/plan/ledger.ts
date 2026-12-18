import type { PlanDay, SoftIssue } from "@/lib/api/plan"

import { formatDate, formatNumber, type Formatter } from "./format"

const num = (v: string | number | undefined) => Number(v ?? 0)

export function dayHint(s: SoftIssue, f: Formatter): string {
  const day = formatDate(s.date!, f, { weekday: "short", day: "numeric" })
  const p = s.params
  const n = (v: string | number) => formatNumber(num(v), f)
  let code = s.code
  // The protein day hint has two bases: grams per kg or a share.
  if (code === "protein_below_target" && p.target_g === undefined) {
    code = "protein_below_share"
  }
  // An add-on's hint says why it is too much (light_meal, duplicates_main,
  // over_cap, day_limit, repeated).
  if (code === "add_on_excess") code = `add_on_excess_${p.reason}`
  return f.t(`plan.soft.${code}`, {
    day,
    kcal: n(p.kcal),
    low: n(p.band_low_kcal),
    high: n(p.band_high_kcal),
    protein: n(p.protein_g),
    target: n(p.target_g),
    pct: n(p.protein_pct),
    target_pct: n(p.target_pct),
    max: n(p.max_kcal),
    name: p.name,
    grams: n(p.grams),
    max_grams: n(p.max_grams),
  })
}

/** The label of a day's light mark ("Light day", "Light: Dinner", "Hearty:
 *  Dinner" for a hearty request); null on
 *  a day without a light request. `slotName` resolves "dinner" to the
 *  slot's display name. */
export function lightLabel(
  day: Pick<PlanDay, "light" | "light_slot" | "light_level">,
  slotName: (short: string) => string,
  f: Formatter
): string | null {
  const hearty = day.light_level === "hearty"
  if (day.light === "day") {
    return hearty ? f.t("plan.hearty.day") : f.t("plan.light.day")
  }
  if (day.light === "meal") {
    const slot = slotName(day.light_slot ?? "")
    return hearty
      ? f.t("plan.hearty.meal", { slot })
      : f.t("plan.light.meal", { slot })
  }
  return null
}

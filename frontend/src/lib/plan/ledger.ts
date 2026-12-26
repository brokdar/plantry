import type { PlanDay } from "@/lib/api/plan"

import type { Formatter } from "./format"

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

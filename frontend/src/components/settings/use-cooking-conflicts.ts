import { useTranslation } from "react-i18next"

import { useKitchen } from "@/lib/queries/kitchen"
import { useTimeSlots } from "@/lib/queries/slots"
import { slotLabel } from "@/lib/slot-label"

import { cookingConflicts, NO_DAY_LIMIT } from "./cooking-days"
import { useSettingField } from "./setting-field"

/** The conflicts of the stored cooking preferences in the user's words; each
 *  is null where there is none, and all are while the data loads. */
export function useCookingConflicts() {
  const { t, i18n } = useTranslation()
  const { data: kitchen } = useKitchen()
  const { data: slots } = useTimeSlots(true)
  const limit = useSettingField(
    "plan.max_cook_days_per_week",
    String(NO_DAY_LIMIT)
  )
  const batch = useSettingField("plan.batch_cooking", "true")
  if (!kitchen || !slots) {
    return { noLeftovers: null, freshMeals: null, limitWithoutEffect: null }
  }

  const { cookDays, noLeftovers, freshMeals, limitWithoutEffect } =
    cookingConflicts({
      days: kitchen.cook_days,
      limit: Number(limit.value),
      batch: batch.value === "true",
      slots: slots.items,
    })
  const names = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  return {
    noLeftovers: noLeftovers
      ? t("settings_page.cooking.conflict_batch", { days: cookDays })
      : null,
    freshMeals:
      freshMeals.length > 0
        ? t("settings_page.cooking.conflict_fresh", {
            count: freshMeals.length,
            meals: names.format(
              freshMeals.map((s) => slotLabel(t, s.name_key))
            ),
            days: cookDays,
          })
        : null,
    limitWithoutEffect: limitWithoutEffect
      ? t("settings_page.cooking.conflict_limit", {
          count: kitchen.cook_days.length,
        })
      : null,
  }
}

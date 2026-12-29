import { useTranslation } from "react-i18next"

import type { TimeSlot } from "@/lib/api/slots"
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
  const sessions = useSettingField("plan.max_cook_occasions_per_day", "1")
  const batch = useSettingField("plan.batch_cooking", "true")
  const keep = useSettingField("plan.default_keep_days", "3")
  const freezing = useSettingField("plan.freezing_enabled", "false")
  if (!kitchen || !slots) {
    return {
      limited: false,
      noLeftovers: null,
      freshMeals: null,
      tooLongBreak: null,
      waitingMeals: null,
      limitWithoutEffect: null,
      sameDishWithoutEffect: null,
      sameDishTooLong: null,
    }
  }

  const keepDays = Number(keep.value)
  const {
    cookDays,
    limited,
    noLeftovers,
    freshMeals,
    tooLongBreak,
    waitingMeals,
    limitWithoutEffect,
    sameDishWithoutEffect,
    sameDishTooLong,
  } = cookingConflicts({
    days: kitchen.cook_days,
    limit: Number(limit.value),
    sessions: Number(sessions.value),
    batch: batch.value === "true",
    keepDays,
    freezing: freezing.value === "true",
    slots: slots.items,
  })
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  const names = (meals: TimeSlot[]) =>
    list.format(meals.map((s) => slotLabel(t, s.name_key)))
  // Why some days don't cook: the setting that says so.
  const why = t(
    limited
      ? "settings_page.cooking.conflict_why_limit"
      : "settings_page.cooking.conflict_why_days",
    { days: cookDays }
  )
  return {
    limited,
    noLeftovers: noLeftovers
      ? t("settings_page.cooking.conflict_batch", { why })
      : null,
    freshMeals:
      freshMeals.length > 0
        ? t("settings_page.cooking.conflict_fresh", {
            count: freshMeals.length,
            meals: names(freshMeals),
            why,
          })
        : null,
    tooLongBreak:
      tooLongBreak > 0
        ? t(
            limited
              ? "settings_page.cooking.conflict_break_limit"
              : "settings_page.cooking.conflict_break",
            {
              limit: cookDays,
              count: tooLongBreak,
              keep: t("settings_page.days", { count: keepDays }),
            }
          )
        : null,
    waitingMeals:
      waitingMeals.length > 0
        ? t("settings_page.cooking.conflict_sessions", {
            fresh: names(freshMeals),
            waiting: names(waitingMeals),
          })
        : null,
    limitWithoutEffect: limitWithoutEffect
      ? t("settings_page.cooking.conflict_limit", {
          count: kitchen.cook_days.length,
        })
      : null,
    sameDishWithoutEffect: sameDishWithoutEffect
      ? t("settings_page.cooking.conflict_same_dish_batch")
      : null,
    sameDishTooLong:
      sameDishTooLong.length > 0
        ? t("settings_page.cooking.conflict_same_dish_keep", {
            meals: names(sameDishTooLong),
            keep: t("settings_page.days", { count: keepDays }),
            days: t("settings_page.days", { count: keepDays + 1 }),
          })
        : null,
  }
}

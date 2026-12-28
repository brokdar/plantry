import type { TFunction } from "i18next"

import type { Kitchen } from "@/lib/api/kitchen"
import type { TimeSlot } from "@/lib/api/slots"

/** 0 = Monday … 6 = Sunday, as the server counts them. */
export const WEEK = [0, 1, 2, 3, 4, 5, 6] as const

/** `plan.max_cook_days_per_week` at its top: no limit. */
export const NO_DAY_LIMIT = WEEK.length

/** From this many cooking days a week down, a dish comes up often. */
const FEW_COOK_DAYS = 3

const isWeekend = (day: number) => day >= 5

/** The cooking days with `day` switched; the last one stays. */
export function toggleCookDay(days: number[], day: number): number[] {
  const next = WEEK.filter((d) => (d === day) !== days.includes(d))
  return next.length > 0 ? next : days
}

/** The minutes of each day as they apply now: the day's own, else the
 *  weekday or weekend ones. */
export function minutesOfWeek(kitchen: Kitchen): number[] {
  if (kitchen.minutes_by_day.length > 0) return kitchen.minutes_by_day
  return WEEK.map((d) =>
    isWeekend(d) ? kitchen.minutes_weekend : kitchen.minutes_weekday
  )
}

export const cooksOnWeekdays = (days: number[]) =>
  days.some((d) => !isWeekend(d))

/** A cooking-day setting's effect line, honest about what few days cost. */
export function cookDaysText(t: TFunction, effect: string, days: number) {
  return days <= FEW_COOK_DAYS
    ? `${effect} ${t("settings_page.cooking.few_days")}`
    : effect
}

export interface CookingConflicts {
  /** How many days of a week cook at most. */
  cookDays: number
  /** Some days don't cook, and batch cooking is off: nothing to eat there. */
  noLeftovers: boolean
  /** The lunches and dinners that take no leftovers while some days don't
   *  cook: on those days nothing can be cooked for them. */
  freshMeals: TimeSlot[]
  /** The limit is not below the number of cooking days. */
  limitWithoutEffect: boolean
}

/** Where the cooking preferences work against each other. Each is said beside
 *  the settings it is about and blocks nothing. */
export function cookingConflicts({
  days,
  limit,
  batch,
  slots,
}: {
  days: number[]
  limit: number
  batch: boolean
  slots: TimeSlot[]
}): CookingConflicts {
  const cookDays = Math.min(days.length, limit)
  const idle = cookDays < WEEK.length
  return {
    cookDays,
    noLeftovers: idle && !batch,
    // Without batch cooking no meal has leftovers, whatever its setting.
    freshMeals:
      idle && batch
        ? slots.filter(
            (s) => s.active && s.kind === "meal" && s.takes_batch === false
          )
        : [],
    limitWithoutEffect: limit < NO_DAY_LIMIT && limit >= days.length,
  }
}

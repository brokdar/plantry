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

/** The cooking days with `day` on or off; the last one stays. */
export function setCookDay(days: number[], day: number, cooks: boolean) {
  const next = WEEK.filter((d) => (d === day ? cooks : days.includes(d)))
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

/** The most days in a row without cooking, around the week's end too. */
function longestBreak(days: number[]): number {
  return Math.max(...days.map((d, i) => (days[i + 1] ?? days[0]! + 7) - d - 1))
}

/** The same when only `limit` of the days cook: at best, as Plantry picks. */
function shortestBreak(days: number[], limit: number): number {
  if (days.length <= limit) return longestBreak(days)
  return Math.min(
    ...days.map((day) =>
      shortestBreak(
        days.filter((d) => d !== day),
        limit
      )
    )
  )
}

export interface CookingConflicts {
  /** How many days of a week cook at most. */
  cookDays: number
  /** The weekly limit keeps more days from cooking than the kitchen does. */
  limited: boolean
  /** Some days don't cook, and batch cooking is off: nothing to eat there. */
  noLeftovers: boolean
  /** The lunches and dinners that take no leftovers while some days don't
   *  cook: on those days nothing can be cooked for them. */
  freshMeals: TimeSlot[]
  /** The most days in a row without cooking when leftovers don't keep that
   *  long, else 0. */
  tooLongBreak: number
  /** With one cooking session a day the fresh meals take it: these meals,
   *  earlier in the day, wait for leftovers of another day. */
  waitingMeals: TimeSlot[]
  /** The limit is not below the number of cooking days. */
  limitWithoutEffect: boolean
  /** A meal asks for the same dish for several days, and batch cooking is off:
   *  no batch feeds it. */
  sameDishWithoutEffect: boolean
  /** The meals that ask for more days than leftovers keep, the cooking day
   *  included. */
  sameDishTooLong: TimeSlot[]
}

/** Where the cooking preferences work against each other. Each is said beside
 *  the settings it is about and blocks nothing. */
export function cookingConflicts({
  days,
  limit,
  sessions,
  batch,
  keepDays,
  freezing,
  slots,
}: {
  days: number[]
  limit: number
  sessions: number
  batch: boolean
  keepDays: number
  freezing: boolean
  slots: TimeSlot[]
}): CookingConflicts {
  const cookDays = Math.min(days.length, limit)
  const idle = cookDays < WEEK.length
  // Without batch cooking no meal has leftovers, whatever its setting.
  const meals =
    idle && batch ? slots.filter((s) => s.active && s.kind === "meal") : []
  const freshMeals = meals.filter((s) => s.takes_batch === false)
  const eaters = meals.filter((s) => s.takes_batch !== false)
  const pause = shortestBreak(days, limit)
  const runs = slots.filter(
    (s) => s.active && s.kind === "meal" && s.same_dish_days
  )
  return {
    cookDays,
    limited: limit < days.length,
    noLeftovers: idle && !batch,
    freshMeals,
    tooLongBreak:
      eaters.length > 0 && !freezing && pause > keepDays ? pause : 0,
    // A later meal eats what the fresh one cooked the same day.
    waitingMeals:
      sessions === 1
        ? eaters.filter((e) =>
            freshMeals.some((f) => e.sort_order < f.sort_order)
          )
        : [],
    limitWithoutEffect: limit < NO_DAY_LIMIT && limit >= days.length,
    sameDishWithoutEffect: runs.length > 0 && !batch,
    sameDishTooLong:
      batch && !freezing
        ? runs.filter((s) => s.same_dish_days! > keepDays + 1)
        : [],
  }
}

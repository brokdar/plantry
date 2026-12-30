import type { i18n } from "i18next"

import {
  FOOD_CLASSES,
  WEEKDAYS,
  type FoodClass,
  type FoodRule,
  type Weekday,
} from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import { slotLabel } from "@/lib/slot-label"

const WORK_WEEK = "mon,tue,wed,thu,fri"
const WEEKEND = "sat,sun"

type Lang = Pick<i18n, "t" | "language">

/** The class a typed word names, as the server reads it (foodrule.ClassOf). */
export function foodClassOf(word: string): FoodClass | undefined {
  const w = word.trim().toLowerCase()
  if (w === "fleisch") return "meat"
  if (w === "fisch") return "fish"
  if (/^vegetari\S*$/.test(w)) return "vegetarian"
  if (/^vegan\S*$/.test(w)) return "vegan"
  return FOOD_CLASSES.find((c) => c === w)
}

/** Vegetarian and vegan are about the whole meal: such a want holds for each
 *  meal it means. Any other want is met by one of them. */
export const isWholeMeal = (food: string) =>
  food === "vegetarian" || food === "vegan"

const joined = (names: string[], language: string, all: boolean) =>
  new Intl.ListFormat(language, {
    type: all ? "conjunction" : "disjunction",
  }).format(names)

/**
 * The rule as one sentence that says what the planner does with it
 * (BEHAVIOUR_SPEC v1.25): a never without days or a meal holds on every day or
 * at every meal; a want without a meal means the lunches and dinners, and
 * without days one meal of the week, but a vegetarian or vegan want each of
 * its meals.
 */
export function foodRuleSentence(
  rule: FoodRule,
  slots: TimeSlot[],
  lang: Lang
): string {
  const { t, language } = lang
  const text = t(`settings_page.taste.rules.sentence.${rule.rule}`, {
    food: foodText(rule.food, lang),
    meals: mealsText(rule, slots, lang),
    days: daysText(rule, lang),
  })
    .replace(/\s+/g, " ")
    .trim()
  return text.charAt(0).toLocaleUpperCase(language) + text.slice(1)
}

function foodText(food: string, { t }: Lang): string {
  return (FOOD_CLASSES as readonly string[]).includes(food)
    ? t(`settings_page.taste.rules.sentence.food.${food}`)
    : food
}

function mealsText(rule: FoodRule, slots: TimeSlot[], lang: Lang): string {
  if (rule.slot_id === null && rule.rule === "never") return ""
  const { t, language } = lang
  const meals = slots.filter((s) =>
    rule.slot_id === null
      ? s.active && s.kind === "meal"
      : s.id === rule.slot_id
  )
  if (meals.length === 0) return ""
  const keys = meals.map((s) => s.name_key.replace(/^slot\./, ""))
  const usual = keys.every((k) => ["breakfast", "lunch", "dinner"].includes(k))
  const names = meals.map((s) => {
    const meal = slotLabel(t, s.name_key)
    return usual
      ? meal
      : t("settings_page.taste.rules.sentence.own_meal", { meal })
  })
  const phrase =
    keys.join() === "snack"
      ? t("settings_page.taste.rules.sentence.snack")
      : t(
          `settings_page.taste.rules.sentence.${usual ? "meals" : "own_meals"}`,
          {
            meals: joined(names, language, isWholeMeal(rule.food)),
          }
        )
  return meals[0]!.active
    ? phrase
    : `${phrase} ${t("settings_page.taste.rules.sentence.not_in_use")}`
}

function daysText(rule: FoodRule, { t, language }: Lang): string {
  const never = rule.rule === "never"
  const days = rule.weekdays
  const each = never || isWholeMeal(rule.food)
  if (days.length === 0 && !each)
    return t("settings_page.taste.rules.sentence.weekly")
  if (days.length === 0 || days.length === WEEKDAYS.length)
    return never ? "" : t("settings_page.taste.rules.sentence.daily")
  if (days.join() === WORK_WEEK)
    return t("settings_page.taste.rules.sentence.work_week")
  // "Pizza at weekends" could be met by one of the two days: a want of a food
  // names both, as each needs it.
  if (days.join() === WEEKEND && each)
    return t("settings_page.taste.rules.sentence.weekend")
  return t("settings_page.taste.rules.sentence.on", {
    days: joined(
      spans(days).map((span) => {
        const [from, to] = [span[0]!, span.at(-1)!].map((d) =>
          t(`settings_page.taste.rules.sentence.day.${d}`)
        )
        return span.length === 1
          ? from
          : t("settings_page.taste.rules.sentence.span", { from, to })
      }),
      language,
      true
    ),
  })
}

/** The days in week order; three or more in a row are one span. */
function spans(days: Weekday[]): Weekday[][] {
  const out: Weekday[][] = []
  let run: Weekday[] = []
  for (const day of [...WEEKDAYS, null]) {
    if (day && days.includes(day)) {
      run.push(day)
      continue
    }
    out.push(...(run.length > 2 ? [run] : run.map((d) => [d])))
    run = []
  }
  return out
}

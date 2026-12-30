import { describe, expect, it } from "vitest"

import type { FoodRule, Weekday } from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import i18n from "@/lib/i18n"

import { foodClassOf, foodRuleSentence } from "./food-rule-text"

const slot = (
  id: number,
  name: string,
  kind: TimeSlot["kind"] = "meal",
  active = true
): TimeSlot => ({
  id,
  name_key: `slot.${name}`,
  icon: "Moon",
  sort_order: id,
  active,
  kind,
})
const [BREAKFAST, LUNCH, DINNER, SNACK, BRUNCH, SUPPER] = [1, 2, 3, 4, 5, 6]
const usual = [
  slot(BREAKFAST, "breakfast", "light"),
  slot(LUNCH, "lunch"),
  slot(DINNER, "dinner"),
  slot(SNACK, "snack", "light"),
]
const own = [
  slot(BRUNCH, "brunch"),
  slot(DINNER, "dinner"),
  slot(SUPPER, "supper", "meal", false),
]

const say = (lang: "en" | "de", rule: FoodRule, slots: TimeSlot[]) =>
  foodRuleSentence(rule, slots, { t: i18n.getFixedT(lang), language: lang })

type Case = [
  rule: FoodRule["rule"],
  food: string,
  days: string,
  slotId: number | null,
  en: string,
  de: string,
]

const CASES: Case[] = [
  // A never without days or a meal: every day, every meal.
  ["never", "fish", "", null, "Never fish", "Nie Fisch"],
  ["never", "fish", "fri", null, "Never fish on Fridays", "Freitags nie Fisch"],
  [
    "never",
    "Koriander",
    "",
    DINNER,
    "Never Koriander for dinner",
    "Nie Koriander zum Abendessen",
  ],
  [
    "never",
    "meat",
    "mon tue wed thu fri",
    LUNCH,
    "Never meat for lunch from Monday to Friday",
    "Montags bis freitags nie Fleisch zum Mittagessen",
  ],
  [
    "never",
    "meat",
    "sat sun",
    null,
    "Never meat at weekends",
    "Am Wochenende nie Fleisch",
  ],
  ["never", "nuts", "", SNACK, "Never nuts as a snack", "Nie nuts als Snack"],
  [
    "never",
    "fish",
    "mon tue wed thu fri sat sun",
    null,
    "Never fish",
    "Nie Fisch",
  ],
  // A want without a meal: lunch or dinner; without days: once a week.
  [
    "want",
    "Pizza",
    "",
    null,
    "Pizza for lunch or dinner once a week",
    "Einmal pro Woche Pizza zum Mittagessen oder Abendessen",
  ],
  [
    "want",
    "pizza",
    "",
    DINNER,
    "Pizza for dinner once a week",
    "Einmal pro Woche pizza zum Abendessen",
  ],
  [
    "want",
    "fish",
    "fri",
    null,
    "Fish for lunch or dinner on Fridays",
    "Freitags Fisch zum Mittagessen oder Abendessen",
  ],
  // One of the two days would not do: both are named.
  [
    "want",
    "fish",
    "sat sun",
    DINNER,
    "Fish for dinner on Saturdays and Sundays",
    "Samstags und sonntags Fisch zum Abendessen",
  ],
  [
    "want",
    "Porridge",
    "mon wed thu fri sat",
    BREAKFAST,
    "Porridge for breakfast on Mondays and Wednesdays to Saturdays",
    "Montags und mittwochs bis samstags Porridge zum Frühstück",
  ],
  [
    "want",
    "fish",
    "mon tue wed thu fri sat sun",
    DINNER,
    "Fish for dinner every day",
    "Jeden Tag Fisch zum Abendessen",
  ],
  // Vegetarian and vegan hold for each meal the rule means.
  [
    "want",
    "vegetarian",
    "mon",
    null,
    "Vegetarian for lunch and dinner on Mondays",
    "Montags vegetarisch zum Mittagessen und Abendessen",
  ],
  [
    "want",
    "vegetarian",
    "",
    DINNER,
    "Vegetarian for dinner every day",
    "Jeden Tag vegetarisch zum Abendessen",
  ],
  [
    "want",
    "vegan",
    "sat sun",
    null,
    "Vegan for lunch and dinner at weekends",
    "Am Wochenende vegan zum Mittagessen und Abendessen",
  ],
]

describe("foodRuleSentence", () => {
  it.each(CASES)("%s %s (%s, %s)", (rule, food, days, slotId, en, de) => {
    const weekdays = days.split(" ").filter(Boolean) as Weekday[]
    const r = { rule, food, weekdays, slot_id: slotId }
    expect(say("en", r, usual)).toBe(en)
    expect(say("de", r, usual)).toBe(de)
  })

  it("uses the household's own meals and says when one is not in use", () => {
    const pizza = { rule: "want", food: "Pizza", weekdays: [] } as const
    const any = { ...pizza, weekdays: [], slot_id: null }
    expect(say("en", any, own)).toBe("Pizza for Brunch or Dinner once a week")
    expect(say("de", any, own)).toBe(
      "Einmal pro Woche Pizza bei „Brunch“ oder „Abendessen“"
    )
    const supper = { ...pizza, weekdays: [], slot_id: SUPPER }
    expect(say("en", supper, own)).toBe(
      "Pizza for Supper (not in use) once a week"
    )
    expect(say("de", supper, own)).toBe(
      "Einmal pro Woche Pizza bei „Supper“ (nicht in Gebrauch)"
    )
  })
})

describe("foodClassOf", () => {
  it.each([
    ["Fisch", "fish"],
    [" meat ", "meat"],
    ["Vegetarisch", "vegetarian"],
    ["veganes", "vegan"],
    ["Fischstäbchen", undefined],
    ["vegane Bowl", undefined],
  ])("%s is %s", (word, want) => expect(foodClassOf(word)).toBe(want))
})

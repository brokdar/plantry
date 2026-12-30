import { apiFetch } from "./client"

export const WEEKDAYS = [
  "mon",
  "tue",
  "wed",
  "thu",
  "fri",
  "sat",
  "sun",
] as const
export type Weekday = (typeof WEEKDAYS)[number]

/** What a rule may name in place of a dish or an ingredient. */
export const FOOD_CLASSES = ["meat", "fish", "vegetarian", "vegan"] as const
export type FoodClass = (typeof FOOD_CLASSES)[number]

/** One standing food rule of the household. */
export interface FoodRule {
  /** Every day when empty; a want of a food is then met once a week. */
  weekdays: Weekday[]
  /** Null for every meal, for a want the lunches and dinners. */
  slot_id: number | null
  rule: "never" | "want"
  /** A `FoodClass`, else the words of a dish or an ingredient. */
  food: string
}

export interface StoredFoodRule extends FoodRule {
  /** The recipes a never keeps off its meals, sides too, or the dishes that
   *  meet a want. */
  dishes: number
}

interface FoodRulesResponse {
  items: StoredFoodRule[]
}

export function listFoodRules(): Promise<FoodRulesResponse> {
  return apiFetch("/food-rules")
}

/** A rule the household's notes state, in the words of the notes. */
export interface SuggestedFoodRule extends StoredFoodRule {
  quote: string
  /** A never of an allergen group at every meal of every day: there may be an allergy behind it. */
  allergen: boolean
}

interface FoodRuleSuggestions {
  items: SuggestedFoodRule[]
  /** One was left out because the notes speak of an allergy. */
  allergy: boolean
}

/** Reads the stored notes to the assistant for rules. It saves none. */
export function suggestFoodRules(): Promise<FoodRuleSuggestions> {
  return apiFetch("/food-rules/suggest", { method: "POST" })
}

/** A lasting wish the chat may keep as a rule (offer_food_rule); it is not saved. */
export interface FoodRuleOffer {
  kind: "food_rule"
  want: boolean
  food: string
  weekdays: Weekday[]
  slot_id: number | null
  /** As for a suggested rule. */
  allergen: boolean
}

/** Saves the whole list in its order, or refuses it and changes nothing. */
export function putFoodRules(rules: FoodRule[]): Promise<FoodRulesResponse> {
  return apiFetch("/food-rules", {
    method: "PUT",
    body: JSON.stringify({ items: rules }),
  })
}

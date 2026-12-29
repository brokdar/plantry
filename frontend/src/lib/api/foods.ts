import { todayISO } from "@/lib/dates"
import type { AllergenWords } from "@/lib/domain/allergens"

import { apiFetch } from "./client"
import type { LookupCandidate } from "./lookup"
import type { Quantity, ShopSection } from "./shopping"

export type FoodKind = "leaf" | "composed"
export type FoodSource = "manual" | "off" | "fdc"
export type FoodRole =
  | "main"
  | "side_starch"
  | "side_veg"
  | "side_protein"
  | "sauce"
  | "drink"
  | "dessert"
  | "standalone"

export const EXTENDED_NUTRIENT_KEYS = [
  "saturated_fat_100g",
  "trans_fat_100g",
  "cholesterol_100g",
  "sugar_100g",
  "potassium_100g",
  "calcium_100g",
  "iron_100g",
  "magnesium_100g",
  "phosphorus_100g",
  "zinc_100g",
  "vitamin_a_100g",
  "vitamin_c_100g",
  "vitamin_d_100g",
  "vitamin_b12_100g",
  "vitamin_b6_100g",
  "folate_100g",
] as const

export type ExtendedNutrientKey = (typeof EXTENDED_NUTRIENT_KEYS)[number]

/** A leaf's stored names. `source` is the original name in the database it
 *  came from ("Onions, raw"), read-only once the leaf exists. */
export interface FoodNames {
  de?: string
  en?: string
  source?: string
}

export interface FoodPortion {
  food_id: number
  unit: string
  grams: number
}

export interface FoodChild {
  id: number
  parent_id: number
  child_id: number
  child_name: string
  child_kind: FoodKind
  amount: number
  unit: string
  grams: number
  grams_source?: string
  sort_order: number
  /** A to-taste seasoning line: amount is nominal, shown "to taste". */
  to_taste?: boolean
}

export interface FoodInstruction {
  id: number
  food_id: number
  step_number: number
  text: string
}

/** Diet classes in order: a recipe's class is the max of its children. */
export type DietClass = "vegan" | "vegetarian" | "pescetarian" | "omnivore"

/** The effective class: `unknown` when the classifier (or a child) can't
 *  tell (D28). */
export type EffectiveDietClass = DietClass | "unknown"

/** `user` = override, `auto` = classifier (leaf), `derived` = children. */
export type DietClassSource = "auto" | "user" | "derived"

/** One allergen group a food holds, or by the user's word doesn't. A
 *  recipe has one per group and ingredient that brings it. */
export interface FoodAllergen {
  code: string
  holds: boolean
  source: "user" | "detected"
  food_id?: number
  ingredient?: string
}

interface FoodBase {
  id: number
  name: string
  source_url?: string | null
  description?: string | null
  image_path: string | null
  favorite: boolean
  /** Hidden from planning and lists (LIB-4); readable by id. */
  archived: boolean
  /** On trial: placed at most once per window until cooked (NEW-1). */
  trial?: boolean
  /** The "To try" badge: on trial and not opened yet (NEW-3). */
  to_try?: boolean
  diet_class: EffectiveDietClass
  diet_class_source: DietClassSource
  /** Effective "needs no cooking" flag; `user` = override, else derived. */
  no_cook: boolean
  no_cook_source: "user" | "derived"
  /** What it holds as far as Plantry knows; a missing group is not "free of". */
  allergens?: FoodAllergen[]
  created_at: string
  updated_at: string
}

/** A night-before step a recipe's steps need (derived); hours when a step
 *  states a same-day lead time. */
export interface PrepAhead {
  kind: "soak" | "marinate" | "thaw"
  hours?: number
}

export interface LeafFood extends FoodBase {
  kind: "leaf"
  /** `name` is the one in the user's language when known. */
  names?: FoodNames
  /** Grams of one serving when the planner adds the food; null = typical. */
  serving_g?: number | null
  source?: FoodSource | null
  barcode?: string | null
  off_id?: string | null
  fdc_id?: string | null
  kcal_100g?: number | null
  protein_100g?: number | null
  fat_100g?: number | null
  carbs_100g?: number | null
  fiber_100g?: number | null
  sodium_100g?: number | null
  saturated_fat_100g?: number | null
  trans_fat_100g?: number | null
  cholesterol_100g?: number | null
  sugar_100g?: number | null
  potassium_100g?: number | null
  calcium_100g?: number | null
  iron_100g?: number | null
  magnesium_100g?: number | null
  phosphorus_100g?: number | null
  zinc_100g?: number | null
  vitamin_a_100g?: number | null
  vitamin_c_100g?: number | null
  vitamin_d_100g?: number | null
  vitamin_b12_100g?: number | null
  vitamin_b6_100g?: number | null
  folate_100g?: number | null
  portions?: FoodPortion[]
  /** Effective store section: the user override, else the classifier (D18). */
  shop_section: ShopSection
  shop_section_source: "auto" | "user"
  /** Effective role: the user's override, else derived from the store
   *  section; absent when none. */
  role?: FoodRole | null
  role_source?: "user" | "derived" | null
  /** The user's own word per allergen group: contains it or doesn't. */
  allergen_words?: AllergenWords
  /** The allergen groups the names show, whatever the user said. */
  allergens_in_name?: string[]
  /** Number of recipes using this ingredient. */
  used_in_count: number
}

/** Per-portion nutrition summary of a recipe. */
export interface PerPortionSummary {
  kcal: number
  protein: number
  complete: boolean
}

export interface ComposedFood extends FoodBase {
  kind: "composed"
  role?: FoodRole | null
  variant_group_id?: number | null
  reference_portions?: number | null
  prep_minutes?: number | null
  cook_minutes?: number | null
  prep_ahead?: PrepAhead
  notes?: string | null
  /** 1–7 days; null falls back to `plan.default_keep_days` (D15). */
  keep_days?: number | null
  freezable?: boolean | null
  children?: FoodChild[]
  instructions?: FoodInstruction[]
  tags?: string[]
  /** Derived eating history relative to `today` (D16). */
  last_eaten: string | null
  times_cooked: number
  per_portion: PerPortionSummary
}

export type Food = LeafFood | ComposedFood

export interface FoodListResponse {
  items: Food[]
  total: number
}

export interface FoodChildInput {
  child_id: number
  amount: number
  unit: string
  grams: number
  sort_order: number
  to_taste?: boolean
}

export interface FoodInstructionInput {
  step_number: number
  text: string
}

export interface LeafFoodInput {
  kind: "leaf"
  name: string
  /** On update a missing name is kept and an empty one removed. */
  names?: FoodNames
  /** Shared. On update, omitting these keeps the stored value. */
  source_url?: string | null
  description?: string | null
  /** Create only: downloaded into the image store after the food is created. */
  image_url?: string
  source?: string
  barcode?: string | null
  off_id?: string | null
  fdc_id?: string | null
  kcal_100g?: number | null
  protein_100g?: number | null
  fat_100g?: number | null
  carbs_100g?: number | null
  fiber_100g?: number | null
  sodium_100g?: number | null
  saturated_fat_100g?: number | null
  trans_fat_100g?: number | null
  cholesterol_100g?: number | null
  sugar_100g?: number | null
  potassium_100g?: number | null
  calcium_100g?: number | null
  iron_100g?: number | null
  magnesium_100g?: number | null
  phosphorus_100g?: number | null
  zinc_100g?: number | null
  vitamin_a_100g?: number | null
  vitamin_c_100g?: number | null
  vitamin_d_100g?: number | null
  vitamin_b12_100g?: number | null
  vitamin_b6_100g?: number | null
  folate_100g?: number | null
}

export interface ComposedFoodInput {
  kind: "composed"
  name: string
  /** Shared. On update, omitting these keeps the stored value. */
  source_url?: string | null
  description?: string | null
  /** Create only: downloaded into the image store after the food is created. */
  image_url?: string
  role?: FoodRole
  reference_portions?: number
  prep_minutes?: number | null
  cook_minutes?: number | null
  notes?: string | null
  keep_days?: number | null
  freezable?: boolean | null
  children?: FoodChildInput[]
  instructions?: FoodInstructionInput[]
  tags?: string[]
}

export type FoodInput = LeafFoodInput | ComposedFoodInput

/** Leaf payload for an external (FDC/OFF) lookup candidate. Missing per-100 g
 *  values stay null — never 0 — so nutrition completeness can flag them. */
export function leafInputFromCandidate(c: LookupCandidate): LeafFoodInput {
  return {
    kind: "leaf",
    name: c.name,
    names: c.names,
    source: c.source,
    barcode: c.barcode,
    off_id: c.source === "off" ? c.barcode : null,
    fdc_id: c.fdc_id != null ? String(c.fdc_id) : null,
    kcal_100g: c.kcal_100g,
    protein_100g: c.protein_100g,
    fat_100g: c.fat_100g,
    carbs_100g: c.carbs_100g,
    fiber_100g: c.fiber_100g,
    sodium_100g: c.sodium_100g,
    saturated_fat_100g: c.saturated_fat_100g ?? null,
    trans_fat_100g: c.trans_fat_100g ?? null,
    cholesterol_100g: c.cholesterol_100g ?? null,
    sugar_100g: c.sugar_100g ?? null,
    potassium_100g: c.potassium_100g ?? null,
    calcium_100g: c.calcium_100g ?? null,
    iron_100g: c.iron_100g ?? null,
    magnesium_100g: c.magnesium_100g ?? null,
    phosphorus_100g: c.phosphorus_100g ?? null,
    zinc_100g: c.zinc_100g ?? null,
    vitamin_a_100g: c.vitamin_a_100g ?? null,
    vitamin_c_100g: c.vitamin_c_100g ?? null,
    vitamin_d_100g: c.vitamin_d_100g ?? null,
    vitamin_b12_100g: c.vitamin_b12_100g ?? null,
    vitamin_b6_100g: c.vitamin_b6_100g ?? null,
    folate_100g: c.folate_100g ?? null,
  }
}

export interface FoodListParams {
  kind?: FoodKind
  search?: string
  role?: FoodRole
  tag?: string
  favorite?: 0 | 1
  /** 1: only the recipes hidden from planning. */
  archived?: 0 | 1
  /** Prep + cook minutes at most. */
  max_minutes?: number
  /** Only recipes not eaten within this many weeks. */
  not_eaten_weeks?: number
  created_within_days?: number
  /** At most this diet class (composed and leaf). */
  diet?: DietClass
  limit?: number
  offset?: number
  /** Recipes: `name`, `last_eaten` (never eaten first) or `created`. */
  sort?: string
  order?: string
}

/** GET /api/foods. History fields are relative to `today` (D25). */
export function listFoods(params?: FoodListParams): Promise<FoodListResponse> {
  const query = new URLSearchParams()
  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined) {
        query.set(key, String(value))
      }
    })
  }
  query.set("today", todayISO())
  return apiFetch(`/foods?${query}`)
}

export function getFood(id: number): Promise<Food> {
  return apiFetch(`/foods/${id}?today=${todayISO()}`)
}

/** Non-fatal problems hit while creating a food. */
export type FoodCreateWarning = "image_download_failed"

/** POST /api/foods. A duplicate leaf name rejects with 409
 *  `{ message_key: "error.food.duplicate_name", status: 409, existing_id }`. */
export function createFood(
  input: FoodInput
): Promise<Food & { warnings?: FoodCreateWarning[] }> {
  return apiFetch("/foods", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

/** Writes nutrition onto an existing leaf (Needs-your-check fix). The server
 *  keeps the leaf's name, role and any nutrient this payload leaves null. */
export function fixLeafNutrition(
  id: number,
  input: LeafFoodInput
): Promise<void> {
  return apiFetch(`/foods/${id}/fix-nutrition`, {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export function updateFood(id: number, input: FoodInput): Promise<Food> {
  return apiFetch(`/foods/${id}`, {
    method: "PUT",
    body: JSON.stringify(input),
  })
}

export function deleteFood(id: number): Promise<void> {
  return apiFetch(`/foods/${id}`, { method: "DELETE" })
}

export interface FoodNutrition {
  kcal: number
  protein: number
  fat: number
  carbs: number
  fiber: number
  sodium: number
}

/** A leaf whose kcal/protein/fat/carbs are missing, so the recipe total
 *  under-counts. */
export interface MissingNutritionLeaf {
  id: number
  name: string
}

/** GET /api/foods/:id/nutrition — per-portion macros for composed foods.
 *  `complete` is false when any leaf lacks core macros; `missing` lists them
 *  (`[]` when complete). */
export interface FoodNutritionDetail extends FoodNutrition {
  complete: boolean
  missing: MissingNutritionLeaf[]
  /** A leaf's density; absent when unknown (a volume then counts as water). */
  grams_per_ml?: number
}

export function getFoodNutrition(id: number): Promise<FoodNutritionDetail> {
  return apiFetch(`/foods/${id}/nutrition`)
}

export interface FoodMacrosEntry {
  food_id: number
  macros: FoodNutrition
}

/** GET /api/foods/macros?ids=1,2,3 — batch per-portion (composed) or per-100g
 *  (leaf) macros. Unknown ids are silently omitted. Returns `{ foods: [] }`
 *  when given no resolvable ids. Throws on empty/missing `ids` (400). */
export function listFoodMacros(
  ids: readonly number[]
): Promise<{ foods: FoodMacrosEntry[] }> {
  return apiFetch(`/foods/macros?ids=${ids.join(",")}`)
}

export function setFoodFavorite(id: number, favorite: boolean): Promise<Food> {
  return apiFetch(`/foods/${id}/favorite`, {
    method: "POST",
    body: JSON.stringify({ favorite }),
  })
}

/** POST /api/foods/{id}/archive: hides a recipe from planning and lists. */
export function archiveFood(id: number): Promise<Food> {
  return apiFetch(`/foods/${id}/archive`, { method: "POST" })
}

/** POST /api/foods/{id}/restore: back into planning and lists. */
export function restoreFood(id: number): Promise<Food> {
  return apiFetch(`/foods/${id}/restore`, { method: "POST" })
}

export interface VariantListResponse {
  items: Food[]
}

export function createVariant(id: number): Promise<Food> {
  return apiFetch(`/foods/${id}/variant`, { method: "POST" })
}

export function listVariants(id: number): Promise<VariantListResponse> {
  return apiFetch(`/foods/${id}/variants`)
}

// ── Scaling and store section ─────────────────────────────────────────

export interface ScaledIngredient {
  child_id: number
  name: string
  kind: FoodKind
  /** Exact scaled amount in the child's own unit. */
  amount: number
  unit: string
  grams: number
  /** Display-rounded (D26). */
  display: Quantity
  /** Count units only: what to buy (ceil). */
  buy: Quantity | null
  diet_class: EffectiveDietClass
  /** Shown "to taste"; amount and display are nominal. */
  to_taste?: boolean
}

export interface ScaledRecipe {
  food_id: number
  portions: number
  reference_portions: number
  factor: number
  ingredients: ScaledIngredient[]
}

/** GET /api/foods/{id}/scaled?portions= — 0 < portions ≤ 100. */
export function getScaled(id: number, portions: number): Promise<ScaledRecipe> {
  return apiFetch(`/foods/${id}/scaled?portions=${portions}`)
}

/** PUT /api/foods/{id}/shop-section — `null` reverts to the classifier. */
export function setShopSection(
  id: number,
  section: ShopSection | null
): Promise<LeafFood> {
  return apiFetch(`/foods/${id}/shop-section`, {
    method: "PUT",
    body: JSON.stringify({ section }),
  })
}

/** PUT /api/foods/{id}/diet-class — `null` drops the override (D28). */
export function setDietClass(
  id: number,
  dietClass: DietClass | null
): Promise<Food> {
  return apiFetch(`/foods/${id}/diet-class`, {
    method: "PUT",
    body: JSON.stringify({ class: dietClass }),
  })
}

/** PUT /api/foods/{id}/no-cook — `value: null` drops the override. The call
 *  carries the food's whole state: no `servingG` clears the serving size
 *  (leaf foods only). */
export function setNoCook(
  id: number,
  value: boolean | null,
  servingG: number | null = null
): Promise<Food> {
  return apiFetch(`/foods/${id}/no-cook`, {
    method: "PUT",
    body: JSON.stringify({ value, serving_g: servingG }),
  })
}

/** PUT /api/foods/{id}/allergens: the user's word on what an ingredient
 *  contains. `null` takes a word back; a group left out keeps its word. */
export function setAllergens(
  id: number,
  words: Record<string, boolean | null>
): Promise<Food> {
  return apiFetch(`/foods/${id}/allergens`, {
    method: "PUT",
    body: JSON.stringify({ allergens: words }),
  })
}

/** An ingredient for which only the label can tell whether it contains the
 *  allergens listed: Plantry doesn't know. Those of the household only. */
export interface LabelCheck {
  food_id: number
  name: string
  allergens: string[]
  recipes: { id: number; name: string }[]
}

/** GET /api/foods/label-checks: the ingredients of every recipe that is not
 *  archived, most used first, or those of one recipe. */
export function listLabelChecks(
  recipe?: number
): Promise<{ items: LabelCheck[] }> {
  return apiFetch(`/foods/label-checks${recipe ? `?recipe=${recipe}` : ""}`)
}

// ── Portions ──────────────────────────────────────────────────────────

export function listPortions(
  foodId: number
): Promise<{ items: FoodPortion[] }> {
  return apiFetch(`/foods/${foodId}/portions`)
}

export function upsertPortion(
  foodId: number,
  data: { unit: string; grams: number }
): Promise<FoodPortion> {
  return apiFetch(`/foods/${foodId}/portions`, {
    method: "POST",
    body: JSON.stringify(data),
  })
}

export function deletePortion(foodId: number, unit: string): Promise<void> {
  return apiFetch(`/foods/${foodId}/portions/${encodeURIComponent(unit)}`, {
    method: "DELETE",
  })
}

export interface SyncPortionsResponse {
  added: number
  portions: FoodPortion[]
}

export function syncPortions(id: number): Promise<SyncPortionsResponse> {
  return apiFetch(`/foods/${id}/sync-portions`, { method: "POST" })
}

export function refetchFood(id: number, lang?: string): Promise<Food> {
  const qs = lang ? `?lang=${encodeURIComponent(lang)}` : ""
  return apiFetch(`/foods/${id}/refetch${qs}`, { method: "POST" })
}

// ── Recipe attributes (spec §3, ATTR) ──

export type AttributeField =
  | "cuisine"
  | "kind"
  | "heroes"
  | "texture"
  | "temperature"
  | "saucy"
  | "richness"
  | "colour"
  | "taste"
  | "technique"
  | "format"

/** rule: derived from the ingredients; auto: the assistant; user: set by the
 *  user (always wins). */
export type AttributeSource = "rule" | "auto" | "user"

export interface Taste {
  salt: number
  acid: number
  sweet: number
  bitter: number
  umami: number
  heat: number
}

/** A missing key is unknown. */
export interface AttributeValues {
  cuisine?: string
  kind?: string
  heroes?: string[]
  texture?: string
  temperature?: string
  saucy?: boolean
  richness?: number
  colour?: string
  taste?: Taste
  technique?: string
  format?: string
}

/** The revert token of a food change (POST /api/food-events/revert). */
export interface FoodEventUndo {
  first_event_id: number
  last_event_id: number
  /** The rows the change wrote: Revert leaves other events of the range alone. */
  subjects?: { kind: string; subject_id: number }[]
}

export interface FoodAttributes {
  food_id: number
  /** The stored record's schema version, 0 when nothing is stored. */
  version: number
  attributes: AttributeValues
  sources: Partial<Record<AttributeField, AttributeSource>>
  /** Only after a PUT that changed something. */
  undo?: FoodEventUndo
}

/** A user edit: each value becomes the user's, null resets the field to its
 *  automatic value. */
export type AttributePatch = {
  [K in AttributeField]?: AttributeValues[K] | null
}

/** GET /api/foods/{id}/attributes */
export function getFoodAttributes(id: number): Promise<FoodAttributes> {
  return apiFetch(`/foods/${id}/attributes`)
}

/** PUT /api/foods/{id}/attributes */
export function setFoodAttributes(
  id: number,
  patch: AttributePatch
): Promise<FoodAttributes> {
  return apiFetch(`/foods/${id}/attributes`, {
    method: "PUT",
    body: JSON.stringify(patch),
  })
}

/** POST /api/foods/{id}/trial-seen: opening a recipe clears its To try badge. */
export function markTrialSeen(id: number): Promise<void> {
  return apiFetch(`/foods/${id}/trial-seen`, { method: "POST" })
}

export type NotForMeReason =
  | "taste"
  | "ingredients"
  | "too_long"
  | "looks_wrong"

/** POST /api/foods/{id}/not-for-me {reason}: hides the recipe from planning
 *  and teaches the taste model; the token undoes it. */
export function notForMe(
  id: number,
  reason: NotForMeReason
): Promise<{ undo: FoodEventUndo }> {
  return apiFetch(`/foods/${id}/not-for-me`, {
    method: "POST",
    body: JSON.stringify({ reason }),
  })
}

/** POST /api/food-events/revert — undoes a food change; 409
 *  `error.plan.change_stale` once a later change touched the row. */
export function revertFoodChange(undo: FoodEventUndo): Promise<unknown> {
  return apiFetch(`/food-events/revert`, {
    method: "POST",
    body: JSON.stringify(undo),
  })
}

export interface NeedsCheckLine {
  leaf_id: number
  leaf_name: string
  amount: number
  unit: string
}

export interface NeedsCheckRecipe {
  id: number
  name: string
  /** Problem lines of this recipe (on the recipes list only). */
  lines?: NeedsCheckLine[]
}

export interface NeedsCheckLeaf {
  id: number
  name: string
  recipes: NeedsCheckRecipe[]
}

/** Legacy "Needs your check": leaves without nutrition that recipes use and
 *  the recipes with such a line. `count` is the number of recipes. */
export interface NeedsCheck {
  count: number
  leaves: NeedsCheckLeaf[]
  recipes: NeedsCheckRecipe[]
}

export function getNeedsCheck(): Promise<NeedsCheck> {
  return apiFetch("/foods/needs-check")
}

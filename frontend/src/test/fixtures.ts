import type { AlsoChanged, Undo } from "@/lib/api/meal"
import type {
  Change,
  ChangeCell,
  ChangeCellState,
  ConversationDetail,
} from "@/lib/domain/assistantEvents"
import type { AvailabilityDefault } from "@/lib/api/availability"
import type { ComposedFood, LeafFood, ScaledRecipe } from "@/lib/api/foods"
import type { PlanRun, PlanRunStatus, RunStage } from "@/lib/api/generation"
import type {
  DiscoveryRun,
  DiscoveryRunStatus,
  Suggestion,
} from "@/lib/api/discovery"
import type { Insights } from "@/lib/api/insights"
import type { Kitchen } from "@/lib/api/kitchen"
import type { LookupCandidate, LookupResponse } from "@/lib/api/lookup"
import type { EditIssues, Plan, PlanCell, ReplanPreview } from "@/lib/api/plan"
import type { PriceInfo } from "@/lib/api/prices"
import type { RunDetail, RunsPage } from "@/lib/api/runs"
import type { Plate, PlateComponent, RemovedResponse } from "@/lib/api/plates"
import type { Preset } from "@/lib/api/presets"
import type { Session } from "@/lib/api/sessions"
import type { ShoppingList } from "@/lib/api/shopping"
import type { Today, TodayVerdictKind } from "@/lib/api/today"
import type { Profile } from "@/lib/api/profile"
import type { SettingItem, SettingsList, SystemInfo } from "@/lib/api/settings"
import type { TimeSlot } from "@/lib/api/slots"

export const mockChickenBreast: LeafFood = {
  id: 1,
  kind: "leaf",
  name: "Chicken breast",
  source: "manual",
  barcode: null,
  off_id: null,
  fdc_id: null,
  image_path: null,
  favorite: false,
  archived: false,
  diet_class: "omnivore",
  diet_class_source: "auto",
  no_cook: false,
  no_cook_source: "derived",
  shop_section: "meat_fish",
  shop_section_source: "auto",
  used_in_count: 1,
  kcal_100g: 165,
  protein_100g: 31,
  fat_100g: 3.6,
  carbs_100g: 0,
  fiber_100g: 0,
  sodium_100g: 0,
  created_at: "2024-01-01T00:00:00Z",
  updated_at: "2024-01-01T00:00:00Z",
}

export const mockBrownRice: LeafFood = {
  id: 2,
  kind: "leaf",
  name: "Brown rice",
  source: "manual",
  barcode: null,
  off_id: null,
  fdc_id: null,
  image_path: null,
  favorite: false,
  archived: false,
  diet_class: "vegan",
  diet_class_source: "auto",
  no_cook: false,
  no_cook_source: "derived",
  shop_section: "dry_goods",
  shop_section_source: "auto",
  used_in_count: 0,
  kcal_100g: 112,
  protein_100g: 2.3,
  fat_100g: 0.8,
  carbs_100g: 24,
  fiber_100g: 1.8,
  sodium_100g: 1,
  created_at: "2024-01-02T00:00:00Z",
  updated_at: "2024-01-02T00:00:00Z",
}

export const mockChickenCurry: ComposedFood = {
  id: 3,
  kind: "composed",
  name: "Chicken Curry",
  role: "main",
  variant_group_id: null,
  reference_portions: 2,
  prep_minutes: 10,
  cook_minutes: 30,
  image_path: null,
  notes: null,
  favorite: false,
  archived: false,
  diet_class: "omnivore",
  diet_class_source: "derived",
  no_cook: false,
  no_cook_source: "derived",
  last_eaten: null,
  times_cooked: 0,
  per_portion: { kcal: 0, protein: 0, complete: true },
  children: [
    {
      id: 1,
      parent_id: 3,
      child_id: 1,
      child_name: "Chicken breast",
      child_kind: "leaf",
      amount: 300,
      unit: "g",
      grams: 300,
      sort_order: 0,
    },
  ],
  instructions: [
    { id: 1, food_id: 3, step_number: 1, text: "Cook chicken" },
    { id: 2, food_id: 3, step_number: 2, text: "Add curry paste" },
  ],
  tags: ["spicy", "thai"],
  created_at: "2024-01-01T00:00:00Z",
  updated_at: "2024-01-01T00:00:00Z",
}

export const mockTofuBowl: ComposedFood = {
  id: 4,
  kind: "composed",
  name: "Tofu Bowl",
  role: "standalone",
  variant_group_id: null,
  reference_portions: 1,
  prep_minutes: 5,
  cook_minutes: 15,
  image_path: null,
  notes: null,
  favorite: false,
  archived: false,
  diet_class: "vegan",
  diet_class_source: "derived",
  no_cook: false,
  no_cook_source: "derived",
  last_eaten: null,
  times_cooked: 0,
  per_portion: { kcal: 0, protein: 0, complete: true },
  children: [],
  instructions: [],
  tags: ["vegan"],
  created_at: "2024-01-02T00:00:00Z",
  updated_at: "2024-01-02T00:00:00Z",
}

export const mockTofuCurryVariant: ComposedFood = {
  id: 11,
  kind: "composed",
  name: "Tofu Curry",
  role: "main",
  variant_group_id: 1,
  reference_portions: 2,
  prep_minutes: 10,
  cook_minutes: 25,
  image_path: null,
  notes: null,
  favorite: false,
  archived: false,
  diet_class: "vegan",
  diet_class_source: "derived",
  no_cook: false,
  no_cook_source: "derived",
  last_eaten: null,
  times_cooked: 0,
  per_portion: { kcal: 0, protein: 0, complete: true },
  children: [],
  instructions: [],
  tags: ["vegan"],
  created_at: "2024-01-03T00:00:00Z",
  updated_at: "2024-01-03T00:00:00Z",
}

export const mockLookupCandidate: LookupCandidate = {
  name: "Chicken Breast, Raw",
  source: "fdc",
  barcode: null,
  fdc_id: 171077,
  image_url: null,
  existing_id: null,
  kcal_100g: 120,
  protein_100g: 22.5,
  fat_100g: 2.6,
  carbs_100g: 0,
  fiber_100g: 0,
  sodium_100g: 0.074,
  portions: [],
}

export const mockLookupResponse: LookupResponse = {
  results: [mockLookupCandidate],
  recommended_index: 0,
}

/** A composed plate component with sensible defaults. */
export function mockPlateComponent(
  overrides: Partial<PlateComponent> = {}
): PlateComponent {
  return {
    id: 1,
    plate_id: 1,
    food_id: 3,
    food_name: "Chicken Curry",
    kind: "composed",
    role: "main",
    portions: 1,
    cook_session_id: 1,
    sort_order: 0,
    ...overrides,
  }
}

/** An empty plate with sensible defaults. */
export function mockPlate(overrides: Partial<Plate> = {}): Plate {
  return {
    id: 1,
    date: "2026-04-26",
    slot_id: 1,
    eaters: 1,
    note: null,
    components: [],
    feedback: null,
    state: "confirmed",
    ai_run_id: null,
    created_at: "2026-04-26T10:00:00Z",
    updated_at: "2026-04-26T10:00:00Z",
    ...overrides,
  }
}

// Availability: three active slots (1 breakfast, 2 lunch, 3 dinner).
// Weekday 0 = Monday … 6 = Sunday.
export const mockAvailabilityDefaults: AvailabilityDefault[] = [
  0, 1, 2, 3, 4, 5, 6,
].flatMap((weekday) =>
  [1, 2, 3].map((slot_id) => {
    if (slot_id === 1)
      return { weekday, slot_id, mode: "routine" as const, preset_id: 7 }
    if (slot_id === 2 && weekday < 5)
      return { weekday, slot_id, mode: "none" as const, preset_id: null }
    return { weekday, slot_id, mode: "plan" as const, preset_id: null }
  })
)

/** Props-shaped data for AvailabilityGrid tests. */
export const mockAvailabilityColumns = [
  { key: "0", label: "Monday" },
  { key: "1", label: "Tuesday" },
  { key: "2", label: "Wednesday" },
  { key: "3", label: "Thursday" },
  { key: "4", label: "Friday" },
  { key: "5", label: "Saturday" },
  { key: "6", label: "Sunday" },
]

export const mockAvailabilitySlots = [
  { id: 1, label: "Breakfast" },
  { id: 2, label: "Lunch" },
  { id: 3, label: "Dinner" },
]

export const mockAvailabilityPresets = [
  { id: 7, name: "Overnight oats" },
  { id: 8, name: "Bread and soup" },
]

// The same two routines in full, as `GET /api/presets` lists them.
export const mockRoutines: Preset[] = [
  {
    id: 7,
    name: "Overnight oats",
    tags: ["quick"],
    plates: [
      {
        id: 71,
        slot_id: 1,
        sort_order: 0,
        components: [
          { id: 711, food_id: 41, amount: 80, unit: "g", sort_order: 0 },
        ],
      },
    ],
    created_at: "2026-10-01T08:00:00Z",
    updated_at: "2026-10-01T08:00:00Z",
    last_used_at: null,
  },
  {
    id: 8,
    name: "Bread and soup",
    tags: [],
    plates: [
      {
        id: 81,
        slot_id: 3,
        sort_order: 0,
        components: [{ id: 811, food_id: 42, portions: 1, sort_order: 0 }],
      },
    ],
    created_at: "2026-10-02T08:00:00Z",
    updated_at: "2026-10-02T08:00:00Z",
    last_used_at: null,
  },
]

// Profile with the Phase 1 defaults and no nutrition goal.
export const mockProfile: Profile = {
  kcal_target: null,
  protein_pct: null,
  fat_pct: null,
  carbs_pct: null,
  dietary_restrictions: [],
  system_prompt: null,
  locale: "en",
  diet_type: "omnivore",
  meat_days_per_week_max: null,
  household_portions: 1,
  goal: "maintain",
  weight_kg: null,
  protein_g_per_kg: null,
  height_cm: null,
  birth_year: null,
  sex: null,
  activity_level: null,
  updated_at: "2026-01-01T00:00:00Z",
}

export const mockKitchen: Kitchen = {
  minutes_weekday: 30,
  minutes_weekend: 60,
  minutes_by_day: [],
  minutes_count: "preparation",
  cook_days: [0, 1, 2, 3, 4, 5, 6],
  skill: null,
  equipment: ["oven", "stovetop"],
  heat: null,
  basics: [],
}

export function mockSettingItem(
  key: string,
  value: string,
  source: SettingItem["source"] = "default",
  extra: Partial<SettingItem> = {}
): SettingItem {
  return { key, value, source, is_secret: false, env_also_set: false, ...extra }
}

/** Every editable settings key at its registry default (plan D4). */
export const mockSettingDefaults: Record<string, string> = {
  "ai.provider": "",
  "ai.model": "",
  "ai.api_key": "",
  "ai.rate_limit_per_min": "10",
  "ai.fake_script": "",
  "fdc.api_key": "",
  "plan.anchor": "next_shopping_day",
  "plan.shopping_day": "0",
  "setup.completed": "true",
  "plan.max_cook_occasions_per_day": "1",
  "plan.max_cook_days_per_week": "7",
  "plan.max_dish_meals_per_day": "3",
  "plan.batch_cooking": "true",
  "plan.default_keep_days": "3",
  "plan.freezing_enabled": "false",
  "plan.freezer_keep_days": "90",
  "plan.variety_weeks": "3",
  "chef.new_dishes_per_week": "1",
  "discovery.daily_enabled": "true",
  "discovery.cuisines": "[]",
  "ai.run_retention_days": "180",
  "ai.price_overrides": "{}",
  "chef.enabled": "false",
  "chef.monthly_cap": "5",
  "chef.batch_variation": "true",
  "chef.library_review_enabled": "false",
}

const SECRET_KEYS = new Set(["ai.api_key", "fdc.api_key"])

/** The settings list with every key at its default; `overrides` replace
 *  single items by key. */
export function mockSettingsList(
  overrides: Partial<SettingItem>[] = []
): SettingsList {
  const items = Object.entries(mockSettingDefaults).map(([key, value]) => {
    const base = mockSettingItem(key, value, "default", {
      is_secret: SECRET_KEYS.has(key),
    })
    const override = overrides.find((o) => o.key === key)
    return override ? { ...base, ...override } : base
  })
  return { items, cipher_available: true }
}

export const mockSystemInfo: SystemInfo = {
  port: 8080,
  db_path: "/data/plantry.db",
  log_level: "info",
  image_path: "/data/images",
  dev_mode: false,
  version: "1.2.3",
  build_commit: "abc1234",
  cipher_available: true,
}

export const mockTimeSlots: TimeSlot[] = [
  {
    id: 1,
    name_key: "slot.breakfast",
    icon: "Coffee",
    sort_order: 0,
    active: true,
    kind: "light",
    band_min_pct: 20,
    band_max_pct: 30,
    band_custom: false,
  },
  {
    id: 2,
    name_key: "slot.lunch",
    icon: "Sun",
    sort_order: 1,
    active: true,
    kind: "meal",
    band_min_pct: 30,
    band_max_pct: 40,
    band_custom: false,
  },
  {
    id: 3,
    name_key: "slot.dinner",
    icon: "Moon",
    sort_order: 2,
    active: true,
    kind: "meal",
    band_min_pct: 25,
    band_max_pct: 40,
    band_custom: false,
  },
]

// ── Phase 2 contract fixtures (§3) ───────────────────────────────────
// AC-1 "Sunday batch": household of 2, Chili (reference 4 portions: 400 g
// kidney beans, 2 pcs onion) cooked Sunday dinner as a batch of 3 meals,
// eaten again Monday lunch and Monday dinner. Window Sat 2026-10-31 to Fri
// 2026-11-06 (shopping day 5 = Saturday), slots 1–3 as mockTimeSlots.

export const mockChili: ComposedFood = {
  id: 42,
  kind: "composed",
  name: "Chili",
  role: "main",
  variant_group_id: null,
  reference_portions: 4,
  prep_minutes: 15,
  cook_minutes: 45,
  image_path: null,
  notes: null,
  keep_days: 3,
  freezable: true,
  favorite: false,
  archived: false,
  diet_class: "vegan",
  diet_class_source: "derived",
  no_cook: false,
  no_cook_source: "derived",
  children: [
    {
      id: 21,
      parent_id: 42,
      child_id: 50,
      child_name: "Kidney beans",
      child_kind: "leaf",
      amount: 400,
      unit: "g",
      grams: 400,
      sort_order: 0,
    },
    {
      id: 22,
      parent_id: 42,
      child_id: 51,
      child_name: "Onion",
      child_kind: "leaf",
      amount: 2,
      unit: "piece",
      grams: 240,
      grams_source: "portion",
      sort_order: 1,
    },
  ],
  instructions: [],
  tags: [],
  last_eaten: null,
  times_cooked: 0,
  per_portion: { kcal: 520, protein: 28, complete: true },
  created_at: "2026-10-01T00:00:00Z",
  updated_at: "2026-10-01T00:00:00Z",
}

/** The AC-1 batch: Sun dinner (fresh), Mon lunch and Mon dinner. */
export const mockSession: Session = {
  id: 7,
  food_id: 42,
  food_name: "Chili",
  freezable: true,
  cook_date: "2026-11-01",
  cook_slot_id: 3,
  routine: false,
  portions: 6,
  frozen_portions: 0,
  note: null,
  keep_days: 3,
  use_by: "2026-11-04",
  consumed: 6,
  frozen_consumed: 0,
  surplus: 0,
  spare_unfrozen: 0,
  links: [
    {
      plate_id: 1,
      component_id: 9,
      date: "2026-11-01",
      slot_id: 3,
      portions: 2,
      kind: "fresh",
      position: 1,
    },
    {
      plate_id: 2,
      component_id: 10,
      date: "2026-11-02",
      slot_id: 2,
      portions: 2,
      kind: "leftover",
      position: 2,
    },
    {
      plate_id: 3,
      component_id: 11,
      date: "2026-11-02",
      slot_id: 3,
      portions: 2,
      kind: "leftover",
      position: 3,
    },
  ],
  meals: 3,
  warnings: [],
  state: "confirmed",
  ai_run_id: null,
}

/** A batch that needs attention: cooked for 4 but eats 6, and a leftover
 *  sits before its cook cell after a move. */
export const mockSessionWithWarnings: Session = {
  ...mockSession,
  id: 8,
  portions: 4,
  surplus: 0,
  spare_unfrozen: 0,
  warnings: [
    { code: "deficit", plate_id: null },
    { code: "leftover_before_cook", plate_id: 2 },
  ],
}

function chiliPlate(id: number, date: string, slotId: number): Plate {
  return mockPlate({
    id,
    date,
    slot_id: slotId,
    eaters: 2,
    components: [
      mockPlateComponent({
        id: id + 8,
        plate_id: id,
        food_id: 42,
        food_name: "Chili",
        cook_session_id: 7,
        position: "main",
      }),
    ],
    created_at: "2026-10-30T10:00:00Z",
    updated_at: "2026-10-30T10:00:00Z",
  })
}

export const mockAc1Plates: Plate[] = [
  chiliPlate(1, "2026-11-01", 3),
  chiliPlate(2, "2026-11-02", 2),
  chiliPlate(3, "2026-11-02", 3),
]

const AC1_DATES = [
  "2026-10-31",
  "2026-11-01",
  "2026-11-02",
  "2026-11-03",
  "2026-11-04",
  "2026-11-05",
  "2026-11-06",
]

const ac1Cells: PlanCell[] = AC1_DATES.flatMap((date) =>
  [1, 2, 3].map((slot_id) => ({
    date,
    slot_id,
    mode: "plan" as const,
    source: "default" as const,
    preset_id: null,
    preset_name: null,
    note: null,
    plate:
      mockAc1Plates.find((p) => p.date === date && p.slot_id === slot_id) ??
      null,
  }))
)

/** GET /api/plan for the AC-1 window: 21 cells, one session of 3 meals, and
 *  Monday's per-eater kcal = 2 × Chili's per-portion kcal. */
export const mockPlan: Plan = {
  window: {
    start: "2026-10-31",
    end: "2026-11-06",
    today: "2026-10-31",
    is_current: true,
    prev_start: "2026-10-24",
    next_start: "2026-11-07",
    shopping_day: 5,
  },
  slots: mockTimeSlots.map(({ id, name_key, icon, sort_order, kind }) => ({
    id,
    name_key,
    icon,
    sort_order,
    kind,
  })),
  cells: ac1Cells,
  sessions: [mockSession],
  days: AC1_DATES.map((date) => {
    const portions = mockAc1Plates.filter((p) => p.date === date).length
    return {
      date,
      macros: {
        kcal: 520 * portions,
        protein: 28 * portions,
        fat: 18 * portions,
        carbs: 60 * portions,
      },
      complete: true,
      missing: [],
      target_kcal: 2200,
      // No day of the fixture is fully planned: the check judges none.
      verdict: null,
    }
  }),
  targets: { kcal: 2200, protein_g: 140, fat_g: 70, carbs_g: 250 },
  stats: { plates: 3, cook_days: 1, warnings: 0 },
  issues: [],
  soft: [],
  week: null,
  verdict: {
    state: "unjudged",
    figures: [],
    days: 0,
    unjudged_days: 0,
    kcal_days_off: 0,
    protein_days_low: 0,
    kept: 0,
    breaks: 0,
    breaks_kept: 0,
  },
  planner_note: null,
  running_run_id: null,
}

const mockTodayBase: Omit<Today, "verdict"> = {
  date: "2026-11-02",
  window_start: "2026-10-31",
  cook: [],
  meals: [
    {
      slot_id: 1,
      mode: "plan",
      preset_name: null,
      note: null,
      plate: null,
      link: null,
    },
    {
      slot_id: 2,
      mode: "plan",
      preset_name: null,
      note: null,
      plate: mockAc1Plates[1],
      link: mockSession.links[1],
    },
    {
      slot_id: 3,
      mode: "plan",
      preset_name: null,
      note: null,
      plate: mockAc1Plates[2],
      link: mockSession.links[2],
    },
  ],
  reminders: [],
  rate: null,
  plan_banner: { due: false, next_start: "2026-11-07" },
  setup: { recipe_count: 12, recipe_target: 10 },
}

/** GET /api/today, one response per verdict. `cook` is AC-1's Sunday,
 *  `nothing_to_cook` its Monday. */
export const mockTodayByVerdict: Record<TodayVerdictKind, Today> = {
  cook: {
    ...mockTodayBase,
    date: "2026-11-01",
    verdict: {
      kind: "cook",
      session_id: 7,
      food_name: "Chili",
      portions: 6,
      slot_id: 3,
    },
    cook: [{ session: mockSession, minutes: 60 }],
    meals: [
      { ...mockTodayBase.meals[0] },
      { ...mockTodayBase.meals[1], plate: null, link: null },
      {
        ...mockTodayBase.meals[2],
        plate: mockAc1Plates[0],
        link: mockSession.links[0],
      },
    ],
  },
  quick_cook: {
    ...mockTodayBase,
    date: "2026-11-03",
    verdict: {
      kind: "quick_cook",
      session_id: 9,
      food_name: "Omelette",
      portions: 2,
      slot_id: 1,
    },
    cook: [
      {
        session: {
          ...mockSession,
          id: 9,
          food_id: 60,
          food_name: "Omelette",
          cook_date: "2026-11-03",
          cook_slot_id: 1,
          portions: 2,
          consumed: 2,
          use_by: "2026-11-06",
          links: [
            {
              plate_id: 4,
              component_id: 12,
              date: "2026-11-03",
              slot_id: 1,
              portions: 2,
              kind: "fresh",
              position: 1,
            },
          ],
          meals: 1,
        },
        minutes: 15,
      },
    ],
  },
  nothing_to_cook: {
    ...mockTodayBase,
    verdict: { kind: "nothing_to_cook" },
    rate: {
      plate_id: 1,
      date: "2026-11-01",
      slot_id: 3,
      food_name: "Chili",
    },
  },
  no_plates: {
    ...mockTodayBase,
    date: "2026-11-05",
    verdict: { kind: "no_plates" },
    meals: mockTodayBase.meals.map((m) => ({ ...m, plate: null, link: null })),
    plan_banner: { due: false, next_start: "2026-11-07" },
  },
  no_plan: {
    ...mockTodayBase,
    date: "2026-11-09",
    window_start: "2026-11-07",
    verdict: { kind: "no_plan" },
    meals: mockTodayBase.meals.map((m) => ({ ...m, plate: null, link: null })),
    plan_banner: { due: true, next_start: "2026-11-14" },
  },
}

/** GET /api/shopping-list for the AC-1 window: beans 600 g, onions 3 pcs. */
export const mockShoppingList: ShoppingList = {
  range: {
    from: "2026-10-31",
    to: "2026-11-06",
    window_start: "2026-10-31",
    window_end: "2026-11-06",
  },
  sections: [
    {
      section: "produce",
      items: [
        {
          food_id: 51,
          name: "Onion",
          total_grams: 360,
          display: { amount: 3, unit: "piece" },
          buy: { amount: 3, unit: "piece" },
          used_in: [
            {
              session_id: 7,
              food_id: 42,
              food_name: "Chili",
              date: "2026-11-01",
              slot_id: 3,
            },
          ],
        },
      ],
    },
    {
      section: "cans_jars",
      items: [
        {
          food_id: 50,
          name: "Kidney beans",
          total_grams: 600,
          display: { amount: 600, unit: "g" },
          buy: null,
          used_in: [
            {
              session_id: 7,
              food_id: 42,
              food_name: "Chili",
              date: "2026-11-01",
              slot_id: 3,
            },
          ],
        },
      ],
    },
  ],
  count: 2,
}

/** GET /api/foods/42/scaled?portions=6 (factor 6/4). */
export const mockScaled: ScaledRecipe = {
  food_id: 42,
  portions: 6,
  reference_portions: 4,
  factor: 1.5,
  ingredients: [
    {
      child_id: 50,
      name: "Kidney beans",
      kind: "leaf",
      amount: 600,
      unit: "g",
      grams: 600,
      display: { amount: 600, unit: "g" },
      buy: null,
      diet_class: "vegan",
    },
    {
      child_id: 51,
      name: "Onion",
      kind: "leaf",
      amount: 3,
      unit: "piece",
      grams: 360,
      display: { amount: 3, unit: "piece" },
      buy: { amount: 3, unit: "piece" },
      diet_class: "vegan",
    },
  ],
}

/** DELETE /api/cook-sessions/7: the AC-1 batch and its three plates. */
export const mockRemovedBatch: RemovedResponse = {
  removed: {
    plates: mockAc1Plates.map((p) => ({
      date: p.date,
      slot_id: p.slot_id,
      eaters: p.eaters,
      note: null,
      components: [
        { food_id: 42, portions: 1, sort_order: 0, session: { ref: "s1" } },
      ],
    })),
    sessions: [
      {
        ref: "s1",
        food_id: 42,
        cook_date: "2026-11-01",
        cook_slot_id: 3,
        portions: 6,
        frozen_portions: 0,
        note: null,
      },
    ],
  },
}

// ── Phase 3: drafts, generation runs, insights ────────────────────────

const DRAFT_RUN_ID = 12

/** The AC-1 window after a generation: the Chili batch (session 7, plates
 *  1–3) is a draft of run 12, the Tofu bowl on Tuesday dinner (plate 4,
 *  session 9) is confirmed, and Sunday has two cook occasions (H2). */
export const mockDraftPlan: Plan = (() => {
  const drafts = mockAc1Plates.map((p, i) => ({
    ...p,
    state: "draft" as const,
    ai_run_id: DRAFT_RUN_ID,
    reason_code: i === 0 ? ("longest" as const) : ("leftovers" as const),
  }))
  const tofu = mockPlate({
    id: 4,
    date: "2026-11-03",
    slot_id: 3,
    eaters: 2,
    components: [
      mockPlateComponent({
        id: 12,
        plate_id: 4,
        food_id: 4,
        food_name: "Tofu bowl",
        role: "standalone",
        cook_session_id: 9,
      }),
    ],
  })
  const plates = [...drafts, tofu]
  const tofuSession: Session = {
    ...mockSession,
    id: 9,
    food_id: 4,
    food_name: "Tofu bowl",
    cook_date: "2026-11-03",
    portions: 2,
    use_by: "2026-11-06",
    consumed: 2,
    links: [
      {
        plate_id: 4,
        component_id: 12,
        date: "2026-11-03",
        slot_id: 3,
        portions: 2,
        kind: "fresh",
        position: 1,
      },
    ],
    meals: 1,
  }
  return {
    ...mockPlan,
    cells: mockPlan.cells.map((c) => ({
      ...c,
      plate:
        plates.find((p) => p.date === c.date && p.slot_id === c.slot_id) ??
        null,
    })),
    sessions: [
      {
        ...mockSession,
        state: "draft",
        ai_run_id: DRAFT_RUN_ID,
      },
      tofuSession,
    ],
    stats: { plates: 4, cook_days: 2, warnings: 0 },
    issues: [
      {
        rule: "H2",
        code: "too_many_cook_occasions",
        severity: "violation",
        date: "2026-11-01",
        params: { count: 2, max: 1 },
      },
    ],
  }
})()

const mockScore: NonNullable<PlanRun["score"]> = {
  coverage: 1,
  hard_violations: {},
  macro_deviation: { daily_pct: 8.5, weekly_pct: 3.2 },
  cook_occasions: { per_day: { "2026-11-01": 1 }, days_with_prepared: 3 },
  variety: { distinct: 1, repeats: 0, explore: { target: 0, placed: 0 } },
  preference_fit: 0.8,
  waste_portions: 0,
  unknown_data_share: 0,
}

/** GET /api/plan/runs/12 in the given status and stage. */
export function mockRun(
  status: PlanRunStatus,
  stage: RunStage | null = status === "running" ? "choosing" : null
): PlanRun {
  const done = status !== "running"
  return {
    id: DRAFT_RUN_ID,
    kind: "generate",
    status,
    stage,
    chooser: "heuristic",
    notes: done ? "Cooks once on Sunday and eats leftovers on Monday." : null,
    error_key: status === "error" ? "error.ai.provider_missing" : null,
    counts: done
      ? { plates: 3, sessions: 1, cook_days: 1, kept_confirmed: 1 }
      : { plates: 0, sessions: 0, cook_days: 0, kept_confirmed: 0 },
    issues: status === "partial" ? mockDraftPlan.issues : [],
    score: done && status !== "error" ? mockScore : null,
    window: { start: "2026-10-31", end: "2026-11-06" },
  }
}

/** Re-plan of mockDraftPlan from Tuesday: Tue and Wed dinner are No plate
 *  now, the confirmed Tofu bowl was already bought for, and two Chili
 *  portions are spare. */
export const mockReplanPreview: ReplanPreview = {
  none_cells: [
    { date: "2026-11-03", slot_id: 3 },
    { date: "2026-11-04", slot_id: 3 },
  ],
  confirmed_affected: [
    {
      plate_id: 4,
      date: "2026-11-03",
      slot_id: 3,
      food_name: "Tofu bowl",
    },
  ],
  spare: [
    {
      session_id: 7,
      food_name: "Chili",
      portions: 2,
      freezable: true,
      mutable: true,
      unassigned: 0,
    },
  ],
  dropped: [],
  moved: [],
}

/** GET /api/ai/runs: one accepted heuristic generation and one unpriced
 *  chat turn, with a next page. */
export const mockRunsPage: RunsPage = {
  items: [
    {
      id: DRAFT_RUN_ID,
      kind: "generate",
      started_at: "2026-10-30T18:00:00Z",
      finished_at: "2026-10-30T18:00:02Z",
      status: "ok",
      provider: null,
      model: null,
      prompt_version: "v1",
      chooser: "heuristic",
      tokens: {
        input: 0,
        output: 0,
        cache_read: 0,
        cache_write: 0,
        reasoning: 0,
      },
      cost_estimate_usd: 0,
      web_search_requests: 0,
      score: mockScore,
      outcome: "accepted",
      correction_rate: 0.25,
      edits: null,
      duration_ms: null,
    },
    {
      id: 11,
      kind: "chat",
      started_at: "2026-10-30T17:00:00Z",
      finished_at: "2026-10-30T17:00:09Z",
      status: "ok",
      provider: "fake",
      model: "fake",
      prompt_version: "v4",
      chooser: null,
      tokens: {
        input: 1200,
        output: 300,
        cache_read: 0,
        cache_write: 0,
        reasoning: 0,
      },
      cost_estimate_usd: null,
      web_search_requests: 0,
      score: null,
      outcome: null,
      correction_rate: null,
      edits: 3,
      duration_ms: null,
    },
  ],
  next_cursor: 11,
}

/** GET /api/ai/insights: two weeks, one with an unpriced run. */
export const mockInsights: Insights = {
  weeks: [
    {
      start: "2026-10-24",
      runs: 2,
      accepted: 1,
      discarded: 1,
      correction_rate: 0.5,
      cost_usd: 0.04,
      cost_per_accepted: 0.04,
      unpriced_runs: 0,
    },
    {
      start: "2026-10-31",
      runs: 2,
      accepted: 1,
      discarded: 0,
      correction_rate: 0.25,
      cost_usd: 0,
      cost_per_accepted: 0,
      unpriced_runs: 1,
    },
  ],
  by_version: [
    {
      kind: "generate",
      prompt_version: "v1",
      model: "heuristic",
      runs: 2,
      tokens: {
        input: 0,
        output: 0,
        cache_read: 0,
        cache_write: 0,
        reasoning: 0,
      },
      edits: null,
      suggestions: null,
      accepted: null,
      score_avg: { coverage: 1, preference_fit: 0.8, waste_portions: 0 },
      violations: { H2: 1 },
    },
  ],
  discovery: {
    runs: 2,
    suggestions: 3,
    accepted: 1,
    acceptance_rate: 0.5,
    cost_per_accepted_recipe: 0.06,
  },
  prices_as_of: "2026-10-01",
}

/** GET /api/ai/runs/11: the unpriced chat turn with one model call and one
 *  tool call. */
export const mockRunDetail: RunDetail = {
  ...mockRunsPage.items[1],
  scope: null,
  instruction: null,
  notes: null,
  violations: null,
  error_key: null,
  steps: [
    {
      seq: 1,
      type: "llm_call",
      name: "fake",
      args: null,
      args_truncated: false,
      result: null,
      result_truncated: false,
      is_error: false,
      duration_ms: 420,
      tokens: {
        input: 1200,
        output: 300,
        cache_read: 0,
        cache_write: 0,
        reasoning: 0,
      },
      web_search_requests: 0,
      started_at: null,
      ttft_ms: null,
      thinking_chars: 0,
      served_model: null,
    },
    {
      seq: 2,
      type: "tool_call",
      name: "list_slots",
      args: "{}",
      args_truncated: false,
      result: '{"slots":[]}',
      result_truncated: true,
      is_error: false,
      duration_ms: 3,
      tokens: {
        input: 0,
        output: 0,
        cache_read: 0,
        cache_write: 0,
        reasoning: 0,
      },
      web_search_requests: 0,
      started_at: null,
      ttft_ms: null,
      thinking_chars: 0,
      served_model: null,
    },
  ],
  prompt_text: "You are Plantry's assistant.",
}

/** GET /api/ai/prices?model=claude-sonnet-5-5: a built-in price. */
export const mockPriceInfo: PriceInfo = {
  model: "claude-sonnet-5-5",
  price: { in: 3, out: 15, cache_read: 0.3, cache_write: 3.75 },
  source: "builtin",
  as_of: "2026-10-31",
}

/** One applied agent write (SSE `change` payload, Phase 4 §3.1). */
export function mockChange(overrides: Partial<Change> = {}): Change {
  return {
    id: 5,
    run_id: 31,
    tool: "apply_changes",
    text_key: "apply_changes",
    params: { count: 1, summary: "Chili 6 portions (2026-11-03)" },
    dates: ["2026-11-03"],
    plate_ids: [12],
    session_ids: [4],
    undoable: true,
    undo_blocked: null,
    recorded: true,
    ...overrides,
  }
}

/** A cell of a change: a plate of `foods` (main first), role main. */
export function mockCellState(...names: string[]): ChangeCellState {
  return {
    kind: names.length > 0 ? "plate" : "empty",
    foods: names.map((name, i) => ({ name, role: i === 0 ? "main" : "side" })),
    eaters: null,
    portions: null,
    frozen: null,
  }
}

export function mockChangeCell(
  overrides: Partial<ChangeCell> = {}
): ChangeCell {
  return {
    key: "2026-11-02|3",
    date: "2026-11-02",
    slot_id: 3,
    slot_key: "slot.dinner",
    group: 1,
    before: mockCellState("Lentil curry"),
    after: mockCellState("Chili sin carne"),
    state: "applied",
    ...overrides,
  }
}

/** GET /api/ai/conversations/7 with one live and one undone change. */
export function mockConversationWithChanges(): ConversationDetail {
  return {
    id: 7,
    title: "Plan the week",
    created_at: "2026-11-01T09:00:00Z",
    updated_at: "2026-11-01T09:05:00Z",
    messages: [
      {
        id: 1,
        role: "user",
        content: [{ type: "text", text: "Cook chili on Tuesday" }],
        created_at: "2026-11-01T09:00:00Z",
      },
    ],
    changes: [
      { ...mockChange(), undone_at: null },
      {
        ...mockChange({
          id: 6,
          tool: "apply_changes",
          text_key: "apply_changes",
        }),
        undone_at: "2026-11-01T09:04:00Z",
      },
    ],
  }
}

/** GET /api/discovery/daily: a pending, search-grounded Persian stew with
 *  one known and one new ingredient. */
export function mockSuggestion(
  overrides: Partial<Suggestion> = {}
): Suggestion {
  return {
    id: 5,
    mode: "daily",
    query: null,
    source_url: "http://127.0.0.1:9100/fesenjan.html",
    image_url: null,
    grounded: true,
    status: "pending",
    reason: null,
    run_id: 21,
    food_id: null,
    shown_on: "2026-11-02",
    created_at: "2026-11-02T08:00:00Z",
    name: "Fesenjan",
    cuisine: "Persian",
    total_minutes: 90,
    reference_portions: 4,
    diet_class: "omnivore",
    per_portion: { kcal: 520, protein: 28, fat: 30, carbs: 32 },
    nutrition_complete: false,
    missing: ["pomegranate molasses"],
    why: "Slow-cooked chicken in walnut and pomegranate sauce.",
    known_share: 0.5,
    ingredients: [
      {
        raw_text: "500 g chicken thighs",
        name: "chicken thighs",
        amount: 500,
        unit: "g",
        food_id: 12,
        candidate: "Chicken thigh",
        known: true,
      },
      {
        raw_text: "3 tbsp pomegranate molasses",
        name: "pomegranate molasses",
        amount: 3,
        unit: "tbsp",
        food_id: null,
        candidate: null,
        known: false,
      },
    ],
    draft: {
      name: "Fesenjan",
      description: "",
      source_url: "http://127.0.0.1:9100/fesenjan.html",
      image_url: "",
      prep_minutes: 20,
      cook_minutes: 70,
      total_minutes: 90,
      reference_portions: 4,
      instructions: ["Toast the walnuts.", "Simmer everything."],
      ingredients: [],
      tags: [],
      language: "en",
      extract_method: "jsonld",
      warnings: [],
      source_kcal_per_serving: null,
    },
    ...overrides,
  }
}

/** GET /api/discovery/runs/21. A finished run lists its suggestion ids. */
export function mockDiscoveryRun(
  status: DiscoveryRunStatus = "ok",
  overrides: Partial<DiscoveryRun> = {}
): DiscoveryRun {
  const done = status !== "running"
  return {
    run_id: 21,
    status,
    suggestion_ids: done && status !== "error" ? [5] : [],
    discarded: done ? 1 : 0,
    error_key: status === "error" ? "error.ai.provider_missing" : null,
    ...overrides,
  }
}

// ── Hand edits (meal editing slice 5) ────────────────────────────────

export const mockUndo: Undo = { first_event_id: 1, last_event_id: 2, cells: [] }

/** The check of a hand edit that broke no rule. */
export const mockNoIssues: EditIssues = { new: [], worsened: [], checked: true }

/** The body of a hand edit that broke no rule. */
export function noIssues<T>(x: T): T & { issues: EditIssues } {
  return { ...x, issues: mockNoIssues }
}

/** A hand edit's body: `x` plus no also_changed, a revert token and the
 *  rules it broke (none unless given). */
export function edited<T>(
  x: T,
  undo: Undo = mockUndo,
  issues: EditIssues = mockNoIssues
): T & { also_changed: AlsoChanged[]; undo: Undo; issues: EditIssues } {
  return { ...x, also_changed: [], undo, issues }
}

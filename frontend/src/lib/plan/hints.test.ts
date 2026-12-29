/// <reference types="node" />
import { readFileSync } from "node:fs"
import { join } from "node:path"

import { beforeEach, describe, expect, it } from "vitest"

import type { EditIssues, Issue, SoftIssue } from "@/lib/api/plan"
import i18n from "@/lib/i18n"

import {
  editHintLine,
  HINT_CODES,
  hintLine,
  hintText,
  softEditIssues,
  sortHints,
} from "./hints"

// The soft codes are read from the planner's source: its constants under
// "Soft rules" in check.go. A new one without a place in HINT_CODES, or
// without a text, fails here instead of reaching the board as a rule name.
const checkGo = readFileSync(
  join(process.cwd(), "../backend/internal/domain/planning/check.go"),
  "utf8"
)
const softBlock = checkGo.slice(
  checkGo.indexOf("// Soft rules (Evaluate)."),
  checkGo.indexOf("\n)", checkGo.indexOf("// Soft rules (Evaluate)."))
)
const backendCodes = [...softBlock.matchAll(/\bCode\w+\s*=\s*"([a-z_]+)"/g)]
  .map((m) => m[1])
  .sort()

const soft = (
  code: string,
  params: SoftIssue["params"] = {},
  at: Pick<SoftIssue, "date" | "slot_id"> = {}
): SoftIssue => ({ rule: "S2", code, severity: "soft", params, ...at })

/** Each soft code as the planner sends it: its own params, every variant
 *  of its text. */
const SAMPLES: SoftIssue[] = [
  soft("meal_not_light", { kcal: 820, max_kcal: 450, normal_share_kcal: 700 }),
  soft("meal_not_hearty", { kcal: 410, min_kcal: 780, normal_share_kcal: 700 }),
  ...["week_kcal_below_band", "week_kcal_above_band"].map((code) =>
    soft(code, {
      days: 7,
      avg_kcal: 1650,
      target_kcal: 2000,
      pct: 82.5,
      band_low_pct: 95,
      band_high_pct: 105,
    })
  ),
  ...["kcal_below_band", "kcal_above_band"].map((code) =>
    soft(code, {
      kcal: 1450,
      target_kcal: 2000,
      gap_to_target_kcal: 550,
      gap_to_range_kcal: 350,
      band_low_kcal: 1800,
      band_high_kcal: 2100,
    })
  ),
  // A day with a meal still empty (planning.OpenDayIssues).
  soft("kcal_below_band", {
    kcal: 1250,
    target_kcal: 2000,
    gap_to_target_kcal: 750,
    gap_to_range_kcal: 550,
    band_low_kcal: 1800,
    band_high_kcal: 2200,
    open_meals: 1,
  }),
  soft("week_protein_below_target", {
    days: 7,
    avg_protein_g: 86.7,
    target_protein_g: 165,
    pct: 52.5,
  }),
  soft("protein_below_target", {
    protein_g: 92.4,
    target_g: 165,
    min_g: 148.5,
    protein_pct: 15.4,
  }),
  ...["week_carbs_out_of_range", "week_fat_out_of_range"].flatMap((code) =>
    [28, 47].map((pct) =>
      soft(code, { days: 7, pct, range_low_pct: 35, range_high_pct: 45 })
    )
  ),
  soft("dish_repeats_exceeded", {
    food_id: 51,
    name: "Chili",
    meals: 5,
    max: 3,
  }),
  soft("dish_repeats_in_day", { food_id: 51, name: "Chili", meals: 3, max: 1 }),
  soft("food_rule_unmet", {
    food_rule: "fish (once a week)",
    food_rule_de: "Fisch (einmal pro Woche)",
  }),
  soft("week_meat_above_dge", { days: 7, meat_g: 466, max_g: 300 }),
  soft("week_fish_above_dge", { days: 7, fish_meals: 5, max_meals: 2 }),
  soft("week_fish_below_dge", { days: 7, fish_meals: 0, min_meals: 1 }),
  soft("week_legumes_below_dge", { days: 7, legume_meals: 0, min_meals: 1 }),
  ...["preparation", "total"].map((count) =>
    soft(
      "kitchen_minutes_exceeded",
      { minutes: 50, max: 30, count },
      { date: "2026-11-03" }
    )
  ),
  ...["below", "above"].map((side) =>
    soft("meal_outside_slot_band", {
      kcal: 320,
      min_kcal: 500,
      max_kcal: 800,
      band_min_pct: 25,
      band_max_pct: 40,
      side,
    })
  ),
  ...["light_meal", "duplicates_main", "over_cap", "day_limit", "repeated"].map(
    (reason) =>
      soft("add_on_excess", {
        food_id: 34,
        name: "Apple",
        grams: 250,
        reason,
        max_grams: 200,
      })
  ),
]

describe("hint codes", () => {
  it("are exactly the planner's soft codes", () => {
    expect(backendCodes.length).toBeGreaterThan(10)
    expect([...HINT_CODES].sort()).toEqual(backendCodes)
  })

  it("each has a sample here", () => {
    expect([...new Set(SAMPLES.map((s) => s.code))].sort()).toEqual(
      backendCodes
    )
  })
})

describe.each(["en", "de"])("hint texts (%s)", (lang) => {
  beforeEach(async () => {
    await i18n.changeLanguage(lang)
  })

  it.each(
    SAMPLES.map(
      (s) =>
        [
          s.code,
          String(
            s.params.reason ??
              s.params.side ??
              s.params.count ??
              s.params.pct ??
              ""
          ),
          s,
        ] as const
    )
  )("%s %s reads as a sentence with its numbers", (_code, _variant, sample) => {
    const text = hintText(sample, i18n)
    // Its own text, not the rule's fallback or a raw key.
    expect(text).not.toBe(i18n.t(`plan.rule.${sample.code}`))
    expect(text).not.toBe(i18n.t("plan.issue.other"))
    expect(text).not.toMatch(/\{\{|plan\.|_|undefined|NaN/)
    expect(text).toMatch(/^[A-ZÄÖÜ0-9].*\.$/)
  })
})

describe("hint texts", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  it("carry the user's numbers", () => {
    const by = (code: string) => SAMPLES.find((s) => s.code === code)!
    expect(hintText(by("dish_repeats_exceeded"), i18n)).toBe(
      "Chili is the main dish of 5 meals this week; your limit is 3."
    )
    expect(hintText(by("kcal_below_band"), i18n)).toBe(
      "1,450 kcal, below the 1,800–2,100 kcal range."
    )
    const open = SAMPLES.find((s) => s.params.open_meals)!
    expect(hintText(open, i18n)).toBe(
      "Only 1,250 kcal with a meal still empty, below the 1,800–2,200 kcal range."
    )
    expect(hintText(by("protein_below_target"), i18n)).toBe(
      "92.4 g protein, target 165 g."
    )
    expect(hintText(by("week_carbs_out_of_range"), i18n)).toBe(
      "Carbohydrates are 28 % of the week's energy, below your range of 35–45 %."
    )
    expect(hintText(by("week_meat_above_dge"), i18n)).toBe(
      "Meat: 466 g this week, over the 300 g DGE limit."
    )
  })

  it("are German too", async () => {
    await i18n.changeLanguage("de")
    expect(
      hintText(
        soft("dish_repeats_exceeded", { name: "Chili", meals: 4, max: 3 }),
        i18n
      )
    ).toBe(
      "Chili ist diese Woche bei 4 Mahlzeiten das Hauptgericht; vorgesehen sind höchstens 3."
    )
    const rule = SAMPLES.find((s) => s.code === "food_rule_unmet")!
    expect(hintText(rule, i18n)).toBe(
      "Deine Essensregel ist nicht erfüllt: Fisch (einmal pro Woche)."
    )
  })

  it("a code without a text reads as its rule", () => {
    expect(hintText(soft("kcal_below_floor"), i18n)).toBe(
      "The day would fall under the minimum Plantry plans."
    )
    expect(hintText(soft("brand_new_code"), i18n)).toBe(
      "Does not fit a planning rule."
    )
  })

  it("a dated hint names its day in a line", () => {
    const day = soft(
      "protein_below_target",
      { protein_g: 92.4, target_g: 165 },
      { date: "2026-11-02" }
    )
    expect(hintLine(day, i18n, { weekday: "long" })).toBe(
      "Monday: 92.4 g protein, target 165 g."
    )
    const [prep, total] = SAMPLES.filter(
      (s) => s.code === "kitchen_minutes_exceeded"
    )
    expect(hintLine(prep, i18n, { weekday: "long" })).toBe(
      "Tuesday: 50 minutes of preparation, your limit is 30."
    )
    expect(hintText(total, i18n)).toBe(
      "50 minutes of preparation and cooking, your limit is 30."
    )
    expect(hintLine(soft("week_fish_below_dge"), i18n)).toBe(
      "No fish meal this week; the DGE suggests one or two a week."
    )
  })
})

describe("the order of importance", () => {
  it("goals first, then variety and preferences, then cosmetics", () => {
    const codes = (list: SoftIssue[]) => sortHints(list).map((h) => h.code)
    expect(
      codes([
        soft("add_on_excess"),
        soft("kitchen_minutes_exceeded"),
        soft("week_meat_above_dge"),
        soft("dish_repeats_exceeded"),
        soft("protein_below_target"),
        soft("kcal_above_band"),
        soft("meal_not_light"),
        soft("some_new_code"),
      ])
    ).toEqual([
      "meal_not_light",
      "kcal_above_band",
      "protein_below_target",
      "dish_repeats_exceeded",
      "week_meat_above_dge",
      "kitchen_minutes_exceeded",
      "add_on_excess",
      "some_new_code",
    ])
  })

  it("equal hints go by day and meal", () => {
    const at = (date: string, slot_id?: number) =>
      soft("add_on_excess", {}, { date, slot_id })
    expect(
      sortHints([
        at("2026-11-03", 2),
        at("2026-11-02", 3),
        at("2026-11-02", 2),
      ]).map((h) => `${h.date}|${h.slot_id}`)
    ).toEqual(["2026-11-02|2", "2026-11-02|3", "2026-11-03|2"])
  })
})

describe("an edit's hints", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("en")
  })

  const dish = soft("dish_repeats_exceeded", {
    food_id: 51,
    name: "Chili",
    meals: 4,
    max: 3,
  })
  const protein = soft(
    "protein_below_target",
    { protein_g: 92.4, target_g: 165 },
    { date: "2026-11-02" }
  )
  const extra = soft(
    "add_on_excess",
    { food_id: 34, name: "Apple", grams: 150, reason: "duplicates_main" },
    { date: "2026-11-02", slot_id: 3 }
  )
  const cooks: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-02",
    params: { count: 2, max: 1 },
  }
  const edit = (patch: Partial<EditIssues>): EditIssues => ({
    new: [],
    worsened: [],
    checked: true,
    ...patch,
  })

  it("are the soft ones it opened or made worse, each once, most important first", () => {
    expect(
      softEditIssues(
        edit({ new: [extra, cooks, dish], worsened: [protein, dish] })
      )
    ).toEqual([protein, dish, extra])
  })

  it("are none for an edit the server could not check, or no plan edit", () => {
    expect(softEditIssues(edit({ new: [dish], checked: false }))).toEqual([])
    expect(softEditIssues(undefined)).toEqual([])
  })

  it("the toast line names the most important one and counts the rest", () => {
    expect(editHintLine([], i18n)).toBeNull()
    expect(editHintLine([dish], i18n)).toBe(
      "Hint: Chili is the main dish of 4 meals this week; your limit is 3."
    )
    expect(editHintLine([protein, dish, extra], i18n)).toBe(
      "Hint for Monday: 92.4 g protein, target 165 g. +2 more"
    )
  })

  it("the toast line is German too", async () => {
    await i18n.changeLanguage("de")
    expect(editHintLine([protein, dish], i18n)).toBe(
      "Hinweis für Montag: 92,4 g Eiweiß, Ziel 165 g. +1 weitere"
    )
  })
})

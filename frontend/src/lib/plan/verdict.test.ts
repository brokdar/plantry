/// <reference types="node" />
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"

import { beforeEach, describe, expect, it } from "vitest"

import type { VerdictFigure, WeekVerdict } from "@/lib/api/plan"
import i18n from "@/lib/i18n"

import {
  calmOf,
  figureNumbers,
  figureOf,
  isOpenFigure,
  stateWord,
  weekSentence,
} from "./verdict"

const fig = (f: Partial<VerdictFigure>): VerdictFigure => ({
  quantity: "kcal",
  state: "ok",
  value: 2000,
  target: 2000,
  low: 1900,
  high: 2100,
  unit: "kcal",
  ...f,
})

const week = (v: Partial<WeekVerdict>): WeekVerdict => ({
  state: "off",
  figures: [],
  days: 7,
  unjudged_days: 0,
  kcal_days_off: 0,
  protein_days_low: 0,
  kept: 0,
  breaks: 0,
  breaks_kept: 0,
  ...v,
})

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("a figure", () => {
  it("is found by its quantity", () => {
    const v = week({ figures: [fig({}), fig({ quantity: "fat" })] })
    expect(figureOf(v, "fat")?.quantity).toBe("fat")
    expect(figureOf(v, "carbs")).toBeUndefined()
    expect(figureOf(null, "kcal")).toBeUndefined()
  })

  it("is open while off and not kept; kept and near misses are calm", () => {
    const low = fig({ state: "low" })
    expect(isOpenFigure(low)).toBe(true)
    expect(calmOf(low)).toBeUndefined()
    expect(isOpenFigure(fig({}))).toBe(false)
    expect(isOpenFigure(fig({ state: "low", kept: true }))).toBe(false)
    expect(calmOf(fig({ state: "low", kept: true, near: true }))).toBe("kept")
    expect(calmOf(fig({ state: "low", near: true }))).toBe("near")
    expect(isOpenFigure(fig({ state: "low", near: true }))).toBe(true)
  })

  it("says its state in a word", () => {
    expect(stateWord(fig({}), i18n)).toBe("fits")
    expect(stateWord(fig({ state: "high" }), i18n)).toBe("too much")
    expect(stateWord(fig({ state: "low", near: true }), i18n)).toBe(
      "just under your goal"
    )
    expect(stateWord(fig({ state: "low", near: true, kept: true }), i18n)).toBe(
      "too little, kept on purpose"
    )
  })

  it("says under the minimum for a day under it, kept or not", () => {
    expect(stateWord(fig({ state: "low", hard: true }), i18n)).toBe(
      "under the minimum"
    )
    expect(stateWord(fig({ state: "low", hard: true, kept: true }), i18n)).toBe(
      "under the minimum, kept on purpose"
    )
  })

  it("shows a decimal only where an off value would read as its bound", () => {
    expect(figureNumbers(fig({ value: 1850.4 }), i18n).value).toBe("1,850")
    const near = fig({
      quantity: "protein",
      unit: "g",
      state: "low",
      value: 174.6,
      target: 175,
      low: 175,
      high: undefined,
    })
    expect(figureNumbers(near, i18n)).toEqual({
      value: "174.6",
      target: "175",
      low: "175",
      high: "",
    })
    // A share without a lower bound starts at 0.
    expect(
      figureNumbers(fig({ unit: "pct", value: 12, low: undefined }), i18n).low
    ).toBe("0")
  })
})

describe("weekSentence", () => {
  it("has nothing to judge without a target, a meal or a full day", () => {
    expect(weekSentence(null, true, i18n)).toBe(
      "Set a target in Settings to see here whether the week fits."
    )
    expect(weekSentence(week({}), false, i18n)).toBe(
      "Nothing is planned for this week yet."
    )
    expect(weekSentence(week({ days: 0 }), true, i18n)).toBe(
      "No day is fully planned yet, so the week is not judged."
    )
  })

  it("fits when the server says so", () => {
    expect(weekSentence(week({ state: "fits" }), true, i18n)).toBe(
      "The week fits your targets."
    )
  })

  it("never says a week with a kept deviation fits", async () => {
    // The server's state is "fits" once everything off is kept: kept is not
    // fine, so the sentence names what is kept and that nothing else is off.
    expect(weekSentence(week({ state: "fits", kept: 1 }), true, i18n)).toBe(
      "1 deviation kept on purpose. Nothing else is off."
    )
    expect(weekSentence(week({ state: "fits", kept: 2 }), true, i18n)).toBe(
      "2 deviations kept on purpose. Nothing else is off."
    )
    await i18n.changeLanguage("de")
    expect(weekSentence(week({ state: "fits", kept: 1 }), true, i18n)).toBe(
      "1 Abweichung bewusst behalten. Sonst weicht nichts ab."
    )
  })

  it("never says a week fits that was not judged as a whole", async () => {
    expect(
      weekSentence(week({ state: "unjudged", unjudged_days: 1 }), true, i18n)
    ).toBe(
      "1 planned day has an empty meal or a food without nutrition data, so it is not judged."
    )
    expect(weekSentence(week({ state: "unjudged", days: 2 }), true, i18n)).toBe(
      "Fewer than 3 days are fully planned, so the week is not judged."
    )
    // A week that is off also names the days it could not judge.
    expect(
      weekSentence(week({ kcal_days_off: 1, unjudged_days: 2 }), true, i18n)
    ).toBe(
      "On 1 day the calories do not fit. 2 planned days have an empty meal or a food without nutrition data, so they are not judged."
    )
    await i18n.changeLanguage("de")
    expect(
      weekSentence(week({ state: "unjudged", unjudged_days: 1 }), true, i18n)
    ).toBe(
      "1 geplanter Tag hat eine leere Mahlzeit oder ein Lebensmittel ohne Nährwerte, deshalb ist er nicht bewertet."
    )
  })

  it("says an open break of a hard rule first, and a kept one as kept", async () => {
    expect(weekSentence(week({ breaks: 1 }), true, i18n)).toBe(
      "1 rule of your plan is broken: see the warning mark. Calories fit."
    )
    expect(weekSentence(week({ days: 0, breaks: 2 }), true, i18n)).toBe(
      "No day is fully planned yet, so the week is not judged. 2 rules of your plan are broken: see the warning marks."
    )
    expect(
      weekSentence(week({ state: "fits", breaks_kept: 1 }), true, i18n)
    ).toBe("1 deviation kept on purpose. Nothing else is off.")
    await i18n.changeLanguage("de")
    expect(weekSentence(week({ breaks: 1 }), true, i18n)).toBe(
      "1 Regel deines Plans ist verletzt: siehe das Warnzeichen. Kalorien passen."
    )
  })

  it("names the week's averages before the days", () => {
    const v = week({
      kcal_days_off: 2,
      protein_days_low: 3,
      kept: 1,
      figures: [
        fig({ state: "low", value: 1700 }),
        fig({
          quantity: "fat",
          unit: "pct",
          state: "low",
          value: 15,
          low: 20,
          high: 35,
        }),
      ],
    })
    expect(weekSentence(v, true, i18n)).toBe(
      "Over the week the calories are below your goal: 1,700 of 2,000 kcal a day. On 2 days the calories do not fit. Protein is too low on 3 of 7 days. Fat is 15 % of the week's energy, below your range of 20–35 %. 1 deviation kept on purpose."
    )
  })

  it("leaves a kept figure out", () => {
    const v = week({
      protein_days_low: 1,
      kept: 1,
      figures: [fig({ state: "high", value: 2300, kept: true })],
    })
    // Kept calories are not counted, and not called fitting either.
    expect(weekSentence(v, true, i18n)).toBe(
      "Protein is too low on 1 of 7 days. 1 deviation kept on purpose."
    )
  })

  it("names the days too low on protein next to a near miss of the week", () => {
    const protein = fig({
      quantity: "protein",
      unit: "g",
      state: "low",
      value: 110,
      target: 113,
      low: 113,
    })
    expect(
      weekSentence(
        week({
          state: "off",
          protein_days_low: 2,
          figures: [{ ...protein, near: true }],
        }),
        true,
        i18n
      )
    ).toBe(
      "Calories fit. Protein is just under your goal: 110 of 113 g a day. Protein is too low on 2 of 7 days."
    )
    // Plainly too low over the week already says it.
    expect(
      weekSentence(
        week({ state: "off", protein_days_low: 2, figures: [protein] }),
        true,
        i18n
      )
    ).toBe(
      "Calories fit. Protein is too low over the week: 110 of 113 g a day."
    )
  })

  it("speaks German", async () => {
    await i18n.changeLanguage("de")
    const v = week({
      state: "near",
      figures: [
        fig({
          quantity: "protein",
          unit: "g",
          state: "low",
          near: true,
          value: 174.4,
          target: 175,
          low: 175,
        }),
      ],
    })
    expect(weekSentence(v, true, i18n)).toBe(
      "Die Woche passt fast zu deinen Zielen. Eiweiß liegt knapp unter deinem Ziel: 174 von 175 g pro Tag."
    )
  })
})

// Whether calories and macros fit is the server's verdict. The plan, Today
// and assistant screens hold no range of their own: a share of a target as a
// number literal (0.9, 1.1, 0.85 …) in their sources fails here. A literal
// that is no nutrition range is listed with what it is.
describe("no range of its own for calories or macros", () => {
  const ALLOWED: Record<string, string[]> = {
    // The kcal bar spans 140 % of the target (a drawing scale).
    "components/plan/DayHeader.tsx": ["1.4"],
    // The progress bar is never empty.
    "components/plan/GenerationProgress.tsx": ["0.5"],
    // Half an eater, half a portion: stepper steps.
    "components/plan/PlateSheet.tsx": ["0.5"],
    "components/plan-wizard/WhoIsHome.tsx": ["0.5"],
  }
  const DIRS = [
    "components/plan",
    "components/today",
    "components/plan-wizard",
    "components/assistant",
    "lib/plan",
    "lib/assistant",
  ]
  const src = join(process.cwd(), "src")
  const files = DIRS.flatMap((dir) =>
    readdirSync(join(src, dir), { recursive: true, encoding: "utf8" })
      .filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$/.test(f))
      .map((f) => `${dir}/${f.replaceAll("\\", "/")}`)
  )

  it("scans the planning screens", () => {
    expect(files).toContain("components/plan/WeekSummary.tsx")
    expect(files).toContain("lib/plan/verdict.ts")
    expect(files.length).toBeGreaterThan(50)
  })

  it("finds no share of a target as a literal", () => {
    const found: string[] = []
    for (const file of files) {
      const code = readFileSync(join(src, file), "utf8")
        // Comments and class names may say numbers.
        .replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gm, "")
        .replace(/(["'`])(?:\\.|(?!\1)[^\\])*\1/g, '""')
      for (const m of code.matchAll(
        /(?<![\w.])(0\.[5-9]\d*|1\.[0-4]\d*)(?![\w.])/g
      )) {
        if (!ALLOWED[file]?.includes(m[1])) found.push(`${file}: ${m[1]}`)
      }
    }
    expect(found).toEqual([])
  })
})

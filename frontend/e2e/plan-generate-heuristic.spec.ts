import type { APIResponse, Locator, Page, Response } from "@playwright/test"

import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  futureWindow,
  mockSettingValues,
  openCellSheet,
  planCell,
  seedComposedFood,
  seedLeafFood,
  seedSlot,
  test,
  uid,
} from "./helpers"

// Generate fills every active slot of the window, so plates land in slots
// other parallel specs own and later delete, and Accept/Unaccept cover the
// whole window. That is why this spec runs alone in `global-settings`.

const padlock = (cell: Locator) => cell.getByTestId("cell-padlock")

function waitForPost(page: Page, path: string) {
  return page.waitForResponse(
    (r) => r.url().includes(path) && r.request().method() === "POST"
  )
}
// F2-AC4: a generated week on the heuristic chooser. The shared library holds
// other specs' recipes, so the assertions follow plate ids and states rather
// than names: each regenerate replaces its target with a new draft.

interface PlanPlate {
  id: number
  date: string
  slot_id: number
  state: "draft" | "confirmed"
  components: { id: number; food_id: number }[]
}

async function slotPlates(start: string, slot: number): Promise<PlanPlate[]> {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.get(`/api/plan?start=${start}`)
  expect(res.ok()).toBeTruthy()
  const { cells } = (await res.json()) as {
    cells: { slot_id: number; plate: PlanPlate | null }[]
  }
  await ctx.dispose()
  return cells.flatMap((c) => (c.slot_id === slot && c.plate ? [c.plate] : []))
}

interface Meal {
  id: number
  date: string
  slotId: number
  /** The meal's cooking cell differs from its own: it eats a batch. */
  leftover: boolean
  main: { food_id: number; food_name: string }
}

/** The draft plates of the window with their main and whether they eat a
 *  batch cooked on another cell. */
async function mealsOf(start: string): Promise<Meal[]> {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.get(`/api/plan?start=${start}`)
  expect(res.ok()).toBeTruthy()
  const plan = (await res.json()) as {
    cells: {
      date: string
      slot_id: number
      plate:
        | (PlanPlate & {
            components: {
              food_id: number
              food_name: string
              position?: string
              cook_session_id?: number
            }[]
          })
        | null
    }[]
    sessions: { id: number; cook_date: string; cook_slot_id: number }[]
  }
  await ctx.dispose()
  return plan.cells.flatMap((c) => {
    const p = c.plate
    const main = p?.components.find((x) => x.position === "main")
    if (!p || p.state !== "draft" || !main) return []
    const s = plan.sessions.find((x) => x.id === main.cook_session_id)
    return [
      {
        id: p.id,
        date: c.date,
        slotId: c.slot_id,
        leftover:
          !!s &&
          (s.cook_date.slice(0, 10) !== c.date || s.cook_slot_id !== c.slot_id),
        main: { food_id: main.food_id, food_name: main.food_name },
      },
    ]
  })
}

/** A generated leftover meal; a week of one batch a day has some. */
async function generatedLeftover(start: string): Promise<Meal> {
  const meal = (await mealsOf(start)).find((m) => m.leftover)
  expect(meal, "a generated leftover meal").toBeTruthy()
  return meal!
}

async function clearWindow(from: string, to: string) {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.delete(`/api/plan?from=${from}&to=${to}`)
  expect(res.ok(), await res.text()).toBeTruthy()
  await ctx.dispose()
}

/** Waits for the run the POST answered to finish ok. */
async function runFinished(post: Promise<APIResponse | Response>) {
  const res = await post
  expect(res.status(), await res.text()).toBe(202)
  const { run_id } = (await res.json()) as { run_id: number }
  const ctx = await apiRequest.newContext({ baseURL: API })
  await expect
    .poll(async () => {
      const r = await ctx.get(`/api/plan/runs/${run_id}`)
      return ((await r.json()) as { status: string }).status
    })
    .toBe("ok")
  await ctx.dispose()
}

interface Week {
  start: string
  days: string[]
  slot: { id: number }
  foods: number[]
}

/** The recipes, slot and window one test plans and generates in. Fills
 *  `week` as it goes, so a failure part way leaves cleanupWeek what exists. */
async function seedWeek(week: Partial<Week>) {
  const tag = uid()
  const { start, days } = await futureWindow()
  week.start = start
  week.days = days
  week.foods = []
  const foods = week.foods
  const slot = await seedSlot(`slot.prg-${tag}`, "Moon", 99981)
  week.slot = slot
  const base = await seedLeafFood({
    name: `Beans ${tag}`,
    kcal_100g: 120,
    protein_100g: 8,
    fat_100g: 1,
    carbs_100g: 20,
  })
  foods.push(base.id)
  // A bread, a cheese and a raw vegetable: a day that cannot hold two cooked
  // mains gets a cold plate from them, else its replan saves nothing (OQ6).
  for (const [name, kcal, protein, fat, carbs] of [
    ["Vollkornbrot", 230, 8, 2, 40],
    ["Gouda Käse", 350, 25, 28, 0],
    ["Gurke", 12, 0.6, 0.1, 2],
  ] as const) {
    const cold = await seedLeafFood({
      name: `${name} ${tag}`,
      kcal_100g: kcal,
      protein_100g: protein,
      fat_100g: fat,
      carbs_100g: carbs,
    })
    foods.push(cold.id)
  }
  // Generate needs the 10-recipe target (D22) even on a fresh DB. A main
  // for each day (one cook a day) keeps H8 strict (D21): with fewer, a
  // repeat is only a warning while the whole week is chosen, but a
  // violation once Different side re-checks a single plate, and the run
  // ends partial. Other specs' leftover recipes must not be what decides.
  const recipes = [
    ...[
      "Chili",
      "Curry",
      "Dal",
      "Ragout",
      "Hash",
      "Pilaf",
      "Stew",
      "Gratin",
    ].map((n) => [n, "main"] as const),
    ...["Rice", "Bread"].map((n) => [n, "side_starch"] as const),
    ...["Greens", "Slaw"].map((n) => [n, "side_veg"] as const),
  ]
  for (const [dish, role] of recipes) {
    const f = await seedComposedFood({
      name: `${dish} ${tag}`,
      role,
      reference_portions: 2,
      keep_days: 2,
      children: [
        {
          child_id: base.id,
          amount: 300,
          unit: "g",
          grams: 300,
          sort_order: 0,
        },
      ],
    })
    foods.unshift(f.id)
  }
}

/** Generate filled every slot of the window, not just ours. */
async function cleanupWeek({ start, days, slot, foods }: Partial<Week>) {
  if (start && days) await clearWindow(start, days[6])
  if (slot) await cleanupSlot(slot.id)
  for (const id of foods ?? []) await cleanupFood(id)
}

/** Generates the window on the heuristic through the API. */
async function generateWeek(start: string) {
  const ctx = await apiRequest.newContext({ baseURL: API })
  await runFinished(
    ctx.post("/api/plan/generate", { data: { start, chooser: "heuristic" } })
  )
  await ctx.dispose()
}

test.describe("generated week on the heuristic", () => {
  // Two tests, not one journey: under a loaded machine the whole journey
  // (four page loads and three flows) passed the 30 s test timeout.
  test.beforeEach(async ({ page }) => {
    // Heuristic-only: the board sees no assistant.
    await mockSettingValues(page, { "ai.provider": "" })
    // The e2e backend has the fake provider, so pin the sheet's regenerate
    // calls to the heuristic once an LLM chooser exists (B7).
    await page.route("**/api/plan/regenerate", (r) =>
      r.continue({
        postData: JSON.stringify({
          ...r.request().postDataJSON(),
          chooser: "heuristic",
        }),
      })
    )
    await page.setViewportSize({ width: 1440, height: 900 })
  })

  // The settings mock fetches inside its route callback: end it before the
  // page closes, or a request in flight fails the test.
  test.afterEach(async ({ page }) => {
    await page.unrouteAll({ behavior: "ignoreErrors" }).catch(() => {})
  })

  test("F2-AC4: generate, Something else, Undo, Regenerate day", async ({
    page,
  }) => {
    const week: Partial<Week> = {}
    try {
      await seedWeek(week)
      const { start, slot } = week as Week
      await clearWindow(start, week.days![6])
      await generateWeek(start)
      const generated = await slotPlates(start, slot.id)
      expect(generated.length).toBeGreaterThan(0)
      expect(generated.every((p) => p.state === "draft")).toBe(true)

      await page.goto(`/plan?start=${start}`)
      await expect(page.getByTestId("plan-summary")).toHaveText(/^Draft · /)
      for (const p of generated) {
        const cell = planCell(page, p.date, slot.id)
        await expect(cell).not.toHaveAttribute("data-cell-empty", "")
        await expect(padlock(cell)).toHaveCount(0)
      }

      // Replace and Different side are the alternatives lists now (no
      // planner run). On a generated leftover meal (it eats a batch cooked
      // on another cell: what used to end in "Nothing fits" on a day at its
      // cooking limit), "Something else" lists at least one other dish;
      // applying it changes the dish and Undo restores it.
      const leftover = await generatedLeftover(start)
      const mainOf = async () =>
        (await mealsOf(start)).find((m) => m.id === leftover.id)!.main
      const cell = planCell(page, leftover.date, leftover.slotId)
      await expect(cell).toContainText(leftover.main.food_name)
      const alts = await openCellSheet(page, leftover.date, leftover.slotId)
      await alts.getByRole("button", { name: "Something else" }).click()
      const rows = page.getByTestId("alt-row")
      await expect(rows.first()).toBeVisible()
      for (const text of await rows.allInnerTexts())
        expect(text).not.toContain(leftover.main.food_name)
      const changed = page.waitForResponse(
        (r) =>
          /\/api\/plates\/\d+\/(replace|components)/.test(r.url()) &&
          r.request().method() === "POST"
      )
      await rows.first().click()
      expect((await changed).ok()).toBeTruthy()
      await expect(page.getByTestId("plan-sheet")).toHaveCount(0)
      await expect(cell).not.toContainText(leftover.main.food_name)
      expect((await mainOf()).food_id).not.toBe(leftover.main.food_id)
      const reverted = waitForPost(page, "/api/plan/revert")
      await page.getByRole("button", { name: "Undo", exact: true }).click()
      expect((await reverted).ok()).toBeTruthy()
      await expect(cell).toContainText(leftover.main.food_name)
      expect((await mainOf()).food_id).toBe(leftover.main.food_id)

      let plates = await slotPlates(start, slot.id)
      // Regenerate day: every draft plate of that day is replaced.
      const day = plates[plates.length - 1].date
      const dayIds = plates.filter((p) => p.date === day).map((p) => p.id)
      const sheet = await openCellSheet(page, day, slot.id)
      const post = waitForPost(page, "/api/plan/regenerate")
      await sheet.getByRole("button", { name: "Regenerate day" }).click()
      await runFinished(post)
      plates = await slotPlates(start, slot.id)
      const newDay = plates.filter((p) => p.date === day)
      expect(newDay.length).toBeGreaterThan(0)
      for (const p of newDay) expect(dayIds).not.toContain(p.id)
      await expect(planCell(page, day, slot.id)).not.toHaveAttribute(
        "data-cell-empty",
        ""
      )
    } finally {
      await cleanupWeek(week)
    }
  })

  test("F2-AC4: Accept and shop, Undo, accept for good", async ({ page }) => {
    const week: Partial<Week> = {}
    try {
      await seedWeek(week)
      const { start, days, slot } = week as Week
      await clearWindow(start, days[6])
      await generateWeek(start)
      let plates = await slotPlates(start, slot.id)
      // Accept and shop confirms the drafts; Undo returns them to draft.
      await page.goto(`/plan?start=${start}`)
      const accepted = waitForPost(page, "/api/plan/accept")
      await page.getByRole("button", { name: "Accept and shop" }).click()
      expect((await accepted).ok()).toBeTruthy()
      await expect(page).toHaveURL(`/shop?from=${start}&to=${days[6]}`)
      const unaccepted = waitForPost(page, "/api/plan/unaccept")
      await page.getByRole("button", { name: "Undo" }).click()
      expect((await unaccepted).ok()).toBeTruthy()
      plates = await slotPlates(start, slot.id)
      expect(plates.length).toBeGreaterThan(0)
      expect(plates.every((p) => p.state === "draft")).toBe(true)
      await page.goto(`/plan?start=${start}`)
      for (const p of plates) {
        await expect(padlock(planCell(page, p.date, slot.id))).toHaveCount(0)
      }

      // Accepting for good leaves padlocks on /plan.
      await page.getByRole("button", { name: "Accept and shop" }).click()
      await expect(page).toHaveURL(/\/shop\?/)
      await page.goto(`/plan?start=${start}`)
      plates = await slotPlates(start, slot.id)
      expect(plates.every((p) => p.state === "confirmed")).toBe(true)
      for (const p of plates) {
        await expect(padlock(planCell(page, p.date, slot.id))).toHaveCount(1)
      }
    } finally {
      await cleanupWeek(week)
    }
  })
})

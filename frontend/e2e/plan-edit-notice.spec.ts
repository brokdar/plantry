import type { Page } from "@playwright/test"

import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  futureWindow,
  openCellSheet,
  planCell,
  seedComposedFood,
  seedLeafFood,
  seedSlot,
  test,
  uid,
} from "./helpers"

// A hand edit that breaks a rule says so at once. Each test seeds its own
// lunch and dinner slot in its own future window with one cooked dinner on
// day 1, then adds a second cooked dish to that day's lunch from the picker:
// two cooking occasions against the default limit of one. A third slot
// (brunch) stays free for a third one.

async function setup() {
  const tag = uid()
  const { start, days } = await futureWindow()
  const brunch = await seedSlot(`slot.en-brunch-${tag}`, "Sun", 99939)
  const lunch = await seedSlot(`slot.en-lunch-${tag}`, "Sun", 99940)
  const dinner = await seedSlot(`slot.en-dinner-${tag}`, "Moon", 99941)
  const base = await seedLeafFood({
    name: `Lentils ${tag}`,
    kcal_100g: 120,
    protein_100g: 30,
    fat_100g: 1,
    carbs_100g: 10,
  })
  const recipe = (name: string, grams: number) =>
    seedComposedFood({
      // A leading digit sorts first, so the picker's list shows it.
      name: `0 ${name} ${tag}`,
      role: "main",
      reference_portions: 1,
      children: [
        { child_id: base.id, amount: grams, unit: "g", grams, sort_order: 0 },
      ],
    })
  const stew = await recipe("Stew", 300)
  const curry = await recipe("Curry", 900)
  const soup = await recipe("Soup", 300)

  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.post("/api/plates", {
    data: {
      date: days[1],
      slot_id: dinner.id,
      eaters: 1,
      components: [{ food_id: stew.id, portions: 1 }],
    },
  })
  expect(res.ok(), await res.text()).toBeTruthy()
  await ctx.dispose()

  return {
    start,
    day: days[1],
    weekday: new Date(`${days[1]}T00:00:00Z`).toLocaleDateString("en", {
      weekday: "long",
      timeZone: "UTC",
    }),
    brunch: brunch.id,
    lunch: lunch.id,
    dinner: dinner.id,
    curry: curry.name,
    soup: soup.name,
    cleanup: async () => {
      await cleanupSlot(brunch.id)
      await cleanupSlot(lunch.id)
      await cleanupSlot(dinner.id)
      for (const f of [stew, curry, soup, base]) await cleanupFood(f.id)
    },
  }
}

type Scene = Awaited<ReturnType<typeof setup>>

/** Places a dish on a free cell of day 1 from the picker. */
async function addCook(page: Page, s: Scene, slotId: number, dish: string) {
  const cell = planCell(page, s.day, slotId)
  await expect(cell).toContainText("Choose a dish")
  await cell.hover()
  await cell.getByTestId("tile-menu").click()
  await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
  const created = page.waitForResponse(
    (r) => r.url().endsWith("/api/plates") && r.request().method() === "POST"
  )
  await page
    .getByTestId("picker")
    .getByTestId("picker-row")
    .filter({ hasText: dish })
    .click()
  await created
  await expect(cell).toContainText(dish)
}

/** Places the curry on day 1's lunch from the picker. */
async function addSecondCook(page: Page, s: Scene) {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(`/plan?start=${s.start}`)
  await addCook(page, s, s.lunch, s.curry)
}

/** A click on a Keep it or Don't keep, until the server has answered. */
async function answered(page: Page, path: string, click: () => Promise<void>) {
  const done = page.waitForResponse(
    (r) => r.url().includes(`/api/plan/issues/${path}`) && r.ok()
  )
  await click()
  await done
}

const dayHeader = (page: Page, s: Scene) =>
  page.locator(`[data-testid="day-header"][data-date="${s.day}"]`)

test.describe("edit notice", () => {
  test("an add over the cooking limit names the rule and marks the meals; Undo takes both away", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await addSecondCook(page, s)
      const lunch = planCell(page, s.day, s.lunch)
      const dinner = planCell(page, s.day, s.dinner)
      const rule = `${s.weekday}: 2 cooking occasions on this day; your limit is 1.`

      const notice = page.getByTestId("edit-notice")
      await expect(notice).toContainText(rule)
      await expect(notice.getByRole("button", { name: "Keep" })).toBeVisible()
      // Both cooking meals are outlined and carry the warning mark; the day
      // header explains the rule.
      for (const tile of [lunch, dinner]) {
        await expect(tile).toHaveAttribute("data-edit-notice", "")
        await expect(tile.getByTestId("cell-warning")).toBeVisible()
      }
      await expect(
        dayHeader(page, s).getByTestId("day-warning")
      ).toHaveAccessibleName(rule)

      const removed = page.waitForResponse(
        (r) =>
          r.url().includes("/api/plates/") && r.request().method() === "DELETE"
      )
      await notice.getByRole("button", { name: "Undo" }).click()
      await removed
      await expect(lunch).toContainText("Choose a dish")
      await expect(notice).toHaveCount(0)
      await expect(dinner.getByTestId("cell-warning")).toHaveCount(0)
      await expect(dinner).not.toHaveAttribute("data-edit-notice")
      await expect(dayHeader(page, s).getByTestId("day-warning")).toHaveCount(0)
    } finally {
      await s.cleanup()
    }
  })

  test("Keep accepts the rule: calm marks that stay, taken back and kept again in the plate sheet, asked again when it gets worse", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await addSecondCook(page, s)
      const lunch = planCell(page, s.day, s.lunch)
      const dinner = planCell(page, s.day, s.dinner)
      const notice = page.getByTestId("edit-notice")
      const count = page.getByTestId("plan-warnings")
      const rule = "2 cooking occasions on this day; your limit is 1."
      await expect(notice).toContainText(rule)
      await expect(count).toHaveText("2 plates need attention")

      // Keep, from the keyboard: the meal stays and the rule is accepted.
      await notice.getByRole("button", { name: "Keep" }).focus()
      await answered(page, "accept", () => page.keyboard.press("Enter"))
      await expect(notice).toHaveCount(0)
      await expect(lunch).toContainText(s.curry)

      // It is stored: after a reload both meals carry the grey mark, the day
      // header says it is kept, and nothing needs attention.
      await page.reload()
      for (const tile of [lunch, dinner]) {
        await expect(tile).not.toHaveAttribute("data-edit-notice")
        await expect(tile.getByTestId("cell-kept")).toBeVisible()
        await expect(tile.getByTestId("cell-warning")).toHaveCount(0)
      }
      await expect(
        dayHeader(page, s).getByTestId("day-kept")
      ).toHaveAccessibleName(`${s.weekday}: ${rule} Kept on purpose.`)
      await expect(dayHeader(page, s).getByTestId("day-warning")).toHaveCount(0)
      await expect(count).toHaveCount(0)

      // Taken back in the plate sheet: it needs attention again.
      const sheet = await openCellSheet(page, s.day, s.dinner)
      const issue = sheet.getByTestId("sheet-issues").getByRole("listitem")
      await expect(issue).toContainText(rule)
      await expect(issue).toContainText("Kept on purpose")
      await answered(page, "unaccept", () =>
        issue.getByRole("button", { name: "Don't keep" }).click()
      )
      await expect(issue.getByRole("button", { name: "Keep it" })).toBeVisible()
      await expect(issue).not.toContainText("Kept on purpose")
      await expect(count).toHaveText("2 plates need attention")
      await expect(dinner.getByTestId("cell-warning")).toBeVisible()

      // And kept again from there.
      await answered(page, "accept", () =>
        issue.getByRole("button", { name: "Keep it" }).click()
      )
      await expect(issue).toContainText("Kept on purpose")
      await expect(count).toHaveCount(0)
      await page.keyboard.press("Escape")
      await expect(sheet).toHaveCount(0)

      // A third cooking time is worse than what was kept: the notice asks
      // again and the marks are warnings again.
      await addCook(page, s, s.brunch, s.soup)
      await expect(notice).toContainText(
        `${s.weekday}: 3 cooking occasions on this day; your limit is 1.`
      )
      for (const tile of [planCell(page, s.day, s.brunch), lunch, dinner]) {
        await expect(tile.getByTestId("cell-warning")).toBeVisible()
        await expect(tile.getByTestId("cell-kept")).toHaveCount(0)
      }
      await expect(dayHeader(page, s).getByTestId("day-warning")).toBeVisible()
      await expect(count).toHaveText("3 plates need attention")
    } finally {
      await s.cleanup()
    }
  })
})

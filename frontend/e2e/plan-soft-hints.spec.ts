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

// A hand edit that goes against a preference says so without stopping the
// user. The test seeds its own dinner slot in its own future window with one
// dish as the dinner of three days (the default limit of
// `plan.max_dish_meals_per_week`), then adds it to a fourth day from the
// picker.

async function setup() {
  const tag = uid()
  const { start, days } = await futureWindow()
  const dinner = await seedSlot(`slot.en-dinner-${tag}`, "Moon", 99951)
  const base = await seedLeafFood({
    name: `Lentils ${tag}`,
    kcal_100g: 120,
    protein_100g: 30,
    fat_100g: 1,
    carbs_100g: 10,
  })
  const stew = await seedComposedFood({
    // A leading digit sorts first, so the picker's list shows it.
    name: `0 Stew ${tag}`,
    role: "main",
    reference_portions: 1,
    children: [
      { child_id: base.id, amount: 300, unit: "g", grams: 300, sort_order: 0 },
    ],
  })

  const ctx = await apiRequest.newContext({ baseURL: API })
  for (const date of days.slice(1, 4)) {
    const res = await ctx.post("/api/plates", {
      data: {
        date,
        slot_id: dinner.id,
        eaters: 1,
        components: [{ food_id: stew.id, portions: 1 }],
      },
    })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await ctx.dispose()

  return {
    start,
    days,
    dinner: dinner.id,
    stew: stew.name,
    cleanup: async () => {
      await cleanupSlot(dinner.id)
      await cleanupFood(stew.id)
      await cleanupFood(base.id)
    },
  }
}

test.describe("soft hints", () => {
  test("a dish over the weekly limit: the toast names it, its meals carry a hint mark, and keeping it in the plate sheet calms them", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const meals = s.days.slice(1, 5).map((d) => planCell(page, d, s.dinner))
      // Three meals are within the limit: no hint yet.
      await expect(meals[0]).toContainText(s.stew)
      await expect(page.getByTestId("cell-hint")).toHaveCount(0)

      // The fourth, from the picker.
      const fourth = meals[3]
      await expect(fourth).toContainText("Choose a dish")
      await fourth.hover()
      await fourth.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
      const created = page.waitForResponse(
        (r) =>
          r.url().endsWith("/api/plates") && r.request().method() === "POST"
      )
      await page
        .getByTestId("picker")
        .getByTestId("picker-row")
        .filter({ hasText: s.stew })
        .click()
      await created
      await expect(fourth).toContainText(s.stew)

      // The normal Undo toast names the hint; it is no notice to answer.
      const hint = `${s.stew} is the main dish of 4 meals this week; your limit is 3.`
      const toast = page.getByTestId("edit-hint")
      await expect(toast).toContainText(`Hint: ${hint}`)
      await expect(toast.getByRole("button", { name: "Undo" })).toBeVisible()
      await expect(page.getByTestId("edit-notice")).toHaveCount(0)

      // Each meal of the dish carries the hint mark, none is outlined, and
      // nothing needs attention.
      for (const tile of meals) {
        await expect(tile.getByTestId("cell-hint")).toHaveAccessibleName(
          `Hint ${hint}`
        )
        await expect(tile.getByTestId("cell-warning")).toHaveCount(0)
        await expect(tile).not.toHaveAttribute("data-edit-notice")
      }
      await expect(page.getByTestId("plan-warnings")).toHaveCount(0)

      // The plate sheet explains it and keeps it.
      const sheet = await openCellSheet(page, s.days[2], s.dinner)
      const row = sheet.getByTestId("sheet-hint")
      await expect(row).toContainText(hint)
      const accepted = page.waitForResponse(
        (r) => r.url().includes("/api/plan/issues/accept") && r.ok()
      )
      await row.getByRole("button", { name: "Keep it" }).click()
      await accepted
      await expect(row).toContainText("Kept on purpose")
      await expect(
        row.getByRole("button", { name: "Don't keep" })
      ).toBeVisible()
      await page.keyboard.press("Escape")
      await expect(sheet).toHaveCount(0)

      // Kept: the marks are gone, also after a reload, and the week summary
      // still has the hint.
      await expect(page.getByTestId("cell-hint")).toHaveCount(0)
      await page.reload()
      await expect(meals[3]).toContainText(s.stew)
      await expect(page.getByTestId("cell-hint")).toHaveCount(0)
      const week = page.getByTestId("soft-hints")
      await expect(week).toContainText("1 kept hint")
      await week.click()
      const listed = page
        .getByTestId("soft-hint-list")
        .getByTestId("hint")
        .filter({ hasText: hint })
      await expect(listed).toContainText("Kept on purpose")

      // Taken back there, the meals carry their mark again.
      const unaccepted = page.waitForResponse(
        (r) => r.url().includes("/api/plan/issues/unaccept") && r.ok()
      )
      await listed.getByRole("button", { name: "Don't keep" }).click()
      await unaccepted
      for (const tile of meals) {
        await expect(tile.getByTestId("cell-hint")).toBeVisible()
      }
    } finally {
      await s.cleanup()
    }
  })
})

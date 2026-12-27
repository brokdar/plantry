import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  futureWindow,
  planCell,
  seedComposedFood,
  seedLeafFood,
  seedSlot,
  test,
  uid,
} from "./helpers"

// A day that takes longer in the kitchen than the user has says so (KIT-1).
// The test sets 20 kitchen minutes, adds a dish with 45 minutes of
// preparation and 30 of cooking by hand, then lets the minutes count the
// cooking time too. It changes the kitchen, so it runs in `global-settings`.

test("a dish over the kitchen minutes: the toast names it, the day and the meal carry a hint, and the hint follows what the minutes count", async ({
  page,
}) => {
  const tag = uid()
  const ctx = await apiRequest.newContext({ baseURL: API })
  const before = (await (await ctx.get("/api/kitchen")).json()) as Record<
    string,
    unknown
  >
  const kitchen = (patch: Record<string, unknown>) =>
    ctx.put("/api/kitchen", {
      data: {
        minutes_weekday: before.minutes_weekday,
        minutes_weekend: before.minutes_weekend,
        minutes_count: before.minutes_count,
        skill: before.skill,
        equipment: before.equipment,
        heat: before.heat,
        ...patch,
      },
    })
  const { start, days } = await futureWindow()
  const dinner = await seedSlot(`slot.en-dinner-${tag}`, "Moon", 99952)
  const base = await seedLeafFood({
    name: `Lentils ${tag}`,
    kcal_100g: 120,
    protein_100g: 30,
    fat_100g: 1,
    carbs_100g: 10,
  })
  const roast = await seedComposedFood({
    // A leading digit sorts first, so the picker's list shows it.
    name: `0 Roast ${tag}`,
    role: "main",
    reference_portions: 1,
    prep_minutes: 45,
    cook_minutes: 30,
    children: [
      { child_id: base.id, amount: 300, unit: "g", grams: 300, sort_order: 0 },
    ],
  })
  try {
    // The same on every day of the week.
    const set = await kitchen({
      minutes_weekday: 20,
      minutes_weekend: 20,
      minutes_count: "preparation",
    })
    expect(set.ok(), await set.text()).toBeTruthy()

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`/plan?start=${start}`)
    const date = days[2]
    const tile = planCell(page, date, dinner.id)
    const day = page.locator(`[data-testid="day-header"][data-date="${date}"]`)
    await expect(tile).toContainText("Choose a dish")
    await expect(day.getByTestId("day-hint")).toHaveCount(0)

    await tile.hover()
    await tile.getByTestId("tile-menu").click()
    await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
    const row = page
      .getByTestId("picker")
      .getByTestId("picker-row")
      .filter({ hasText: roast.name })
    // The row tells the preparation from the cooking.
    await expect(row).toContainText("45 min prep · 30 min cooking")
    const created = page.waitForResponse(
      (r) => r.url().endsWith("/api/plates") && r.request().method() === "POST"
    )
    await row.click()
    await created
    await expect(tile).toContainText(roast.name)

    // The Undo toast names the hint; the day and the meal carry its mark.
    const prep = "45 minutes of preparation, your limit is 20."
    await expect(page.getByTestId("edit-hint")).toContainText(prep)
    await expect(day.getByTestId("day-hint")).toBeVisible()
    await expect(tile.getByTestId("cell-hint")).toHaveAccessibleName(
      `Hint ${prep}`
    )
    await expect(tile.getByTestId("cell-warning")).toHaveCount(0)

    // The minutes count the cooking time too: the hint says so.
    await page.goto("/settings/kitchen")
    const saved = page.waitForResponse(
      (r) => r.url().endsWith("/api/kitchen") && r.request().method() === "PUT"
    )
    await page.getByTestId("option-kitchen-minutes-count-total").click()
    expect((await saved).ok()).toBeTruthy()
    await page.goto(`/plan?start=${start}`)
    await expect(tile.getByTestId("cell-hint")).toHaveAccessibleName(
      "Hint 75 minutes of preparation and cooking, your limit is 20."
    )
  } finally {
    await kitchen({})
    await ctx.dispose()
    await cleanupSlot(dinner.id)
    await cleanupFood(roast.id)
    await cleanupFood(base.id)
  }
})

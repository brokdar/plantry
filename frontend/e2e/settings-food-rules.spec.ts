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
  seedPlateWithComponent,
  seedSlot,
  test,
  uid,
} from "./helpers"

// The standing food rules are read by every plan, so this runs in the
// global-settings project and puts the list back.
test("a food rule written on a phone holds after a reload, marks the meal that breaks it and can be removed", async ({
  page,
}) => {
  const tag = uid()
  const { start, days } = await futureWindow()
  const slot = await seedSlot(`slot.fr-supper-${tag}`, "Moon", 99942)
  const kohlrabi = await seedLeafFood({
    name: `Kohlrabi ${tag}`,
    kcal_100g: 25,
    protein_100g: 2,
    fat_100g: 0,
    carbs_100g: 4,
  })
  const bake = await seedComposedFood({
    name: `Bake ${tag}`,
    role: "main",
    reference_portions: 1,
    children: [
      {
        child_id: kohlrabi.id,
        amount: 300,
        unit: "g",
        grams: 300,
        sort_order: 0,
      },
    ],
  })
  await seedPlateWithComponent(days[2]!, slot.id, {
    food_id: bake.id,
    portions: 1,
  })
  const ctx = await apiRequest.newContext({ baseURL: API })
  const before = (await (await ctx.get("/api/food-rules")).json()) as object
  const saved = () =>
    page.waitForResponse(
      (r) =>
        r.url().endsWith("/api/food-rules") &&
        r.request().method() === "PUT" &&
        r.ok()
    )
  const weekday = new Date(`${days[2]}T00:00:00Z`).toLocaleDateString("en", {
    weekday: "long",
    timeZone: "UTC",
  })
  const sentence = `Never Kohlrabi ${tag} on ${weekday}s`

  try {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto("/settings/taste")
    await page.getByRole("button", { name: "Add a rule" }).click()
    const form = page.getByTestId("food-rule-form")
    await form.getByText("Dish or ingredient").click()
    await form
      .getByRole("textbox", { name: "Dish or ingredient" })
      .fill(`Kohlrabi ${tag}`)
    await form.getByRole("button", { name: weekday }).click()
    await expect(form.getByTestId("food-rule-preview")).toHaveText(sentence)
    const added = saved()
    await form.getByRole("button", { name: "Save" }).click()
    await added

    await page.reload()
    const row = page.getByTestId("food-rule").filter({ hasText: sentence })
    await expect(row).toContainText("Matches 1 of your recipes")

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`/plan?start=${start}`)
    await expect(
      planCell(page, days[2]!, slot.id).getByTestId("cell-warning")
    ).toBeVisible()
    const sheet = await openCellSheet(page, days[2]!, slot.id)
    await expect(sheet.getByTestId("sheet-issues")).toContainText(
      `Bake ${tag} doesn't fit your food rule`
    )

    await page.goto("/settings/taste")
    const removed = saved()
    await row.getByRole("button", { name: `Remove ${sentence}` }).click()
    await removed
    await expect(row).toHaveCount(0)
    await page.goto(`/plan?start=${start}`)
    await expect(planCell(page, days[2]!, slot.id)).toContainText(`Bake ${tag}`)
    await expect(
      planCell(page, days[2]!, slot.id).getByTestId("cell-warning")
    ).toHaveCount(0)
  } finally {
    await ctx.put("/api/food-rules", { data: before })
    await ctx.dispose()
    await cleanupSlot(slot.id)
    await cleanupFood(bake.id)
    await cleanupFood(kohlrabi.id)
  }
})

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
  seedPlateWithComponent,
  seedSlot,
  test,
  uid,
} from "./helpers"

// The cooking preferences: the days a household cooks on and the minutes of
// each, cooking days per week, how often a dish may be on one day, which meals
// take leftovers and which eat one dish for several days. They change the plan check of every window, so the
// spec runs in `global-settings`.

const DAYS = [
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
  "Sunday",
]

test("every cooking preference is kept, and the open plan follows without a reload", async ({
  page,
}) => {
  const tag = uid()
  const ctx = await apiRequest.newContext({ baseURL: API })
  const before = (await (await ctx.get("/api/kitchen")).json()) as Record<
    string,
    unknown
  >
  const { start, days } = await futureWindow()
  const date = days[2]!
  const weekday = DAYS[(new Date(`${date}T12:00:00`).getDay() + 6) % 7]!
  const lunch = await seedSlot(`slot.en-lunch-${tag}`, "Sun", 99951)
  const dinner = await seedSlot(`slot.en-dinner-${tag}`, "Moon", 99952)
  const base = await seedLeafFood({ name: `Lentils ${tag}`, kcal_100g: 120 })
  const stew = await seedComposedFood({
    name: `Stew ${tag}`,
    role: "main",
    prep_minutes: 10,
    cook_minutes: 30,
    children: [
      { child_id: base.id, amount: 300, unit: "g", grams: 300, sort_order: 0 },
    ],
  })
  const saved = (path: string) =>
    page.waitForResponse(
      (r) => r.url().includes(path) && r.request().method() === "PUT" && r.ok()
    )
  try {
    for (const slot of [lunch, dinner])
      await seedPlateWithComponent(date, slot.id, {
        food_id: stew.id,
        portions: 1,
      })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`/plan?start=${start}`)
    const tile = planCell(page, date, dinner.id)
    await expect(tile).toContainText(stew.name)
    await expect(tile.getByTestId("cell-hint")).toHaveCount(0)
    await page.evaluate(() => {
      document.documentElement.dataset.sameLoad = "yes"
    })

    // Settings → Cooking & variety.
    await page
      .getByRole("link", { name: "Settings", exact: true })
      .first()
      .click()
    await page.getByTestId("settings-nav-cooking").click()
    const once = saved("max_dish_meals_per_day")
    await page.getByTestId("option-day-dish-1").click()
    await once
    const three = page.getByRole("group", { name: "Cooking days per week" })
    // Quick presses count on from each other.
    for (let limit = 7; limit > 3; limit--)
      await three.getByRole("button", { name: /^Decrease/ }).click()
    await expect(three).toContainText("3")
    const takes = page.locator(`#takes-leftovers-${dinner.id}`)
    const lunchDays = page.getByTestId(`same-dish-days-${lunch.id}`)
    const dinnerDays = page.getByTestId(`same-dish-days-${dinner.id}`)
    for (const [slot, days, option] of [
      [lunch, lunchDays, "4 days"],
      [dinner, dinnerDays, "3 days"],
    ] as const) {
      const run = saved(`/api/settings/slots/${slot.id}`)
      await days.click()
      await page.getByRole("option", { name: option }).click()
      await run
    }
    // Without leftovers the dinner's days go too: said, and undone together.
    const off = saved(`/api/settings/slots/${dinner.id}`)
    await takes.click()
    await off
    const gone = page.getByText(/: no longer the same dish 3 days in a row/)
    await expect(gone).toBeVisible()
    await expect(dinnerDays).toBeDisabled()
    await expect(dinnerDays).toContainText("Plantry decides")
    const back = saved(`/api/settings/slots/${dinner.id}`)
    await page.getByRole("button", { name: "Undo" }).click()
    await back
    await expect(takes).toBeChecked()
    await expect(dinnerDays).toContainText("3 days")
    const fresh = saved(`/api/settings/slots/${dinner.id}`)
    await takes.click()
    await fresh
    await expect(page.getByTestId("takes-leftovers-conflict")).toContainText(
      'but "Cooking days per week" is 3'
    )

    // Settings → Kitchen: every day but the plates' one and three others.
    await page.getByTestId("settings-nav-kitchen").click()
    const others = DAYS.filter((d) => d !== weekday)
    for (const name of [weekday, ...others.slice(0, 3)]) {
      const off = saved("/api/kitchen")
      await page.getByRole("checkbox", { name }).click()
      await off
    }
    const [first] = others.slice(3)
    const open = saved("/api/kitchen")
    await page.getByTestId("kitchen-minutes-mode").click()
    await open
    const time = page.getByRole("combobox", { name: first, exact: true })
    await time.click()
    const ninety = saved("/api/kitchen")
    await page.getByRole("option", { name: "90 min" }).click()
    await ninety

    // Back to the plan that was open, in the same page load.
    while (!page.url().includes("/plan?")) await page.goBack()
    await expect(tile.getByTestId("cell-hint")).toHaveAccessibleName(
      new RegExp(`${stew.name} is on 2 meals of this day; your limit is 1`)
    )
    await expect(tile.getByTestId("cell-warning")).toBeVisible()
    await expect(page.locator("html")).toHaveAttribute("data-same-load", "yes")

    await page.goto("/settings/kitchen")
    for (const name of DAYS)
      await expect(page.getByRole("checkbox", { name })).toBeChecked({
        checked: others.slice(3).includes(name),
      })
    await expect(time).toContainText("90 min")
    await page.goto("/settings/cooking")
    await expect(three).toContainText("3")
    await expect(page.getByRole("radio", { name: "Once" })).toBeChecked()
    await expect(takes).not.toBeChecked()
    await expect(lunchDays).toContainText("4 days")
    await expect(dinnerDays).toBeDisabled()
    // Three days are left to cook on, so the limit of three does nothing.
    await expect(page.getByTestId("week-days-conflict")).toContainText(
      "You only have 3 cooking days anyway"
    )
  } finally {
    await ctx.put("/api/kitchen", { data: before })
    await ctx.delete("/api/settings/plan.max_cook_days_per_week")
    await ctx.delete("/api/settings/plan.max_dish_meals_per_day")
    await ctx.dispose()
    await cleanupSlot(lunch.id)
    await cleanupSlot(dinner.id)
    await cleanupFood(stew.id)
    await cleanupFood(base.id)
  }
})

test("the cooking settings fit a phone without sideways scroll, with touch-size days", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  for (const section of ["kitchen", "cooking"]) {
    await page.goto(`/settings/${section}`)
    await expect(page.getByTestId(`settings-section-${section}`)).toBeVisible()
    await expect(page.getByRole("status").first()).toBeAttached()
    if (section === "kitchen") {
      const box = await page
        .locator("label", {
          has: page.getByRole("checkbox", { name: "Monday" }),
        })
        .boundingBox()
      expect(box!.width).toBeGreaterThanOrEqual(44)
      expect(box!.height).toBeGreaterThanOrEqual(44)
    }
    await expect
      .poll(() =>
        page.evaluate(
          () => document.documentElement.scrollWidth - window.innerWidth
        )
      )
      .toBeLessThanOrEqual(0)
  }
})

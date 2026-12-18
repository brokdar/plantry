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

// Plan redesign D13, D14: the tile's ⋯ menu. Two dinners (A on day 1, B on
// day 2) and an empty dinner on day 3. Moving A onto B through the target
// grid swaps them and Undo swaps them back; "Choose a dish" on the empty
// dinner places a recipe from the picker and Undo takes it away again;
// pinning from the menu shows the padlock.

async function setup() {
  const tag = uid()
  const { start, days } = await futureWindow()
  const dinner = await seedSlot(`slot.tm-dinner-${tag}`, "Moon", 99950)
  const base = await seedLeafFood({
    name: `Beans ${tag}`,
    kcal_100g: 120,
    protein_100g: 30,
    fat_100g: 1,
    carbs_100g: 10,
  })
  const recipe = (name: string, grams: number) =>
    seedComposedFood({
      // A leading digit sorts first, so the picker's list (by name, then
      // most protein) shows it.
      name: `0 ${name} ${tag}`,
      role: "main",
      reference_portions: 1,
      children: [
        { child_id: base.id, amount: grams, unit: "g", grams, sort_order: 0 },
      ],
    })
  const a = await recipe("Alpha", 300)
  const b = await recipe("Beta", 250)
  const c = await recipe("Gamma", 900)

  const ctx = await apiRequest.newContext({ baseURL: API })
  for (const [date, food] of [
    [days[1], a.id],
    [days[2], b.id],
  ] as const) {
    const res = await ctx.post("/api/plates", {
      data: {
        date,
        slot_id: dinner.id,
        eaters: 1,
        components: [{ food_id: food, portions: 1 }],
      },
    })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await ctx.dispose()

  return {
    start,
    days,
    dinner: dinner.id,
    a: a.name,
    b: b.name,
    c: c.name,
    cleanup: async () => {
      await cleanupSlot(dinner.id)
      for (const f of [a, b, c, base]) await cleanupFood(f.id)
    },
  }
}

test.describe("tile menu", () => {
  test("moving onto a taken dinner swaps the two meals, Undo swaps them back", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const one = planCell(page, s.days[1], s.dinner)
      const two = planCell(page, s.days[2], s.dinner)
      await expect(one).toContainText(s.a)
      await expect(two).toContainText(s.b)

      await one.hover()
      await one.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Move to …" }).click()
      const grid = page.getByTestId("target-dialog")
      await grid.locator(`[data-target-key="${s.days[2]}|${s.dinner}"]`).click()
      await expect(grid).toBeHidden()
      await expect(one).toContainText(s.b)
      await expect(two).toContainText(s.a)

      await page.getByRole("button", { name: "Undo" }).click()
      await expect(one).toContainText(s.a)
      await expect(two).toContainText(s.b)
    } finally {
      await s.cleanup()
    }
  })

  test("choose a dish on an empty dinner places it from the picker, Undo takes it away", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const three = planCell(page, s.days[3], s.dinner)
      await expect(three).toContainText("Choose a dish")

      await three.hover()
      await three.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
      const picker = page.getByTestId("picker")
      await expect(
        picker.getByRole("button", { name: "More protein" })
      ).toHaveAttribute("aria-pressed", "true")
      // Gamma has the most protein of the three.
      const row = picker.getByTestId("picker-row").filter({ hasText: s.c })
      await expect(row).toContainText("% of target")
      await row.click()
      await expect(picker).toBeHidden()
      await expect(three).toContainText(s.c)

      await page.getByRole("button", { name: "Undo" }).click()
      await expect(three).toContainText("Choose a dish")
    } finally {
      await s.cleanup()
    }
  })

  test("pin from the menu shows the padlock, unpin takes it away", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const one = planCell(page, s.days[1], s.dinner)
      await expect(one).toContainText(s.a)
      // A user's own plate starts pinned (D2): unpin, then pin again.
      await expect(one.getByTestId("cell-padlock")).toBeVisible()
      await one.hover()
      await one.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Unpin" }).click()
      await expect(one.getByTestId("cell-padlock")).toHaveCount(0)

      await one.hover()
      await one.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Pin", exact: true }).click()
      await expect(one.getByTestId("cell-padlock")).toBeVisible()
    } finally {
      await s.cleanup()
    }
  })
})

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
// pinning from the menu shows the padlock. A not-eating dinner on day 4
// takes a dish through the menu, and the keyboard opens the menu and gets
// focus back.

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

  test("a not-eating dinner takes a dish from the menu; one Undo brings back the dish and the note", async ({
    page,
  }) => {
    const s = await setup()
    try {
      const ctx = await apiRequest.newContext({ baseURL: API })
      const res = await ctx.put(`/api/availability/${s.days[4]}/${s.dinner}`, {
        data: { mode: "none", note: "Dinner at the lake" },
      })
      expect(res.ok(), await res.text()).toBeTruthy()
      await ctx.dispose()
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const four = planCell(page, s.days[4], s.dinner)
      await expect(four).toHaveAttribute("data-cell-mode", "none")
      await expect(four).toContainText("Dinner at the lake")

      // The server places nothing on a not-eating cell: the menu plans it
      // first, then the picker places the dish.
      await four.hover()
      await four.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
      const picker = page.getByTestId("picker")
      await picker.getByTestId("picker-row").filter({ hasText: s.c }).click()
      await expect(picker).toBeHidden()
      await expect(four).toContainText(s.c)
      await expect(four).toHaveAttribute("data-cell-mode", "plan")

      await page.getByRole("button", { name: "Undo" }).click()
      await expect(four).toHaveAttribute("data-cell-mode", "none")
      await expect(four).toContainText("Dinner at the lake")

      // Closing the picker without a pick leaves the cell as it was.
      await four.hover()
      await four.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Choose a dish …" }).click()
      await expect(picker).toBeVisible()
      await page.keyboard.press("Escape")
      await expect(picker).toBeHidden()
      await expect(four).toHaveAttribute("data-cell-mode", "none")
      await expect(four).toContainText("Dinner at the lake")

      // "Plan it after all" has its own Undo.
      await four.hover()
      await four.getByTestId("tile-menu").click()
      await page.getByRole("menuitem", { name: "Plan it after all" }).click()
      await expect(four).toHaveAttribute("data-cell-mode", "plan")
      await page
        .getByRole("listitem")
        .filter({ hasText: "Planned again" })
        .getByRole("button", { name: "Undo" })
        .click()
      await expect(four).toHaveAttribute("data-cell-mode", "none")
      await expect(four).toContainText("Dinner at the lake")
    } finally {
      await s.cleanup()
    }
  })

  test("the keyboard opens the menu, and focus returns to the tile after the menu and its overlays", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const one = planCell(page, s.days[1], s.dinner)
      const tile = one.locator("[data-cell-focus]")
      await expect(one).toContainText(s.a)
      const menu = page.getByTestId("tile-menu-content")

      for (const key of ["Shift+F10", "ContextMenu"]) {
        await tile.focus()
        await page.keyboard.press(key)
        await expect(menu).toBeVisible()
        await page.keyboard.press("Escape")
        await expect(menu).toBeHidden()
        await expect(tile).toBeFocused()
      }

      // An overlay opened from the menu gives focus back to the tile too.
      await tile.focus()
      await page.keyboard.press("Shift+F10")
      await page.getByRole("menuitem", { name: "Move to …" }).click()
      const grid = page.getByTestId("target-dialog")
      await expect(grid).toBeVisible()
      await page.keyboard.press("Escape")
      await expect(grid).toBeHidden()
      await expect(tile).toBeFocused()

      await tile.focus()
      await page.keyboard.press("Shift+F10")
      await page.getByRole("menuitem", { name: "Something else …" }).click()
      const picker = page.getByTestId("picker")
      await expect(picker).toBeVisible()
      await page.keyboard.press("Escape")
      await expect(picker).toBeHidden()
      await expect(tile).toBeFocused()

      await tile.focus()
      await page.keyboard.press("Shift+F10")
      await page.getByRole("menuitem", { name: "Save as routine" }).click()
      const routine = page.getByTestId("routine-dialog")
      await expect(routine).toBeVisible()
      await page.keyboard.press("Escape")
      await expect(routine).toBeHidden()
      await expect(tile).toBeFocused()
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

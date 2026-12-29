import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  openCellSheet,
  planCell,
  seedComposedFood,
  seedLeafFood,
  seedPlateWithComponent,
  seedSlot,
  test,
  uid,
} from "./helpers"

async function setAllergies(dietary_restrictions: string[]) {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const profile = await (await ctx.get("/api/profile")).json()
  const res = await ctx.put("/api/profile", {
    data: { ...profile, dietary_restrictions },
  })
  expect(res.ok(), await res.text()).toBeTruthy()
  await ctx.dispose()
}

/** The last day of the week the plan opens on. */
async function lastDay(): Promise<string> {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const { window } = await (await ctx.get("/api/plan")).json()
  await ctx.dispose()
  return window.end
}

test.afterEach(() => setAllergies([]))

test("what the user sets on an ingredient warns in the week, until it is taken back", async ({
  page,
}) => {
  await setAllergies(["celery"])
  const tag = uid()
  // Its name shows no allergen.
  const sauce = await seedLeafFood({ name: `Ketchup ${tag}`, kcal_100g: 100 })
  const dish = await seedComposedFood({
    name: `Burger ${tag}`,
    role: "main",
    children: [
      { child_id: sauce.id, amount: 50, unit: "g", grams: 50, sort_order: 0 },
    ],
  })
  const slot = await seedSlot(`Allergens ${tag}`, "Utensils", 90)
  const day = await lastDay()
  await seedPlateWithComponent(day, slot.id, { food_id: dish.id, portions: 1 })
  try {
    const cell = planCell(page, day, slot.id)
    const nav = page.getByRole("navigation")
    // Every step moves inside the app: a reload would hide a stale view.
    const openWeek = () =>
      nav.getByRole("link", { name: "Plan", exact: true }).click()
    const saveCelery = async (choice: string) => {
      await page.getByRole("combobox", { name: "celery" }).click()
      await page.getByRole("option", { name: choice, exact: true }).click()
      const saved = page.waitForResponse((r) =>
        r.url().includes(`/api/foods/${sauce.id}/allergens`)
      )
      await page.getByRole("button", { name: "Save", exact: true }).click()
      expect((await saved).status()).toBe(200)
      await expect(page.getByTestId("ingredients-table")).toBeVisible()
    }

    await page.goto("/plan")
    await expect(cell).toContainText(dish.name)
    await expect(cell.getByTestId("cell-warning")).toHaveCount(0)

    await nav.getByRole("link", { name: "Recipes", exact: true }).click()
    await page.getByRole("link", { name: "Ingredients", exact: true }).click()
    await page.getByTestId("ingredients-search").fill(sauce.name)
    await page.getByRole("link", { name: sauce.name }).click()
    await expect(
      page.getByRole("combobox", { name: "celery" })
    ).toHaveAccessibleDescription("Nothing found in the name")
    await saveCelery("Contains")

    await openWeek()
    await expect(cell.getByTestId("cell-warning")).toBeVisible()
    const sheet = await openCellSheet(page, day, slot.id)
    await expect(sheet.getByTestId("sheet-issues")).toContainText(
      `Contains ${sauce.name}; you listed celery under allergies.`
    )

    // From the warning over the recipe to the ingredient that brings it.
    await sheet.getByTestId("detail-open-recipe").click()
    const line = page.getByTestId("recipe-allergens")
    await expect(line).toHaveText(`Contains celery (${sauce.name})`)
    await line.getByRole("link", { name: sauce.name }).click()
    await saveCelery("Automatic")

    await openWeek()
    await expect(cell).toContainText(dish.name)
    await expect(cell.getByTestId("cell-warning")).toHaveCount(0)
  } finally {
    await cleanupSlot(slot.id)
    await cleanupFood(dish.id)
    await cleanupFood(sauce.id)
  }
})

test("the labels to check are listed, answered from the list, and gone after it", async ({
  page,
}) => {
  await setAllergies(["celery", "milk"])
  const tag = uid()
  const sauce = await seedLeafFood({ name: `Ketchup ${tag}`, kcal_100g: 100 })
  const dish = await seedComposedFood({
    name: `Burger ${tag}`,
    role: "main",
    children: [
      { child_id: sauce.id, amount: 50, unit: "g", grams: 50, sort_order: 0 },
    ],
  })
  try {
    const nav = page.getByRole("navigation")
    await page.goto("/settings/household")
    const line = page.getByTestId("label-checks")
    // Another spec's recipes may add to the count.
    await expect(line).toContainText("could contain celery")
    await line.click()
    const sheet = page.getByTestId("label-checks-sheet")
    const row = sheet.getByRole("listitem").filter({ hasText: sauce.name })
    await expect(row).toContainText(`In ${dish.name}`)

    const answer = async (name: string) => {
      const saved = page.waitForResponse((r) =>
        r.url().includes(`/api/foods/${sauce.id}/allergens`)
      )
      await row.getByRole("button", { name, exact: true }).click()
      expect((await saved).status()).toBe(200)
    }
    const contains = row.getByRole("button", { name: "Contains", exact: true })
    const not = row.getByRole("button", { name: "Doesn't contain" })
    await answer("Doesn't contain")
    await expect(not).toHaveAttribute("aria-pressed", "true")
    // Taken back: the recipe still asks for the label.
    await answer("Doesn't contain")
    await expect(not).toHaveAttribute("aria-pressed", "false")
    await sheet.getByRole("button", { name: "Close" }).click()
    await expect(sheet).toHaveCount(0)

    const openRecipe = async () => {
      await nav.getByRole("link", { name: "Recipes", exact: true }).click()
      await page.getByRole("link", { name: dish.name }).first().click()
      await expect(
        page.getByRole("heading", { level: 1, name: dish.name })
      ).toBeVisible()
    }
    await openRecipe()
    await expect(page.getByTestId("recipe-label-checks")).toHaveText(
      `Check the label: ${sauce.name} (celery)`
    )

    await page.goto("/settings/household")
    await line.click()
    await answer("Contains")
    await expect(contains).toHaveAttribute("aria-pressed", "true")
    await sheet.getByRole("button", { name: "Close" }).click()

    await openRecipe()
    await expect(page.getByTestId("recipe-allergens")).toHaveText(
      `Contains celery (${sauce.name})`
    )
    await expect(page.getByTestId("recipe-label-checks")).toHaveCount(0)
  } finally {
    await cleanupFood(dish.id)
    await cleanupFood(sauce.id)
  }
})

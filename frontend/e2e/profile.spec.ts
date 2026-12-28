import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  futureWindow,
  seedLeafFood,
  seedPlateWithComponent,
  seedSlot,
  test,
  uid,
} from "./helpers"

async function resetProfile() {
  const ctx = await apiRequest.newContext({ baseURL: API })
  await ctx.put("/api/profile", {
    data: {
      kcal_target: null,
      protein_pct: null,
      fat_pct: null,
      carbs_pct: null,
      goal: "maintain",
      weight_kg: null,
      height_cm: null,
      birth_year: null,
      sex: null,
      activity_level: null,
      protein_g_per_kg: null,
      dietary_restrictions: [],
      system_prompt: null,
      locale: "en",
    },
  })
  await ctx.dispose()
}

async function getProfile() {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.get("/api/profile")
  const body = await res.json()
  await ctx.dispose()
  return body as {
    kcal_target: number | null
    protein_pct: number | null
    fat_pct: number | null
    carbs_pct: number | null
    goal: string
    dietary_restrictions: string[]
    locale: string
  }
}

const isProfilePut = (r: { url(): string; request(): { method(): string } }) =>
  r.url().includes("/api/profile") && r.request().method() === "PUT"

test.describe("Profile settings (You & household)", () => {
  test.beforeEach(async () => {
    await resetProfile()
  })
  test.afterEach(async () => {
    await resetProfile()
  })

  test("goal and daily target are one decision: the suggestion is offered, never forced", async ({
    page,
  }) => {
    await page.goto("/settings/household")
    // The old preset cards are gone; the goal is the profile's goal.
    await expect(page.getByRole("radio", { name: /^Cut/ })).toHaveCount(0)

    let saved = page.waitForResponse(isProfilePut)
    await page.getByText("Lose weight", { exact: true }).click()
    expect((await saved).status()).toBe(200)
    expect((await getProfile()).goal).toBe("lose")

    const target = page.getByLabel(/^Daily kcal target/)
    saved = page.waitForResponse(isProfilePut)
    await target.fill("2000")
    await target.press("Enter")
    await saved
    await expect(
      page.getByText(/^Plantry aims for 2000 kcal a day\./)
    ).toBeVisible()

    // Body data turns the estimate into a suggestion beside the typed target.
    for (const [label, value] of [
      [/^Weight/, "80"],
      [/^Height/, "180"],
      [/^Birth year/, String(new Date().getFullYear() - 40)],
    ] as const) {
      saved = page.waitForResponse(isProfilePut)
      await page.getByLabel(label).fill(value)
      await page.getByLabel(label).press("Enter")
      await saved
    }
    saved = page.waitForResponse(isProfilePut)
    await page.getByText("Male", { exact: true }).click()
    await saved
    saved = page.waitForResponse(isProfilePut)
    await page.getByText("Often on my feet", { exact: true }).click()
    await saved

    await expect(
      page.getByText("Suggested for your goal: 2,270 kcal")
    ).toBeVisible()
    await expect(target).toHaveValue("2000")
    expect((await getProfile()).kcal_target).toBe(2000)

    saved = page.waitForResponse(isProfilePut)
    await page.getByRole("button", { name: "Use this" }).click()
    await saved
    await expect(target).toHaveValue("2270")
    expect((await getProfile()).kcal_target).toBe(2270)

    // With a weight, protein is one g/kg field with the goal's default shown.
    await expect(page.getByLabel(/^Protein %/)).toHaveCount(0)
    await expect(
      page.getByText(/Empty uses 1\.6 g\/kg for your goal: about 128 g a day/)
    ).toBeVisible()
  })

  test("an invalid macro sum shows an error and is not saved", async ({
    page,
  }) => {
    await page.goto("/settings/household")
    const protein = page.getByLabel(/^Protein %/)
    const saved = page.waitForResponse(isProfilePut)
    await protein.fill("60")
    await protein.press("Enter")
    await saved

    let puts = 0
    page.on("request", (r) => {
      if (r.url().includes("/api/profile") && r.method() === "PUT") puts++
    })
    await page.getByText("Fat and carbs (optional)").click()
    await page.getByLabel(/^Fat %/).fill("50")
    await page.getByLabel(/^Fat %/).press("Enter")

    await expect(
      page.getByText("Protein, fat and carbs add up to more than 100 %.")
    ).toBeVisible()
    expect(puts).toBe(0)
    expect((await getProfile()).fat_pct).toBeNull()
  })

  test("the allergy chip editor adds and removes tags", async ({ page }) => {
    await page.goto("/settings/household")

    const added = page.waitForResponse(isProfilePut)
    await page.getByPlaceholder(/peanuts/i).fill("peanuts")
    await page.keyboard.press("Enter")
    await added
    await expect(page.getByText("peanuts", { exact: true })).toBeVisible()
    await expect(page.getByText("checked as peanuts")).toBeVisible()
    expect((await getProfile()).dietary_restrictions).toEqual(["peanuts"])

    const removed = page.waitForResponse(isProfilePut)
    await page.getByRole("button", { name: /remove peanuts/i }).click()
    await removed
    await expect(page.getByText("peanuts", { exact: true })).toHaveCount(0)
  })

  test("a chip naming no allergen says plans are not checked for it, and Never takes the food", async ({
    page,
  }) => {
    const food = await seedLeafFood({
      name: `Lachs ${uid()}`,
      kcal_100g: 200,
      protein_100g: 20,
      fat_100g: 13,
      carbs_100g: 0,
    })
    try {
      await page.goto("/settings/household")
      const added = page.waitForResponse(isProfilePut)
      await page.getByLabel("Allergies and restrictions").fill("Lachs")
      await page.keyboard.press("Enter")
      await added
      const notice = page.getByTestId("allergies-unchecked")
      await expect(notice).toContainText(
        "“Lachs” names no allergen Plantry knows, so plans are not checked for it."
      )
      await expect(page.getByText(/checked as/)).toHaveCount(0)

      await notice.getByRole("link", { name: /add it to Never/ }).click()
      await expect(page).toHaveURL(/\/settings\/taste$/)
      const saved = page.waitForResponse(
        (r) =>
          r.url().endsWith(`/api/taste/never/${food.id}`) &&
          r.request().method() === "PUT"
      )
      await page.getByLabel("Add a food").fill(food.name)
      await page
        .getByRole("button", { name: `Add ${food.name} to Never` })
        .click()
      expect((await saved).ok()).toBe(true)
      await expect(
        page.getByText(`You never eat ${food.name}.`, { exact: true })
      ).toBeVisible()
    } finally {
      await cleanupFood(food.id)
    }
  })

  // Z5 §17.5: a household of 3.5 buys 3.5 times the amounts, while the
  // daily kcal stay what one person eats.
  test("household_portions 3.5 scales the shopping amounts, not the daily kcal", async () => {
    const tag = uid()
    const ctx = await apiRequest.newContext({ baseURL: API })
    const before = (await (await ctx.get("/api/profile")).json()) as {
      household_portions: number
    }
    const { start, days } = await futureWindow()
    const slot = await seedSlot(`slot.hh-${tag}`, "Moon", 99985)
    const rice = await seedLeafFood({
      name: `Rice ${tag}`,
      kcal_100g: 100,
      protein_100g: 2,
      fat_100g: 1,
      carbs_100g: 20,
    })
    try {
      const put = await ctx.put("/api/profile", {
        data: { household_portions: 3.5 },
      })
      expect(put.ok(), await put.text()).toBeTruthy()

      // The plate takes the household's eaters.
      await seedPlateWithComponent(days[1], slot.id, {
        food_id: rice.id,
        amount: 100,
        unit: "g",
      })

      const list = await ctx.get(
        `/api/shopping-list?from=${start}&to=${days[6]}`
      )
      expect(list.ok(), await list.text()).toBeTruthy()
      const { sections } = (await list.json()) as {
        sections: { items: { food_id: number; total_grams: number }[] }[]
      }
      const item = sections
        .flatMap((s) => s.items)
        .find((i) => i.food_id === rice.id)
      expect(item?.total_grams).toBeCloseTo(350, 5)

      const plan = await ctx.get(`/api/plan?start=${start}`)
      const { days: planDays } = (await plan.json()) as {
        days: { date: string; macros: { kcal: number } }[]
      }
      expect(planDays.find((d) => d.date === days[1])?.macros.kcal).toBeCloseTo(
        100,
        5
      )
    } finally {
      await ctx.put("/api/profile", {
        data: { household_portions: before.household_portions },
      })
      await ctx.delete(`/api/plan?from=${days[1]}&to=${days[1]}`)
      await ctx.dispose()
      await cleanupSlot(slot.id)
      await cleanupFood(rice.id)
    }
  })
})

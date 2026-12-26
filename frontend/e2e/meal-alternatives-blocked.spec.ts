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
  tileMenu,
  uid,
} from "./helpers"

// "Something else" names the dishes a rule keeps out and why. The household
// cooks once a day (the default limit). In the test's own two slots and
// future window: day 0 lunch cooks a Stew batch that day 1 lunch eats, and
// day 1 dinner cooks a Curry. Replacing the Stew on day 0 moves its cook to
// day 1 (the batch's next meal), day 1's second cooking time: every
// replacement breaks the rule, so no dish is listed without it.

async function setup() {
  const tag = uid()
  const { start, days } = await futureWindow()
  const lunch = await seedSlot(`slot.mab-lunch-${tag}`, "Sun", 99960)
  const dinner = await seedSlot(`slot.mab-dinner-${tag}`, "Moon", 99961)
  const base = await seedLeafFood({
    name: `Beans ${tag}`,
    kcal_100g: 120,
    protein_100g: 8,
    fat_100g: 2,
    carbs_100g: 18,
  })
  const recipe = (name: string, portions: number) =>
    seedComposedFood({
      name: `${name} ${tag}`,
      role: "main",
      reference_portions: portions,
      // Over 30 minutes: these dishes stay out of the short "Quicker" list
      // that meal-alternatives.spec.ts reads while this spec runs beside it.
      prep_minutes: 15,
      cook_minutes: 30,
      children: [
        {
          child_id: base.id,
          amount: 250,
          unit: "g",
          grams: 250,
          sort_order: 0,
        },
      ],
    })
  const stew = await recipe("Stew", 2)
  const curry = await recipe("Curry", 1)
  const soup = await recipe("Soup", 1)

  const ctx = await apiRequest.newContext({ baseURL: API })
  async function plate(date: string, slotId: number, component: object) {
    const res = await ctx.post("/api/plates", {
      data: { date, slot_id: slotId, eaters: 1, components: [component] },
    })
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await plate(days[0], lunch.id, { food_id: stew.id, portions: 1 })
  const plan = (await (await ctx.get(`/api/plan?start=${start}`)).json()) as {
    sessions: { id: number; food_id: number }[]
  }
  const session = plan.sessions.find((x) => x.food_id === stew.id)!
  await plate(days[1], lunch.id, {
    food_id: stew.id,
    portions: 1,
    cook_session_id: session.id,
  })
  await plate(days[1], dinner.id, { food_id: curry.id, portions: 1 })
  await ctx.dispose()

  return {
    start,
    days,
    lunch: lunch.id,
    stew: stew.name,
    nextDay: new Date(`${days[1]}T00:00:00Z`).toLocaleDateString("en", {
      weekday: "long",
      timeZone: "UTC",
    }),
    cleanup: async () => {
      await cleanupSlot(lunch.id)
      await cleanupSlot(dinner.id)
      for (const f of [stew, curry, soup, base]) await cleanupFood(f.id)
    },
  }
}

test.describe("meal alternatives a rule blocks", () => {
  test("the picker lists them with the rule; picking one replaces the meal and asks Keep or Undo", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      const cell = planCell(page, s.days[0], s.lunch)
      await expect(cell).toContainText(s.stew)

      const listed = page.waitForResponse(
        (r) => r.url().includes("/api/plan/alternatives") && r.ok()
      )
      await tileMenu(page, s.days[0], s.lunch, "replace")
      await listed
      const picker = page.getByTestId("picker")
      const rule = `${s.nextDay}: 2 cooking occasions on this day; your limit is 1.`

      // No dish without a broken rule: the group says so and is open.
      const group = picker.getByTestId("alt-blocked")
      await expect(group.getByTestId("alt-only-blocked")).toHaveText(
        "Nothing here fits without breaking one of your rules."
      )
      await expect(picker.getByTestId("picker-row")).toHaveCount(0)
      await expect(picker.getByText("No dish fits here.")).toHaveCount(0)
      await expect(
        group.getByRole("button", { name: /^Breaks one of your rules/ })
      ).toHaveAttribute("aria-expanded", "true")
      const dish = group.getByTestId("alt-blocked-row").first()
      await expect(dish).toContainText(rule)

      // Picking it replaces the meal; the edit notice names the same rule.
      const replaced = page.waitForResponse(
        (r) =>
          /\/api\/plates\/\d+\/replace$/.test(new URL(r.url()).pathname) &&
          r.request().method() === "POST"
      )
      await dish.click()
      expect((await replaced).ok()).toBeTruthy()
      await expect(cell).not.toContainText(s.stew)
      const notice = page.getByTestId("edit-notice")
      await expect(notice).toContainText(rule)
      await expect(notice.getByRole("button", { name: "Keep" })).toBeVisible()

      const back = page.waitForResponse(
        (r) =>
          r.url().endsWith("/api/plan/revert") &&
          r.request().method() === "POST"
      )
      await notice.getByRole("button", { name: "Undo" }).click()
      expect((await back).ok()).toBeTruthy()
      await expect(cell).toContainText(s.stew)
      await expect(notice).toHaveCount(0)
    } finally {
      await s.cleanup()
    }
  })
})

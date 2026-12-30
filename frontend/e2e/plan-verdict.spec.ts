import {
  API,
  apiRequest,
  expect,
  cleanupFood,
  futureWindow,
  seedComposedFood,
  seedLeafFood,
  seedRecipeLibrary,
  test,
  uid,
} from "./helpers"

// One verdict (the server's) for the summary sentence, the averages' arrows,
// the day headers' arrows and the hint marks: on a generated week they agree,
// and keeping a day's calorie hint calms its arrow and changes the sentence.
// The spec generates a week and writes the profile's kcal target, so it runs
// in the global-settings project.

interface Figure {
  quantity: string
  state: "ok" | "low" | "high"
  kept?: boolean
}
interface RawPlan {
  days: { date: string; verdict: { figures: Figure[] } | null }[]
  verdict: {
    state: string
    figures: Figure[]
    days: number
    kcal_days_off: number
    kept: number
  } | null
  soft: { code: string; date?: string; slot_id?: number; accepted?: boolean }[]
  week: { avg_kcal: number } | null
}

const kcalOf = (v: { figures: Figure[] } | null) =>
  v?.figures.find((f) => f.quantity === "kcal")

const daysSentence = (n: number) =>
  n === 1
    ? "On 1 day the calories do not fit."
    : `On ${n} days the calories do not fit.`

test("a generated week: sentence, arrows and marks agree, and keeping a day's calorie hint calms it", async ({
  page,
}) => {
  const tag = uid()
  const { start, days } = await futureWindow()
  const ctx = await apiRequest.newContext({ baseURL: API })
  const readPlan = async () =>
    (await (await ctx.get(`/api/plan?start=${start}`)).json()) as RawPlan
  const { kcal_target: kcalBefore } = (await (
    await ctx.get("/api/profile")
  ).json()) as { kcal_target: number | null }
  const setTarget = async (kcal: number | null) =>
    expect(
      (await ctx.put("/api/profile", { data: { kcal_target: kcal } })).ok()
    ).toBeTruthy()
  const library = await seedRecipeLibrary(tag, 10, undefined, 490)

  try {
    await setTarget(2000)
    const gen = await ctx.post("/api/plan/generate", {
      data: { start, chooser: "heuristic" },
    })
    expect(gen.status(), await gen.text()).toBe(202)
    const { run_id } = (await gen.json()) as { run_id: number }
    await expect
      .poll(async () => {
        const r = await ctx.get(`/api/plan/runs/${run_id}`)
        return ((await r.json()) as { status: string }).status
      })
      .not.toBe("running")

    // A goal the generated week is clearly above: its days get a calorie
    // hint (a preference, so it can be kept), whatever the planner chose.
    const generated = await readPlan()
    expect(generated.week, "the generated week is judged").not.toBeNull()
    await setTarget(Math.round(generated.week!.avg_kcal / 1.3))
    const plan = await readPlan()
    const verdict = plan.verdict!
    expect(verdict.kcal_days_off).toBeGreaterThan(0)

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`/plan?start=${start}`)
    const summary = page.getByTestId("week-summary")
    const sentence = summary.getByTestId("week-verdict")
    await expect(sentence).toContainText(daysSentence(verdict.kcal_days_off))

    // The averages show the week's figures as the server judged them.
    for (const f of verdict.figures) {
      await expect(
        summary.getByTestId(`week-fig-${f.quantity}`)
      ).toHaveAttribute("data-fit", f.state)
    }

    // Every day header: its arrow is the day's verdict, and a day whose
    // energy is off carries the hint mark that explains it.
    const header = (date: string) =>
      page.locator(`[data-testid="day-header"][data-date="${date}"]`)
    for (const d of plan.days) {
      const kcal = kcalOf(d.verdict)
      const fig = header(d.date).getByTestId("day-kcal")
      await expect(fig).toHaveAttribute("data-fit", kcal?.state ?? "unjudged")
      await expect(fig.getByRole("img")).toHaveCount(
        kcal && kcal.state !== "ok" ? 1 : 0
      )
      const hinted = plan.soft.some(
        (s) => s.date === d.date && s.slot_id == null && !s.accepted
      )
      await expect(header(d.date).getByTestId("day-hint")).toHaveCount(
        hinted ? 1 : 0
      )
      if (kcal && kcal.state !== "ok") expect(hinted).toBe(true)
    }

    // Keep the calorie hint of the first day that is over.
    const over = plan.days.find((d) => kcalOf(d.verdict)?.state === "high")
    expect(over, "a day above its range").toBeTruthy()
    const day = header(over!.date)
    const arrow = day.getByTestId("day-kcal").getByRole("img")
    await expect(arrow).toHaveAccessibleName("too much")
    await day.getByTestId("day-hint").click()
    const accepted = page.waitForResponse(
      (r) =>
        r.url().includes("/api/plan/issues/accept") &&
        r.request().method() === "POST"
    )
    await page
      .getByTestId("day-hint-popover")
      .getByTestId("hint")
      .filter({ hasText: "kcal" })
      .getByTestId("issue-keep")
      .click()
    expect((await accepted).ok()).toBeTruthy()

    // The arrow stays, calm, and says why; the sentence counts one day less.
    await expect(day.getByTestId("day-kcal")).toHaveAttribute(
      "data-calm",
      "kept"
    )
    await expect(arrow).toHaveAccessibleName("too much, kept on purpose")
    const left = verdict.kcal_days_off - 1
    if (left > 0) {
      await expect(sentence).toContainText(daysSentence(left))
    } else {
      await expect(sentence).not.toContainText("the calories do not fit")
    }
    await expect(sentence).toContainText("1 deviation kept on purpose.")

    // The server says the same.
    const after = await readPlan()
    expect(after.verdict!.kcal_days_off).toBe(left)
    expect(after.verdict!.kept).toBe(1)
    expect(
      kcalOf(after.days.find((d) => d.date === over!.date)!.verdict)
    ).toMatchObject({
      state: "high",
      kept: true,
    })
  } finally {
    await ctx.delete(`/api/plan?from=${start}&to=${days[6]}`)
    await setTarget(kcalBefore)
    await library.cleanup()
    await ctx.dispose()
  }
})

test("What helps: the way for a light day is applied, makes the day fit, and Undo brings the plan back", async ({
  page,
}) => {
  const tag = uid()
  const { start, days } = await futureWindow()
  const ctx = await apiRequest.newContext({ baseURL: API })
  const readPlan = async () =>
    (await (await ctx.get(`/api/plan?start=${start}`)).json()) as RawPlan & {
      cells: { date: string; slot_id: number; mode: string; plate: unknown }[]
    }
  const { kcal_target: kcalBefore } = (await (
    await ctx.get("/api/profile")
  ).json()) as { kcal_target: number | null }
  const setTarget = async (kcal: number | null) =>
    expect(
      (await ctx.put("/api/profile", { data: { kcal_target: kcal } })).ok()
    ).toBeTruthy()
  // 200 kcal per 100 g, a quarter of it protein, a third fat.
  const base = await seedLeafFood({
    name: `Base ${tag}`,
    kcal_100g: 200,
    protein_100g: 13,
    fat_100g: 6.7,
    carbs_100g: 22,
    fiber_100g: 3,
  })
  const dishes: { id: number; name: string }[] = []

  try {
    await setTarget(1800)
    // Every meal of the week is planned, each day with a dish of its own
    // that fills it; the first day's holds 85 % of that.
    const cells = (await readPlan()).cells.filter((c) => c.mode === "plan")
    for (const [i, date] of days.entries()) {
      const meals = cells.filter((c) => c.date === date)
      const grams = (900 / meals.length) * (i === 0 ? 0.85 : 1)
      const dish = await seedComposedFood({
        name: `Dish ${i} ${tag}`,
        role: "main",
        children: [
          { child_id: base.id, amount: grams, unit: "g", grams, sort_order: 0 },
        ],
      })
      dishes.push(dish)
      for (const { slot_id } of meals) {
        const res = await ctx.post("/api/plates", {
          data: {
            date,
            slot_id,
            eaters: 1,
            components: [{ food_id: dish.id, portions: 1 }],
          },
        })
        expect(res.ok(), await res.text()).toBeTruthy()
        const { id } = (await res.json()) as { id: number }
        // A pinned meal gets no way.
        expect((await ctx.post(`/api/plates/${id}/unlock`)).ok()).toBeTruthy()
      }
    }
    const before = await readPlan()
    expect(kcalOf(before.days[0].verdict)?.state).toBe("low")

    await page.setViewportSize({ width: 1440, height: 900 })
    let asked = 0
    page.on("request", (r) => {
      if (r.url().includes("/api/plan/ways")) asked++
    })
    await page.goto(`/plan?start=${start}`)
    const button = page.getByRole("button", { name: "What helps?" })
    await expect(button).toBeVisible()
    expect(asked, "asked only on a tap").toBe(0)
    await button.click()
    const way = page.getByTestId("week-way").filter({ hasText: dishes[0].name })
    await expect(way).toContainText("then it fits")

    const saved = page.waitForResponse(
      (r) => r.url().includes("/api/plates/") && r.request().method() === "PUT"
    )
    await way.getByRole("button", { name: "Apply" }).click()
    expect((await saved).ok()).toBeTruthy()
    const kcal = page
      .locator(`[data-testid="day-header"][data-date="${days[0]}"]`)
      .getByTestId("day-kcal")
    await expect(kcal).toHaveAttribute("data-fit", "ok")
    await expect(way).toHaveCount(0)

    const reverted = page.waitForResponse((r) =>
      r.url().endsWith("/api/plan/revert")
    )
    await page.getByRole("button", { name: "Undo", exact: true }).click()
    expect((await reverted).ok()).toBeTruthy()
    await expect(kcal).toHaveAttribute("data-fit", "low")
    expect((await readPlan()).days).toEqual(before.days)
  } finally {
    await ctx.delete(`/api/plan?from=${start}&to=${days[6]}`)
    await setTarget(kcalBefore)
    for (const d of dishes) await cleanupFood(d.id)
    await cleanupFood(base.id)
    await ctx.dispose()
  }
})

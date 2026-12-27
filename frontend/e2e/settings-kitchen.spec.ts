import { API, apiRequest, expect, test } from "./helpers"

// KIT-7 (A2): the kitchen is visible and editable without a provider key, and
// what is saved survives a reload.
test.describe("Kitchen settings", () => {
  test("Settings → Kitchen saves skill and equipment", async ({ page }) => {
    const ctx = await apiRequest.newContext({ baseURL: API })
    const before = (await (await ctx.get("/api/kitchen")).json()) as Record<
      string,
      unknown
    >
    try {
      await page.goto("/settings/kitchen")
      await expect(page.getByTestId("settings-section-kitchen")).toBeVisible()
      await expect(page.getByTestId("kitchen-minutes-weekday")).toBeVisible()

      // A control shows its new value at once; a reload before the PUT lands
      // cancels it, so wait for each save.
      const saved = () =>
        page.waitForResponse(
          (r) =>
            r.url().endsWith("/api/kitchen") && r.request().method() !== "GET"
        )
      const skillSaved = saved()
      await page.getByTestId("option-kitchen-skill-confident").click()
      expect((await skillSaved).ok()).toBeTruthy()
      await expect(page.getByLabel("Wok")).not.toBeChecked()
      const wokSaved = saved()
      await page.getByLabel("Wok").click()
      expect((await wokSaved).ok()).toBeTruthy()
      await expect(page.getByLabel("Wok")).toBeChecked()

      await page.reload()
      await expect(page.getByRole("radio", { name: "Confident" })).toBeChecked()
      await expect(page.getByLabel("Wok")).toBeChecked()
    } finally {
      await ctx.put("/api/kitchen", {
        data: {
          minutes_weekday: before.minutes_weekday,
          minutes_weekend: before.minutes_weekend,
          minutes_count: before.minutes_count,
          skill: before.skill,
          equipment: before.equipment,
          heat: before.heat,
        },
      })
      await ctx.dispose()
    }
  })
})

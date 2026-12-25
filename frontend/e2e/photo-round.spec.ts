import { cleanupFood, expect, seedLeafFood, test, uid } from "./helpers"

test("go through the ingredients and give them photos", async ({ page }) => {
  const name = `AAA Round ${uid()}`
  const { id } = await seedLeafFood({ name })
  try {
    await page.route("**/api/photos/search*", (route) =>
      route.fulfill({
        json: {
          configured: true,
          photos: [
            {
              url: "https://photos.invalid/1.jpg",
              thumb_url:
                "data:image/gif;base64,R0lGODlhAQABAAAAACwAAAAAAQABAAA=",
              site: "one.example",
              width: 800,
              height: 600,
            },
          ],
        },
      })
    )
    await page.goto("/recipes/ingredients")
    const png = await page.evaluate(() => {
      const c = document.createElement("canvas")
      c.width = 800
      c.height = 600
      return c.toDataURL("image/png").split(",")[1]
    })
    await page.route("**/api/image/fetch-url", (route) =>
      route.fulfill({
        contentType: "image/png",
        body: Buffer.from(png, "base64"),
      })
    )
    // Only this spec's ingredient: others belong to specs running now.
    await page.route("**/api/foods?*limit=10000*", async (route) => {
      const res = await route.fetch()
      const body = (await res.json()) as { items: { id: number }[] }
      const items = body.items.filter((f) => f.id === id)
      await route.fulfill({ json: { items, total: items.length } })
    })

    await page.getByRole("link", { name: "Go through photos" }).click()
    await expect(page.getByRole("heading", { name })).toBeVisible()
    await expect(
      page.getByRole("button", { name: "Photo 1 from one.example" })
    ).toBeVisible()
    const uploaded = page.waitForResponse(
      (r) =>
        r.url().endsWith(`/api/foods/${id}/image`) &&
        r.request().method() === "POST"
    )
    await page.keyboard.press("1")
    expect((await uploaded).ok()).toBe(true)
    await expect(page.getByText("1 photo replaced.")).toBeVisible()

    const removed = page.waitForResponse(
      (r) =>
        r.url().endsWith(`/api/foods/${id}/image`) &&
        r.request().method() === "DELETE"
    )
    await page.getByRole("button", { name: "Undo" }).click()
    expect((await removed).ok()).toBe(true)
    await expect(page.getByRole("heading", { name })).toBeVisible()
    await expect(page.getByRole("button", { name: /^Skip/ })).toBeVisible()
  } finally {
    await cleanupFood(id)
  }
})

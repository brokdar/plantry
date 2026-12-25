import { cleanupFood, expect, seedLeafFood, test, uid } from "./helpers"

// A 600 x 900 photo, left half red: tall, so "Whole photo" adds white sides.
async function tallPhoto(page: import("@playwright/test").Page) {
  const url = await page.evaluate(() => {
    const c = document.createElement("canvas")
    c.width = 600
    c.height = 900
    const g = c.getContext("2d")!
    g.fillStyle = "#c00000"
    g.fillRect(0, 0, 600, 900)
    return c.toDataURL("image/png")
  })
  return Buffer.from(url.split(",")[1], "base64")
}

test("choose a web photo for an ingredient", async ({ page }) => {
  const name = `Kichererbsen ${uid()}`
  const { id } = await seedLeafFood({ name })
  try {
    await page.goto(`/recipes/ingredients/${id}/edit`)
    const png = await tallPhoto(page)
    await page.route("**/api/photos/search*", (route) =>
      route.fulfill({
        json: {
          configured: true,
          photos: ["one", "two"].map((n) => ({
            url: `https://photos.invalid/${n}.jpg`,
            thumb_url: `data:image/png;base64,${png.toString("base64")}`,
            site: `${n}.example`,
            width: 600,
            height: 900,
          })),
        },
      })
    )
    await page.route("**/api/image/fetch-url", (route) =>
      route.fulfill({ contentType: "image/png", body: png })
    )

    await page.getByTestId("photo-open").click()
    const picker = page.getByTestId("photo-picker")
    await expect(picker.getByRole("searchbox")).toHaveValue(name)
    const second = picker.getByRole("button", {
      name: "Photo 2 from two.example",
    })
    await second.click()
    await expect(second).toHaveAttribute("aria-pressed", "true")
    await picker.getByRole("button", { name: "Whole photo" }).click()

    const saved = page.waitForResponse(
      (r) =>
        r.url().endsWith(`/api/foods/${id}/image`) &&
        r.request().method() === "POST"
    )
    await picker.getByTestId("photo-use").click()
    expect((await saved).ok()).toBe(true)
    await expect(picker).toHaveCount(0)
    await expect(page.getByText("Change photo")).toBeVisible()

    // The stored photo is 4:3: the tall photo in the middle, white beside it.
    const stored = await page.evaluate(async (src) => {
      const img = new Image()
      img.src = src
      await img.decode()
      const c = document.createElement("canvas")
      c.width = img.naturalWidth
      c.height = img.naturalHeight
      const g = c.getContext("2d")!
      g.drawImage(img, 0, 0)
      const at = (x: number) =>
        Array.from(
          g.getImageData(c.width * x, c.height / 2, 1, 1).data.slice(0, 3)
        )
      return { ratio: c.width / c.height, side: at(0.05), middle: at(0.5) }
    }, `/images/foods/${id}.jpg?v=1`)
    expect(stored.ratio).toBeCloseTo(4 / 3, 1)
    expect(Math.min(...stored.side)).toBeGreaterThan(240)
    expect(stored.middle[0]).toBeGreaterThan(150)
    expect(stored.middle[1]).toBeLessThan(40)

    // The list shows it too.
    await page.goto(`/recipes/ingredients`)
    await page.getByTestId("ingredients-search").fill(name)
    await expect(
      page.getByTestId(`ingredient-row-${id}`).locator("img")
    ).toBeVisible()
  } finally {
    await cleanupFood(id)
  }
})

import { API, cleanupFood, expect, test, uid } from "./helpers"

test("scan a product, take a suggested photo, go on to the next", async ({
  page,
}) => {
  const name = `Kichererbsen ${uid()}`
  const barcode = String(Date.now())
  await page.route("**/api/foods/lookup*", (route) =>
    route.fulfill({
      json: {
        results: [
          {
            name: `Marke ${name} 400 g`,
            brand: "Marke",
            source: "off",
            barcode,
            fdc_id: null,
            image_url: "https://photos.invalid/product.jpg",
            existing_id: null,
            kcal_100g: 121,
            protein_100g: 7,
            fat_100g: 2,
            carbs_100g: 16,
            fiber_100g: null,
            sodium_100g: null,
            portions: [],
          },
        ],
        recommended_index: 0,
      },
    })
  )
  const words: (string | null)[] = []
  await page.route("**/api/photos/search*", (route) => {
    words.push(new URL(route.request().url()).searchParams.get("q"))
    return route.fulfill({
      json: {
        configured: true,
        photos: ["one", "two", "three", "four", "five"].map((n) => ({
          url: `https://photos.invalid/${n}.jpg`,
          thumb_url: "data:image/gif;base64,R0lGODlhAQABAAAAACwAAAAAAQABAAA=",
          site: `${n}.example`,
          width: 800,
          height: 400,
        })),
      },
    })
  })

  let id: number | undefined
  try {
    await page.goto("/recipes/ingredients/new")
    // A wide photo: green in the middle, red at both ends.
    const png = await page.evaluate(() => {
      const c = document.createElement("canvas")
      c.width = 800
      c.height = 400
      const g = c.getContext("2d")!
      g.fillStyle = "#c00000"
      g.fillRect(0, 0, 800, 400)
      g.fillStyle = "#00a000"
      g.fillRect(120, 0, 560, 400)
      return c.toDataURL("image/png").split(",")[1]
    })
    await page.route("**/api/image/fetch-url", (route) =>
      route.fulfill({
        contentType: "image/png",
        body: Buffer.from(png, "base64"),
      })
    )

    await page.getByPlaceholder(/search by name or barcode/i).fill(barcode)
    await page.getByRole("button", { name: "Use this match" }).click()

    const strip = page.getByTestId("photo-suggestions")
    await expect(strip.getByRole("button", { name: /^Photo/ })).toHaveCount(4) // the product's own and three from the web
    expect(words).toEqual([name])

    const first = strip.getByRole("button", {
      name: "Photo 1 from one.example",
    })
    const product = strip.getByRole("button", { name: "Photo of the product" })
    await expect(product).toHaveAttribute("aria-pressed", "true")
    await first.click()
    await expect(first).toHaveAttribute("aria-pressed", "true")
    await product.click()
    await expect(product).toHaveAttribute("aria-pressed", "true")
    await first.click()
    await expect(first).toHaveAttribute("aria-pressed", "true")

    const created = page.waitForResponse(
      (r) => r.url().endsWith("/api/foods") && r.request().method() === "POST"
    )
    const uploaded = page.waitForResponse((r) =>
      /\/api\/foods\/\d+\/image$/.test(r.url())
    )
    await page.getByRole("button", { name: "Save and scan next" }).click()
    id = ((await (await created).json()) as { id: number }).id
    expect((await uploaded).ok()).toBe(true)

    // The scanner is open over an empty form.
    await expect(page.getByRole("dialog")).toBeVisible()
    await page.keyboard.press("Escape")
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("")
    await expect(strip).toHaveCount(0)

    // The stored photo is the middle of the wide one.
    const food = await (await page.request.get(`${API}/api/foods/${id}`)).json()
    const stored = await page.evaluate(async (src) => {
      const img = new Image()
      img.src = src
      await img.decode()
      const c = document.createElement("canvas")
      c.width = img.naturalWidth
      c.height = img.naturalHeight
      const g = c.getContext("2d")!
      g.drawImage(img, 0, 0)
      const [r, green] = g.getImageData(6, c.height / 2, 1, 1).data
      return { ratio: c.width / c.height, r, green }
    }, `/images/${food.image_path}`)
    expect(stored.ratio).toBeCloseTo(4 / 3, 1)
    expect(stored.green).toBeGreaterThan(stored.r)
  } finally {
    if (id) await cleanupFood(id)
  }
})

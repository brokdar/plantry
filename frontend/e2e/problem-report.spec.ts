import { expect, test } from "./helpers"

test.describe("problem report and failure signal", () => {
  test("Something's wrong sends a report the server accepts", async ({
    page,
  }) => {
    await page.goto("/plan")
    await page.getByTestId("sidenav-report-problem").click()
    const dialog = page.getByTestId("problem-dialog")
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole("button", { name: "Send" })).toBeDisabled()

    await dialog.getByRole("radio", { name: "Something doesn't work" }).check()
    await dialog.getByRole("textbox").fill("e2e note " + crypto.randomUUID())
    const [response] = await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith("/api/problem-reports") &&
          r.request().method() === "POST"
      ),
      dialog.getByRole("button", { name: "Send" }).click(),
    ])
    expect(response.status()).toBe(201)
    await expect(dialog).toHaveCount(0)
  })

  test("on a phone the report names the page before Settings", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto("/shop")
    await page.getByRole("link", { name: "Today" }).click()
    await page.getByRole("link", { name: "Settings" }).click()
    await page.getByTestId("settings-report-problem").click()
    const dialog = page.getByTestId("problem-dialog")
    await dialog.getByRole("radio", { name: "Something else" }).check()
    const [request] = await Promise.all([
      page.waitForRequest((r) => r.url().endsWith("/api/problem-reports")),
      dialog.getByRole("button", { name: "Send" }).click(),
    ])
    expect(request.postDataJSON()).toMatchObject({
      path: expect.stringMatching(/^\/today/),
      route: "/today",
      viewport: "390x844",
    })
  })

  test("a failing query posts a client event with a route pattern only", async ({
    page,
  }) => {
    const canary = `canary-${crypto.randomUUID()}`
    await page.route("**/api/today*", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: `{ ${canary}`,
      })
    )
    const [request] = await Promise.all([
      page.waitForRequest(
        (r) => r.url().endsWith("/api/client-events") && r.method() === "POST"
      ),
      page.goto("/today"),
    ])
    const body = request.postDataJSON()
    expect(body.kind).toBe("query")
    expect(body.route).toBe("/today")
    expect(body.route).not.toContain(canary)
    expect(typeof body.bundle).toBe("string")
  })

  test("a render crash shows the error page and posts a route error", async ({
    page,
  }) => {
    // Valid JSON of the wrong shape: the page cannot render it.
    await page.route("**/api/today*", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ unexpected: "canary-shape" }),
      })
    )
    const [request] = await Promise.all([
      page.waitForRequest(
        (r) => r.url().endsWith("/api/client-events") && r.method() === "POST"
      ),
      page.goto("/today"),
    ])
    const body = request.postDataJSON()
    expect(body.route).toBe("/today")
    expect(body.route).not.toContain("canary-shape")
    expect(["route_error", "crash"]).toContain(body.kind)
    await expect(page.getByRole("button", { name: "Reload" })).toBeVisible()
    await expect(
      page.getByRole("button", { name: "Something's wrong" })
    ).toBeVisible()
  })
})

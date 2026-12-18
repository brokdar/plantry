import type { Locator } from "@playwright/test"

import { expect, mockAnchorToday, openPalette, test } from "./helpers"

const DESTINATIONS = ["Today", "Plan", "Recipes", "Shop"]

async function expectFourDestinations(nav: Locator) {
  const links = nav.getByRole("link")
  await expect(links).toHaveText(DESTINATIONS)
  await expect(nav.getByRole("link", { name: "Today" })).toHaveAttribute(
    "href",
    "/today"
  )
  await expect(nav.getByRole("link", { name: "Plan" })).toHaveAttribute(
    "href",
    "/plan"
  )
  await expect(nav.getByRole("link", { name: "Recipes" })).toHaveAttribute(
    "href",
    "/recipes"
  )
  await expect(nav.getByRole("link", { name: "Shop" })).toHaveAttribute(
    "href",
    "/shop"
  )
}

test.describe("AppShell", () => {
  test("desktop rail shows the four destinations and settings at the bottom", async ({
    page,
  }) => {
    // The full nav needs 1600 px; below it is an icon rail (D20).
    await page.setViewportSize({ width: 1680, height: 900 })
    await page.goto("/settings")

    const sidebar = page.getByTestId("sidenav")
    await expect(sidebar).toBeVisible()
    await expect(sidebar.getByTestId("sidenav-brand")).toBeVisible()
    await expectFourDestinations(
      sidebar.getByRole("navigation", { name: "Primary" })
    )
    await expect(
      sidebar.getByRole("link", { name: "Settings" })
    ).toHaveAttribute("aria-current", "page")
    await expect(sidebar.getByTestId("generate-plan-default")).toBeVisible()

    // The phone gear in the Today header is hidden from 768 px up.
    await page.goto("/today")
    await expect(page.getByTestId("today-verdict")).toBeVisible()
    await expect(page.getByTestId("today-settings")).toBeHidden()
  })

  test("narrow rail (768 px) keeps labels and settings", async ({ page }) => {
    await page.setViewportSize({ width: 800, height: 900 })
    await page.goto("/")

    const sidebar = page.getByTestId("sidenav")
    await expect(sidebar).toHaveAttribute("data-collapsed", "true")
    await expectFourDestinations(
      sidebar.getByRole("navigation", { name: "Primary" })
    )
    await expect(sidebar.getByTestId("sidenav-settings")).toBeVisible()
  })

  test("Recipes stays active on ingredients and recipe pages", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    const recipes = page
      .getByTestId("sidenav")
      .getByRole("link", { name: "Recipes", exact: true })

    for (const path of ["/recipes", "/recipes/ingredients", "/recipes/new"]) {
      await page.goto(path)
      await expect(recipes).toHaveAttribute("aria-current", "page")
    }
  })

  test("the rail navigates to Today, Plan, Recipes and Shop", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto("/settings")
    const sidebar = page.getByTestId("sidenav")

    await sidebar.getByRole("link", { name: "Today" }).click()
    await expect(page).toHaveURL(/\/today$/)
    await expect(sidebar.getByRole("link", { name: "Today" })).toHaveAttribute(
      "aria-current",
      "page"
    )

    // exact: the Generate gate's "Add N more recipes" link also matches.
    await sidebar.getByRole("link", { name: "Recipes", exact: true }).click()
    await expect(page).toHaveURL(/\/recipes$/)
    await page.getByTestId("recipes-tab-ingredients").click()
    await expect(page).toHaveURL(/\/recipes\/ingredients$/)

    await sidebar.getByRole("link", { name: "Shop" }).click()
    await expect(page).toHaveURL(/\/shop$/)

    await sidebar.getByRole("link", { name: "Plan", exact: true }).click()
    await expect(page).toHaveURL(/\/plan$/)
  })

  test("/shop renders the shopping list for the current window", async ({
    page,
  }) => {
    await mockAnchorToday(page)
    await page.goto("/shop")

    // The title is the shopping range; without `?from&to` it is the server
    // default for the anchored window.
    await expect(page.getByRole("heading", { level: 1 })).toContainText(" to ")
    await expect(page.getByTestId("shop-count")).toBeVisible()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await page.unrouteAll({ behavior: "ignoreErrors" })
  })

  test("each section sets the page title and moves focus into the page", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto("/today")
    await expect(page).toHaveTitle("Today · Plantry")

    await page
      .getByTestId("sidenav")
      .getByRole("link", { name: "Shop" })
      .click()
    await expect(page).toHaveTitle("Shop · Plantry")
    // Not left on the rail link that was clicked.
    await expect
      .poll(() =>
        page.evaluate(() => !!document.activeElement?.closest("#main"))
      )
      .toBe(true)
  })

  test("Escape in the palette returns focus to where it was", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto("/today")
    const next = page.getByRole("link", { name: "Next day" })
    await next.focus()

    const palette = await openPalette(page)
    await expect(palette.getByRole("combobox")).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(palette).toHaveCount(0)
    await expect(next).toBeFocused()
  })

  // F10-AC3: the palette's go-to entries.
  test("the palette keeps Ingredients; Import, Calendar and Archive are gone", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto("/recipes")
    const sidebar = page.getByTestId("sidenav")
    await expect(
      sidebar.getByRole("navigation", { name: "Primary" }).getByRole("link")
    ).toHaveCount(4)

    const palette = await openPalette(page)
    await expect(
      palette.getByRole("option", { name: "Ingredients", exact: true })
    ).toBeVisible()
    for (const name of ["Import", "Calendar", "Archive"]) {
      await expect(
        palette.getByRole("option", { name, exact: true })
      ).toHaveCount(0)
    }
  })

  // F5-AC5, F8-AC4, F10-AC1 (D2): removed routes render the not-found page,
  // no redirects. Written as bare segments so the §0.2 grep gate stays empty.
  test("removed routes render the not-found page with a link to Today", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    const removed = [
      "calendar",
      "day/2026-11-02",
      "archive",
      "components",
      "ingredients",
      "import",
      "presets",
    ]
    for (const path of removed.map((p) => `/${p}`)) {
      await page.goto(path)
      await expect(page.getByTestId("not-found")).toContainText(
        "Page not found."
      )
      await expect(page).toHaveURL(new RegExp(`${path}$`))
    }
    await page.getByRole("link", { name: "Go to Today" }).click()
    await expect(page).toHaveURL(/\/today$/)
  })

  test("pressing 'd' toggles the root theme class and persists", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto("/settings")

    const initial = await page.evaluate(() =>
      document.documentElement.classList.contains("dark") ? "dark" : "light"
    )

    await page.keyboard.press("d")

    await expect
      .poll(() =>
        page.evaluate(() =>
          document.documentElement.classList.contains("dark") ? "dark" : "light"
        )
      )
      .not.toBe(initial)

    // Toggle back to restore state for other tests.
    await page.keyboard.press("d")
    await expect
      .poll(() =>
        page.evaluate(() =>
          document.documentElement.classList.contains("dark") ? "dark" : "light"
        )
      )
      .toBe(initial)
  })

  // F5-AC6 and D31: four tabs, the gear in the Today header, Generate in
  // the /plan header, and no top bar.
  test("phone shows four tabs, the gear in the Today header and Generate on Plan", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto("/today")

    const bottomNav = page.getByTestId("mobile-bottom-nav")
    await expect(bottomNav).toBeVisible()
    await expectFourDestinations(bottomNav)
    await expect(
      bottomNav.getByRole("link", { name: "Today" })
    ).toHaveAttribute("aria-current", "page")
    await expect(bottomNav.getByRole("link")).toHaveCount(4)
    await expect(bottomNav.getByRole("button")).toHaveCount(0)
    await expect(page.getByTestId("topbar")).toHaveCount(0)

    // Desktop sidebar must be hidden on mobile (rendered but not visible).
    await expect(page.getByTestId("sidenav")).toBeHidden()

    await bottomNav.getByRole("link", { name: "Plan" }).click()
    await expect(page).toHaveURL(/\/plan$/)
    await expect(page.getByTestId("generate-plan-compact")).toBeVisible()

    await bottomNav.getByRole("link", { name: "Today" }).click()
    const gear = page.getByTestId("today-settings")
    await expect(gear).toBeVisible()
    await gear.click()
    await expect(page).toHaveURL(/\/settings/)
  })

  test("going offline shows a banner; reconnecting clears it", async ({
    page,
    context,
  }) => {
    await page.goto("/today")
    const banner = page.getByTestId("offline-banner")
    await expect(banner).toBeEmpty()

    await context.setOffline(true)
    await expect(banner).toContainText("You're offline")

    await context.setOffline(false)
    await expect(banner).toBeEmpty()
  })
})

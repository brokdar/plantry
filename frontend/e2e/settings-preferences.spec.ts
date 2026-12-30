import { rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"

import {
  API,
  apiRequest,
  cleanupFood,
  cleanupSlot,
  expect,
  futureWindow,
  openCellSheet,
  planCell,
  seedComposedFood,
  seedLeafFood,
  seedPlateWithComponent,
  seedSlot,
  setSetting,
  test,
  uid,
} from "./helpers"

/**
 * Settings and the profile are process-global, so this spec runs in the
 * serial `ai-serial` project (with profile.spec.ts) and restores everything
 * it changes in `finally`.
 */

const SETTING_KEYS = ["plan.default_keep_days", "plan.freezing_enabled"]

type StoredProfile = Record<string, unknown> & {
  diet_type: string
  household_portions: number
}

async function api() {
  return apiRequest.newContext({ baseURL: API })
}

async function getProfile(): Promise<StoredProfile> {
  const ctx = await api()
  const body = (await (await ctx.get("/api/profile")).json()) as StoredProfile
  await ctx.dispose()
  return body
}

async function getSettings(): Promise<Record<string, string | undefined>> {
  const ctx = await api()
  const body = (await (await ctx.get("/api/settings")).json()) as {
    items: { key: string; value?: string }[]
  }
  await ctx.dispose()
  return Object.fromEntries(body.items.map((i) => [i.key, i.value]))
}

async function restore(profile: StoredProfile) {
  const ctx = await api()
  const input = { ...profile }
  delete input.updated_at
  await ctx.put("/api/profile", { data: input })
  for (const key of SETTING_KEYS) {
    await ctx.delete(`/api/settings/${key}`)
  }
  await ctx.dispose()
}

test.describe("Settings preferences persist", () => {
  test("diet type, household portions and two cooking settings survive a reload", async ({
    page,
  }) => {
    const original = await getProfile()
    try {
      const isPut =
        (path: string) =>
        (r: { url(): string; request(): { method(): string } }) =>
          r.url().endsWith(path) && r.request().method() === "PUT"

      await test.step("You & household: vegetarian, one more child", async () => {
        await page.goto("/settings/household")
        const diet = page.waitForResponse(isPut("/api/profile"))
        await page.getByText("Vegetarian", { exact: true }).click()
        await diet
        await expect(
          page.getByText("Plantry plans no meat or fish.")
        ).toBeVisible()

        const portions = page.waitForResponse(isPut("/api/profile"))
        await page.getByRole("button", { name: "Increase Children" }).click()
        await portions
      })

      await test.step("Cooking & variety: keep days +1, freezing on", async () => {
        await page.getByTestId("settings-nav-cooking").click()
        await expect(page).toHaveURL(/\/settings\/cooking$/)

        const keep = page.waitForResponse(
          isPut("/api/settings/plan.default_keep_days")
        )
        await page
          .getByRole("button", { name: "Increase Leftovers keep for" })
          .click()
        await keep

        const freezing = page.waitForResponse(
          isPut("/api/settings/plan.freezing_enabled")
        )
        // click(), not check(): the switch is controlled by the query cache,
        // which re-renders a tick after the click.
        await page.getByLabel("Freezing").click()
        await freezing
        await expect(page.getByLabel("Freezing")).toBeChecked()
        await expect(page.getByTestId("freezer-keep-input")).toBeVisible()
      })

      await test.step("reload shows the stored values", async () => {
        await page.reload()
        await expect(
          page.getByRole("group", { name: "Leftovers keep for" })
        ).toContainText("4 days")
        await expect(page.getByLabel("Freezing")).toBeChecked()

        await page.goto("/settings/household")
        await expect(
          page.getByRole("radio", { name: "Vegetarian" })
        ).toBeChecked()
        await expect(
          page.getByText(
            `Each plate is planned for ${original.household_portions + 0.5} portions.`,
            { exact: false }
          )
        ).toBeVisible()
      })

      await test.step("the API agrees", async () => {
        const profile = await getProfile()
        expect(profile.diet_type).toBe("vegetarian")
        expect(profile.household_portions).toBe(
          original.household_portions + 0.5
        )
        const settings = await getSettings()
        expect(settings["plan.default_keep_days"]).toBe("4")
        expect(settings["plan.freezing_enabled"]).toBe("true")
      })
    } finally {
      await restore(original)
    }
  })
})

test("a food rule written on a phone holds after a reload, marks the meal that breaks it and can be removed", async ({
  page,
}) => {
  const tag = uid()
  const { start, days } = await futureWindow()
  const slot = await seedSlot(`slot.fr-supper-${tag}`, "Moon", 99942)
  const kohlrabi = await seedLeafFood({
    name: `Kohlrabi ${tag}`,
    kcal_100g: 25,
    protein_100g: 2,
    fat_100g: 0,
    carbs_100g: 4,
  })
  const bake = await seedComposedFood({
    name: `Bake ${tag}`,
    role: "main",
    reference_portions: 1,
    children: [
      {
        child_id: kohlrabi.id,
        amount: 300,
        unit: "g",
        grams: 300,
        sort_order: 0,
      },
    ],
  })
  await seedPlateWithComponent(days[2]!, slot.id, {
    food_id: bake.id,
    portions: 1,
  })
  const ctx = await apiRequest.newContext({ baseURL: API })
  const before = (await (await ctx.get("/api/food-rules")).json()) as object
  const saved = () =>
    page.waitForResponse(
      (r) =>
        r.url().endsWith("/api/food-rules") &&
        r.request().method() === "PUT" &&
        r.ok()
    )
  const weekday = new Date(`${days[2]}T00:00:00Z`).toLocaleDateString("en", {
    weekday: "long",
    timeZone: "UTC",
  })
  const sentence = `Never Kohlrabi ${tag} on ${weekday}s`

  try {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto("/settings/taste")
    await page.getByRole("button", { name: "Add a rule" }).click()
    const form = page.getByTestId("food-rule-form")
    await form.getByText("Dish or ingredient").click()
    await form
      .getByRole("textbox", { name: "Dish or ingredient" })
      .fill(`Kohlrabi ${tag}`)
    await form.getByRole("button", { name: weekday }).click()
    await expect(form.getByTestId("food-rule-preview")).toHaveText(sentence)
    const added = saved()
    await form.getByRole("button", { name: "Save" }).click()
    await added

    await page.reload()
    const row = page.getByTestId("food-rule").filter({ hasText: sentence })
    await expect(row).toContainText("Matches 1 of your recipes")

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`/plan?start=${start}`)
    await expect(
      planCell(page, days[2]!, slot.id).getByTestId("cell-warning")
    ).toBeVisible()
    const sheet = await openCellSheet(page, days[2]!, slot.id)
    await expect(sheet.getByTestId("sheet-issues")).toContainText(
      `Bake ${tag} doesn't fit your food rule`
    )

    await page.goto("/settings/taste")
    const removed = saved()
    await row.getByRole("button", { name: `Remove ${sentence}` }).click()
    await removed
    await expect(row).toHaveCount(0)
    await page.goto(`/plan?start=${start}`)
    await expect(planCell(page, days[2]!, slot.id)).toContainText(`Bake ${tag}`)
    await expect(
      planCell(page, days[2]!, slot.id).getByTestId("cell-warning")
    ).toHaveCount(0)
  } finally {
    await ctx.put("/api/food-rules", { data: before })
    await ctx.dispose()
    await cleanupSlot(slot.id)
    await cleanupFood(bake.id)
    await cleanupFood(kohlrabi.id)
  }
})

test("a food rule found in the notes is saved only when tapped, on a phone", async ({
  page,
}) => {
  const tag = uid()
  const original = await getProfile()
  const ctx = await apiRequest.newContext({ baseURL: API })
  const rules = async () =>
    (await (await ctx.get("/api/food-rules")).json()) as { items: object[] }
  const before = await rules()
  const script = join(tmpdir(), `plantry-note-rules-${tag}.json`)
  const food = `Kohlrabi${tag}`
  const sentence = `Never ${food} on Fridays`
  try {
    await writeFile(
      script,
      JSON.stringify({
        turns: [
          {
            for_tool: "set_constraints",
            stop_reason: "tool_use",
            message: {
              content: [
                {
                  type: "tool_use",
                  tool_use_id: "tu_notes",
                  tool_name: "set_constraints",
                  tool_input: {
                    food_rules: [
                      {
                        rule: "never",
                        food,
                        weekdays: ["fri"],
                        words: `no ${food} on Fridays`,
                      },
                      { rule: "never", food: "nuts", words: "so no nuts" },
                    ],
                  },
                },
              ],
            },
          },
        ],
      })
    )
    await setSetting("ai.fake_script", script)
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto("/settings/assistant")
    // The tap saves the notes first: the server reads the stored ones.
    await page
      .getByLabel("Notes to your assistant")
      .fill(`Please no ${food} on Fridays. Tom has a nut allergy, so no nuts.`)
    const read = page.waitForResponse((r) =>
      r.url().endsWith("/api/food-rules/suggest")
    )
    await page
      .getByRole("button", { name: "Find food rules in these notes" })
      .click()
    expect((await read).ok()).toBeTruthy()

    await expect(page.getByTestId("note-rules-status")).toHaveText(
      /^1 rule found/
    )
    const row = page.getByTestId("note-rule")
    await expect(row).toContainText(
      `${sentence}Your note: “Please no ${food} on Fridays.”`
    )
    await expect(page.getByTestId("note-rules-allergy")).toBeVisible()
    expect(await rules()).toEqual(before)

    await row
      .getByRole("button", { name: `Add as a rule: ${sentence}` })
      .click()
    await expect(
      row.getByRole("button", { name: `Added: ${sentence}` })
    ).toBeVisible()
    await page
      .getByTestId("note-rules-added")
      .getByRole("link", { name: /Taste/ })
      .click()
    await expect(
      page.getByTestId("food-rule").filter({ hasText: sentence })
    ).toBeVisible()
    expect((await rules()).items).toHaveLength(before.items.length + 1)
  } finally {
    await ctx.delete("/api/settings/ai.fake_script")
    await ctx.put("/api/food-rules", { data: before })
    await ctx.dispose()
    await restore(original)
    await rm(script, { force: true })
  }
})

test("a lasting wish in the chat becomes a rule with a tap (H5 v1.30)", async ({
  page,
}) => {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const before = await (await ctx.get("/api/food-rules")).json()
  const script = join(tmpdir(), `chat-rule-${uid()}.json`)
  const food = `Kale ${uid()}`
  const wish = `Never ${food} on Fridays`
  try {
    await writeFile(
      script,
      JSON.stringify({
        turns: [
          {
            match_user: food,
            stop_reason: "tool_use",
            message: {
              content: [
                {
                  type: "tool_use",
                  tool_use_id: "tu_rule",
                  tool_name: "offer_food_rule",
                  tool_input: {
                    rule: "never",
                    food,
                    words: wish,
                    weekdays: ["fri"],
                  },
                },
              ],
            },
          },
          {
            match_user: food,
            stop_reason: "end_turn",
            message: {
              content: [{ type: "text", text: "Noted, I will remember that." }],
            },
          },
        ],
      })
    )
    await setSetting("ai.fake_script", script)
    await page.goto("/plan")
    await page.getByRole("button", { name: "Ask assistant" }).click()
    await page.getByTestId("assistant-composer-input").fill(wish)
    await page.getByTestId("assistant-composer-submit").click()

    // The program says what the button does; nothing is remembered yet.
    const chip = page.getByTestId("assistant-food-rule")
    await expect(chip).toContainText(wish)
    const transcript = page.getByTestId("assistant-transcript")
    await expect(transcript).toContainText("You can save this as a rule here")
    await expect(transcript).not.toContainText("remember")
    expect(await (await ctx.get("/api/food-rules")).json()).toEqual(before)

    const put = page.waitForResponse(
      (r) =>
        r.url().endsWith("/api/food-rules") && r.request().method() === "PUT"
    )
    await chip.getByRole("button", { name: "Keep as a rule" }).click()
    expect((await put).ok()).toBeTruthy()
    await expect(chip).toHaveAttribute("data-state", "saved")

    // The open panel reads the stored conversation: it is still a saved rule.
    await page.reload()
    await expect(chip).toHaveAttribute("data-state", "saved")
    await expect(chip.getByRole("button")).toHaveCount(0)

    await chip.getByRole("link", { name: /Taste/ }).click()
    await expect(
      page.getByTestId("food-rule").filter({ hasText: wish })
    ).toBeVisible()
  } finally {
    await ctx.delete("/api/settings/ai.fake_script")
    await ctx.put("/api/food-rules", { data: before })
    await ctx.dispose()
    await rm(script, { force: true })
  }
})

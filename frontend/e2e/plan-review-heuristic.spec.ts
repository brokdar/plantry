import type { Locator, Page } from "@playwright/test"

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
  seedSlot,
  test,
  uid,
} from "./helpers"

// Phase 3 F2: pinning meals without an assistant (D33, D34; plan redesign
// D1, D2). Each test seeds its own slot in its own future window and makes
// unpinned meals the way the generator leaves them: plates through the API,
// then Unlock (unpinned is what Unlock returns a closure to). The Stew batch cooks on day 1 and is
// eaten again on day 2; the Bowl on day 3 is a batch of its own.

interface Setup {
  start: string
  days: string[]
  slot: number
  /** Plate ids: Stew cook (day 1), Stew leftover (day 2), Bowl (day 3). */
  cook: number
  leftover: number
  bowl: number
  cleanup: () => Promise<void>
}

async function setup(): Promise<Setup> {
  const tag = uid()
  const { start, days } = await futureWindow()
  const slot = await seedSlot(`slot.prh-${tag}`, "Moon", 99980)
  const base = await seedLeafFood({
    name: `Lentils ${tag}`,
    kcal_100g: 110,
    protein_100g: 9,
    fat_100g: 1,
    carbs_100g: 18,
  })
  const stew = await seedComposedFood({
    name: `Stew ${tag}`,
    role: "main",
    reference_portions: 2,
    keep_days: 3,
    children: [
      { child_id: base.id, amount: 400, unit: "g", grams: 400, sort_order: 0 },
    ],
  })
  const bowl = await seedComposedFood({
    name: `Bowl ${tag}`,
    role: "main",
    reference_portions: 1,
    children: [
      { child_id: base.id, amount: 200, unit: "g", grams: 200, sort_order: 0 },
    ],
  })

  const ctx = await apiRequest.newContext({ baseURL: API })
  async function plate(date: string, component: object): Promise<number> {
    const res = await ctx.post("/api/plates", {
      data: { date, slot_id: slot.id, eaters: 1, components: [component] },
    })
    const body = (await res.json()) as {
      id: number
      components: { cook_session_id?: number }[]
    }
    expect(res.ok(), JSON.stringify(body)).toBeTruthy()
    return body.id
  }
  const cook = await plate(days[0], { food_id: stew.id, portions: 1 })
  const cookRes = await ctx.get(`/api/plan?start=${start}`)
  const { sessions } = (await cookRes.json()) as {
    sessions: { id: number; food_id: number }[]
  }
  const session = sessions.find((s) => s.food_id === stew.id)
  expect(session, "the Stew batch").toBeTruthy()
  const leftover = await plate(days[1], {
    food_id: stew.id,
    portions: 1,
    cook_session_id: session!.id,
  })
  const bowlPlate = await plate(days[2], { food_id: bowl.id, portions: 1 })
  // Unlock turns each closure into drafts.
  for (const id of [cook, bowlPlate]) {
    const res = await ctx.post(`/api/plates/${id}/unlock`)
    expect(res.ok(), await res.text()).toBeTruthy()
  }
  await ctx.dispose()

  return {
    start,
    days,
    slot: slot.id,
    cook,
    leftover,
    bowl: bowlPlate,
    cleanup: async () => {
      await cleanupSlot(slot.id)
      await cleanupFood(stew.id)
      await cleanupFood(bowl.id)
      await cleanupFood(base.id)
    },
  }
}

const padlock = (cell: Locator) => cell.getByTestId("cell-padlock")

async function expectStates(
  page: Page,
  s: Setup,
  confirmed: [boolean, boolean, boolean]
) {
  for (const [i, locked] of confirmed.entries()) {
    const cell = planCell(page, s.days[i], s.slot)
    await expect(padlock(cell)).toHaveCount(locked ? 1 : 0)
  }
}

function waitForPost(page: Page, path: string) {
  return page.waitForResponse(
    (r) => r.url().includes(path) && r.request().method() === "POST"
  )
}

test.describe("pinning meals without the assistant", () => {
  test("F2-AC2/3: Pin pins the batch with Undo; Unpin acts at once with Undo", async ({
    page,
  }) => {
    const s = await setup()
    try {
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${s.start}`)
      // Unpinned meals are the plan as it stands: no draft label (D1).
      await expect(page.getByTestId("plan-summary")).toHaveText(
        "3 plates, 2 cook days"
      )
      await expect(
        page.getByRole("button", { name: "Accept and shop" })
      ).toHaveCount(0)
      await expectStates(page, s, [false, false, false])

      // Pin on the leftover pins the whole Stew batch.
      let sheet = await openCellSheet(page, s.days[1], s.slot)
      const pinned = waitForPost(page, `/api/plates/${s.leftover}/confirm`)
      await sheet.getByRole("button", { name: "Pin" }).click()
      expect((await pinned).ok()).toBeTruthy()
      await expect(sheet).toHaveCount(0)
      await expectStates(page, s, [true, true, false])

      // Undo unpins it again.
      const undone = waitForPost(page, `/api/plates/${s.leftover}/unlock`)
      await page.getByRole("button", { name: "Undo" }).click()
      expect((await undone).ok()).toBeTruthy()
      await expectStates(page, s, [false, false, false])

      // Unpin needs no dialog: it acts at once and offers Undo.
      sheet = await openCellSheet(page, s.days[1], s.slot)
      await sheet.getByRole("button", { name: "Pin" }).click()
      await expectStates(page, s, [true, true, false])
      sheet = await openCellSheet(page, s.days[1], s.slot)
      await expect(sheet.getByTestId("closure-hint")).toHaveText(
        "Unpins 2 meals of this batch."
      )
      const unpinned = waitForPost(page, `/api/plates/${s.leftover}/unlock`)
      await sheet.getByRole("button", { name: "Unpin" }).click()
      expect((await unpinned).ok()).toBeTruthy()
      await expect(page.getByRole("dialog")).toHaveCount(0)
      await expectStates(page, s, [false, false, false])
      const repinned = waitForPost(page, `/api/plates/${s.leftover}/confirm`)
      await page
        .locator("[data-sonner-toast]", { hasText: "no longer pinned" })
        .getByRole("button", { name: "Undo" })
        .click()
      expect((await repinned).ok()).toBeTruthy()
      await expectStates(page, s, [true, true, false])
    } finally {
      await s.cleanup()
    }
  })
})

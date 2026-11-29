import { readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"

import type { APIRequestContext } from "@playwright/test"

import {
  addDays,
  API,
  apiRequest,
  cleanupFood,
  expect,
  futureWindow,
  planCell,
  seedComposedFood,
  seedLeafFood,
  test,
  uid,
} from "./helpers"

// Traceability (PR C2): one scripted turn changes three cells (a swap on
// Tuesday dinner, an add on Wednesday lunch, an add on next week's Monday
// dinner). The panel lists each as a cell row with a chip and "A → B"; the
// board marks the cells "was X"; Undo works per cell; a hand edit makes one
// undo stale; Keep all clears the marks; a reload keeps what was undone.
// Global-settings: the fake script is a global setting and a hand edit
// races parallel specs otherwise.
const TEMPLATE = new URL(
  "./fixtures/chat-scripts/assistant-trace.json",
  import.meta.url
)

interface PlanPlate {
  id: number
  components: { id: number; food_id: number }[]
}
interface PlanView {
  slots: { id: number; name_key: string }[]
  cells: { date: string; slot_id: number; plate: PlanPlate | null }[]
}

const dow = (iso: string) => new Date(`${iso}T12:00:00`).getDay()
const long = (iso: string, o: Intl.DateTimeFormatOptions) =>
  new Date(`${iso}T12:00:00`).toLocaleDateString("en", o)

async function createDraft(
  ctx: APIRequestContext,
  date: string,
  slot: number,
  food: number
): Promise<PlanPlate & { state: string }> {
  const res = await ctx.post("/api/plates", {
    data: { date, slot_id: slot, components: [{ food_id: food, portions: 1 }] },
  })
  expect(res.ok(), await res.text()).toBeTruthy()
  const plate = (await res.json()) as PlanPlate & { state: string }
  if (plate.state !== "draft") {
    const unlock = await ctx.post(`/api/plates/${plate.id}/unlock`)
    expect(unlock.ok(), await unlock.text()).toBeTruthy()
  }
  return plate
}

test("cell rows jump to the board, mark cells 'was X', undo per cell, go stale after a hand edit, Keep all, and survive a reload", async ({
  page,
}) => {
  test.setTimeout(180_000)
  const ctx = await apiRequest.newContext({ baseURL: API })
  const tag = uid()
  let scriptPath = ""
  const leaf = await seedLeafFood({
    name: `Trace beans ${tag}`,
    kcal_100g: 120,
    protein_100g: 8,
    fat_100g: 1,
    carbs_100g: 18,
  })
  const recipe = (name: string) =>
    seedComposedFood({
      name: `${name} ${tag}`,
      role: "main",
      children: [
        {
          child_id: leaf.id,
          amount: 300,
          unit: "g",
          grams: 300,
          sort_order: 0,
        },
      ],
    })
  const a = await recipe("Trace curry")
  const b = await recipe("Trace stew")
  const c = await recipe("Trace chili")
  const d = await recipe("Trace dal")
  const { start, days } = await futureWindow()
  const tue = days.find((d) => dow(d) === 2)!
  const wed = days.find((d) => dow(d) === 3)!
  const nextMon = addDays(days.find((d) => dow(d) === 1)!, 7)
  const thu = days.find((d) => dow(d) === 4)!
  const nextStart = addDays(start, 7)
  const plan = async (s = start) =>
    (await (await ctx.get(`/api/plan?start=${s}`)).json()) as PlanView
  const { slots } = await plan()
  const dinner = slots.find((s) => s.name_key === "slot.dinner")!.id
  const lunch = slots.find((s) => s.name_key === "slot.lunch")!.id
  const plateAt = async (date: string, slot: number) =>
    (await plan(date >= nextStart ? nextStart : start)).cells.find(
      (x) => x.date === date && x.slot_id === slot
    )?.plate ?? null
  const foodAt = async (date: string, slot: number) =>
    (await plateAt(date, slot))?.components[0]?.food_id
  const cells: [string, number][] = [
    [tue, dinner],
    [wed, lunch],
    [nextMon, dinner],
  ]

  try {
    for (const [d, s] of cells) {
      const res = await ctx.put(`/api/availability/${d}/${s}`, {
        data: { mode: "plan" },
      })
      expect(res.ok(), await res.text()).toBeTruthy()
    }
    // Thursday dinner is a No plate cell: the script's second call adds there
    // and is refused.
    const none = await ctx.put(`/api/availability/${thu}/${dinner}`, {
      data: { mode: "none" },
    })
    expect(none.ok(), await none.text()).toBeTruthy()
    const tuePlate = await createDraft(ctx, tue, dinner, a.id)
    let script = await readFile(TEMPLATE, "utf8")
    for (const [key, value] of Object.entries({
      pc: tuePlate.components[0].id,
      b: b.id,
      c: c.id,
      d: d.id,
      lunch,
      dinner,
    })) {
      script = script.replaceAll(`"{{${key}}}"`, String(value))
    }
    script = script
      .replaceAll("{{wed}}", wed)
      .replaceAll("{{thu}}", thu)
      .replaceAll("{{next_mon}}", nextMon)
    scriptPath = join(tmpdir(), `plantry-assistant-trace-${tag}.json`)
    await writeFile(scriptPath, script)
    const put = await ctx.put("/api/settings/ai.fake_script", {
      data: { value: scriptPath },
    })
    expect(put.ok(), await put.text()).toBeTruthy()

    await page.setViewportSize({ width: 1440, height: 900 })
    // Open from the toolbar, not `?assistant=1` (a fresh conversation).
    await page.goto(`/plan?start=${start}`)
    await page.getByRole("button", { name: "Ask assistant" }).click()
    const panel = page.getByTestId("assistant-panel")
    await expect(panel).toBeVisible()
    const toolNames = /get_plan|find_foods|apply_changes|tool_use/
    await panel.getByTestId("assistant-composer-input").fill("plan the week")
    await panel.getByTestId("assistant-composer-submit").click()
    // The live list shows the finished steps in plain words while the turn
    // still runs (each scripted turn waits 300 ms), never a tool name.
    const live = panel.getByTestId("assistant-steps")
    await expect(live).toContainText("Read your plan for")
    await expect(panel.getByTestId("assistant-composer-abort")).toBeVisible()
    await expect(live).toContainText("Searched your recipes for “Trace”")
    expect(await panel.innerText()).not.toMatch(toolNames)
    await expect(
      panel.getByText("Three meals are changed.").first()
    ).toBeVisible({ timeout: 30_000 })
    await expect(panel.getByTestId("assistant-composer-abort")).toHaveCount(0)
    expect(await panel.innerText()).not.toMatch(toolNames)

    // Done: the list folds into Details, collapsed.
    await expect(panel.getByTestId("assistant-steps")).toHaveCount(0)
    const toggle = panel.getByTestId("assistant-details-toggle")
    await expect(toggle).toHaveAttribute("aria-expanded", "false")
    await expect(toggle).toContainText("Details · 4 steps")
    await expect(panel.getByTestId("assistant-details-panel")).toHaveCount(0)
    await toggle.click()
    await expect(toggle).toHaveAttribute("aria-expanded", "true")
    const details = panel.getByTestId("assistant-details-panel")
    await expect(details.getByTestId("assistant-details-read")).toContainText(
      "Read your plan for"
    )
    await expect(details.getByTestId("assistant-details-read")).toContainText(
      "Searched your recipes for “Trace”"
    )
    await expect(details.getByTestId("assistant-details-checked")).toBeVisible()
    await expect(
      details.getByTestId("assistant-details-changed")
    ).toContainText("Made 3 changes to your plan")
    await expect(details.getByTestId("assistant-details-failed")).toContainText(
      "Didn't work:"
    )
    expect(await panel.innerText()).not.toMatch(toolNames)

    // The failure line explains itself with the same reason.
    const why = panel.getByTestId("assistant-failure-why")
    await why.click()
    await expect(panel.getByTestId("assistant-failure-reason")).not.toBeEmpty()

    // The link opens the run in Insights.
    await details.getByTestId("assistant-details-insights").click()
    await expect(page).toHaveURL(/\/settings\/assistant\/insights\?run=\d+/)
    await expect(page.getByTestId("run-detail-sheet")).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId("assistant-panel")).toBeVisible()

    // One row per cell, each with a chip and its diff.
    const rows = panel.getByTestId("assistant-cell-row")
    await expect(rows).toHaveCount(3)
    const row = (weekday: string) =>
      rows.filter({
        has: page.getByRole("button", { name: new RegExp(`Show ${weekday}`) }),
      })
    const tueRow = row(long(tue, { weekday: "long" }))
    const wedRow = row(long(wed, { weekday: "long" }))
    const monRow = row(long(nextMon, { weekday: "long" }))
    await expect(tueRow.getByTestId("assistant-cell-diff")).toHaveText(
      `${a.name} → ${b.name}`
    )
    await expect(wedRow.getByTestId("assistant-cell-diff")).toHaveText(
      `New: ${c.name}`
    )
    // Next week's chip carries the month.
    await expect(monRow.getByTestId("assistant-cell-chip")).toContainText(
      long(nextMon, { month: "short" })
    )

    // The board marks the changed cell "was X" in place.
    await expect(
      planCell(page, tue, dinner).getByTestId("cell-changed")
    ).toContainText(`was ${a.name}`)
    await expect(
      planCell(page, wed, lunch).getByTestId("cell-changed")
    ).toContainText("New")

    // The chip of next week's row switches the week and focuses the cell.
    await monRow.getByTestId("assistant-cell-chip").click()
    await expect(page).toHaveURL(new RegExp(`start=${nextStart}`))
    await expect(
      planCell(page, nextMon, dinner).getByTestId("plan-cell")
    ).toBeFocused()
    await expect(
      planCell(page, nextMon, dinner).getByTestId("cell-changed")
    ).toBeVisible()
    await tueRow.getByTestId("assistant-cell-chip").click()
    await expect(page).toHaveURL(new RegExp(`start=${start}`))
    await expect(
      planCell(page, tue, dinner).getByTestId("plan-cell")
    ).toBeFocused()

    // Undo on Tuesday only: Wednesday stays.
    await tueRow.getByTestId("assistant-cell-undo").click()
    await expect(tueRow).toHaveAttribute("data-state", "undone")
    await expect(wedRow).toHaveAttribute("data-state", "applied")
    await expect.poll(() => foodAt(tue, dinner)).toBe(a.id)
    expect(await foodAt(wed, lunch)).toBe(c.id)
    await expect(
      planCell(page, tue, dinner).getByTestId("cell-changed")
    ).toHaveCount(0)

    // A hand edit of Wednesday makes its undo stale.
    const wedPlate = (await plateAt(wed, lunch))!
    const edit = await ctx.put(
      `/api/plates/${wedPlate.id}/components/${wedPlate.components[0].id}`,
      { data: { portions: 2 } }
    )
    expect(edit.ok(), await edit.text()).toBeTruthy()
    await wedRow.getByTestId("assistant-cell-undo").click()
    await expect(wedRow.getByTestId("assistant-cell-stale")).toBeVisible()
    expect(await foodAt(wed, lunch)).toBe(c.id)

    // Keep all clears the marks that are left.
    await panel.getByTestId("assistant-turn-keep-all").click()
    await expect(page.getByTestId("cell-changed")).toHaveCount(0)

    // A reload keeps the undone and the stale state (from the server).
    await page.reload()
    const reloadedToggle = page
      .getByTestId("assistant-panel")
      .getByTestId("assistant-details-toggle")
    await expect(reloadedToggle).toContainText("Details · 4 steps")
    await reloadedToggle.click()
    await expect(page.getByTestId("assistant-details-failed")).toContainText(
      "Didn't work:"
    )
    const again = page.getByTestId("assistant-cell-row")
    await expect(again).toHaveCount(3)
    await expect(again.filter({ hasText: a.name }).first()).toHaveAttribute(
      "data-state",
      "undone"
    )
    await expect(
      again
        .filter({
          has: page.getByRole("button", {
            name: new RegExp(`Show ${long(wed, { weekday: "long" })}`),
          }),
        })
        .getByTestId("assistant-cell-stale")
    ).toBeVisible()
  } finally {
    await ctx.delete("/api/settings/ai.fake_script")
    await ctx.delete(`/api/availability/${thu}/${dinner}`)
    for (const [d, s] of cells) {
      const plate = await plateAt(d, s)
      if (plate) await ctx.delete(`/api/plates/${plate.id}`)
      await ctx.delete(`/api/availability/${d}/${s}`)
    }
    for (const f of [a, b, c, d, leaf]) await cleanupFood(f.id)
    if (scriptPath) await rm(scriptPath, { force: true })
    await ctx.dispose()
  }
})

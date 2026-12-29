import { readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"

import {
  API,
  addDays,
  apiRequest,
  cleanupFood,
  expect,
  futureWindow,
  openCellSheet,
  planCell,
  seedComposedFood,
  seedLeafFood,
  setSetting,
  test,
  uid,
} from "./helpers"

// F2-AC5: a week planned with a note on the assistant's chooser (fake provider).
// PL2: the model only reads the note (one forced set_constraints call, the
// template script's single turn), the heuristic plans. The window's cells are
// pinned with overrides: the first three slots Plan, any other slot No plate.
// Generate fills every active slot, so no parallel spec may add slots or plates
// meanwhile. That is why this spec runs alone in `global-settings` rather than
// in `ai-serial`.

const TEMPLATE = new URL(
  "./fixtures/chat-scripts/wish-light-dinner.json",
  import.meta.url
)

interface PlanView {
  slots: { id: number; sort_order: number }[]
}

async function getPlan(start: string): Promise<PlanView> {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.get(`/api/plan?start=${start}`)
  expect(res.ok()).toBeTruthy()
  const body = (await res.json()) as PlanView
  await ctx.dispose()
  return body
}

async function clearWindow(from: string, to: string) {
  const ctx = await apiRequest.newContext({ baseURL: API })
  const res = await ctx.delete(`/api/plan?from=${from}&to=${to}`)
  expect(res.ok(), await res.text()).toBeTruthy()
  await ctx.dispose()
}

/** Fills the wish template for a window and holds its turn until the file
 *  `releasePath` exists, so the board can watch the run while it runs. */
async function fillScript(day: string, releasePath: string): Promise<string> {
  const text = (await readFile(TEMPLATE, "utf8")).replaceAll("{{d2}}", day)
  const script = JSON.parse(text) as {
    turns: { events: { hold_until_file?: string }[] }[]
  }
  script.turns[0].events[0].hold_until_file = releasePath
  return JSON.stringify(script)
}

test.describe("generated week on the LLM", () => {
  test("F2-AC5: progress while reading the note, the notes name what it asked, Why this?", async ({
    page,
  }) => {
    const tag = uid()
    // A window of its own, past the heuristic spec's band.
    const start = addDays((await futureWindow()).start, 7 * 20)
    const days = Array.from({ length: 7 }, (_, i) => addDays(start, i))
    const scriptPath = join(tmpdir(), `plantry-generate-week-${tag}.json`)
    const releasePath = join(tmpdir(), `plantry-generate-week-${tag}.release`)
    const base = await seedLeafFood({
      name: `Lentils ${tag}`,
      kcal_100g: 120,
      protein_100g: 8,
      fat_100g: 1,
      carbs_100g: 20,
    })
    const foods = [base.id]
    // Generate needs the 10-recipe target (D22).
    for (let i = 1; i <= 10; i++) {
      const f = await seedComposedFood({
        name: `Stew ${i} ${tag}`,
        role: "main",
        reference_portions: 2,
        keep_days: 2,
        children: [
          {
            child_id: base.id,
            amount: 300,
            unit: "g",
            grams: 300,
            sort_order: 0,
          },
        ],
      })
      foods.unshift(f.id)
    }
    const ctx = await apiRequest.newContext({ baseURL: API })
    const overrides: string[] = []
    // The scripted plan is tiny: with a kcal target (an earlier spec's
    // profile) its days fall under the H9 floor, a hard rule. This spec is
    // about progress and notes, so it runs without a target.
    const { updated_at: _u, ...profile } = (await (
      await ctx.get("/api/profile")
    ).json()) as Record<string, unknown>
    void _u
    const put = (body: Record<string, unknown>) =>
      ctx.put("/api/profile", { data: body })
    expect((await put({ ...profile, kcal_target: null })).ok()).toBeTruthy()
    try {
      await clearWindow(start, days[6])
      const plan = await getPlan(start)
      const slots = [...plan.slots]
        .sort((a, b) => a.sort_order - b.sort_order)
        .map((s) => s.id)
      expect(slots.length).toBeGreaterThanOrEqual(3)
      for (const [i, id] of slots.entries()) {
        for (const d of days) {
          const r = await ctx.put(`/api/availability/${d}/${id}`, {
            data: { mode: i < 3 ? "plan" : "none" },
          })
          expect(r.ok(), await r.text()).toBeTruthy()
          overrides.push(`${d}/${id}`)
        }
      }
      await page.setViewportSize({ width: 1440, height: 900 })
      await page.goto(`/plan?start=${start}`)
      await expect(planCell(page, days[0], slots[0])).toBeVisible()
      await writeFile(scriptPath, await fillScript(days[2], releasePath))
      await setSetting("ai.fake_script", scriptPath)

      const res = await ctx.post("/api/plan/generate", {
        data: {
          start,
          chooser: "llm",
          instruction: "Make the dinner on Wednesday light.",
        },
      })
      expect(res.status(), await res.text()).toBe(202)
      const { run_id } = (await res.json()) as { run_id: number }

      // The board re-attaches to the running run and shows the bar.
      await page.reload()
      const progress = page.getByTestId("generation-progress")
      await expect(progress).toBeVisible()
      // Release the held model turn; the run then completes.
      await writeFile(releasePath, "")
      await expect(progress).toBeHidden({ timeout: 20_000 })
      const run = (await (
        await ctx.get(`/api/plan/runs/${run_id}`)
      ).json()) as { status: string; notes: string | null }
      expect(run.status).toBe("ok")
      // The model made one call, the forced reading of the note; the plan
      // itself is the heuristic's (no further call).
      const detail = (await (
        await ctx.get(`/api/ai/runs/${run_id}`)
      ).json()) as { steps: { type: string }[] }
      expect(detail.steps.filter((s) => s.type === "llm_call")).toHaveLength(1)

      // The run's notes name what the note asked for: the light dinner. The
      // week shows them, open right after the run, folded after a reload.
      expect(run.notes).toMatch(/Light:.*dinner/)
      const note = page.getByTestId("week-note")
      const lines = page.getByTestId("week-note-list")
      await expect(note).toHaveAttribute("aria-expanded", "true")
      await expect(lines.getByRole("listitem").first()).toHaveText(
        /^Read from your wish: light food \(.*dinner\)/
      )
      await page.reload()
      await expect(note).toHaveAttribute("aria-expanded", "false")
      await note.click()
      await expect(lines).toContainText(/Light:.*dinner/)

      // The detail's reason line words the plate's reason (the heuristic's,
      // D19).
      const sheet = await openCellSheet(page, days[0], slots[0])
      await expect(sheet.getByTestId("detail-reason")).not.toBeEmpty()
    } finally {
      // Never leave a held turn behind, then back to the env's script
      // (plan-dinner.json).
      await writeFile(releasePath, "")
      await ctx.delete("/api/settings/ai.fake_script")
      await put(profile)
      for (const o of overrides) await ctx.delete(`/api/availability/${o}`)
      await ctx.dispose()
      await rm(scriptPath, { force: true })
      await rm(releasePath, { force: true })
      await clearWindow(start, days[6])
      for (const id of foods) await cleanupFood(id)
    }
  })
})

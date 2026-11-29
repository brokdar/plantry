import i18next from "i18next"
import { afterEach, describe, expect, it } from "vitest"

import "@/lib/i18n"
import type {
  ConversationMessage,
  StepFact,
} from "@/lib/domain/assistantEvents"

import {
  checkLines,
  collapse,
  detailSections,
  failureReason,
  durationText,
  type Step,
  stepKey,
  stepSeconds,
  stepsForTurns,
  stepText,
} from "./steps"

const fact = (over: Partial<StepFact> = {}): StepFact => ({
  run_id: 31,
  seq: 2,
  tool_use_id: "tu_1",
  tool: "get_plan",
  kind: "read",
  text_key: "read_plan",
  params: { from: "2026-11-23", to: "2026-11-29" },
  status: "ok",
  duration_ms: 1200,
  ...over,
})
const done = (f: StepFact): Step => ({
  id: f.tool_use_id,
  tool: f.tool,
  phase: f.status === "error" ? "error" : "done",
  fact: f,
})
const running = (tool: string): Step => ({ id: "r", tool, phase: "running" })

afterEach(() => i18next.changeLanguage("en"))

describe("stepText", () => {
  it("words a finished read with its facts, in en and de", async () => {
    const step = done(fact())
    expect(stepText(step, i18next)).toBe("Read your plan for Mon 23 – Sun 29")
    await i18next.changeLanguage("de")
    expect(stepText(step, i18next)).toBe("Plan für Mo 23 – So 29 gelesen")
  })

  it("words a search with its query and count, or without a query", () => {
    expect(
      stepText(
        done(
          fact({
            tool: "find_foods",
            text_key: "find_foods",
            params: { query: "chili", count: 4 },
          })
        ),
        i18next
      )
    ).toBe("Searched your recipes for “chili”: 4 found")
    expect(
      stepText(
        done(
          fact({
            tool: "find_foods",
            text_key: "find_foods",
            params: { count: 12 },
          })
        ),
        i18next
      )
    ).toBe("Looked through your recipes: 12 found")
  })

  it("pluralises changes and names a regenerate's scope", () => {
    const apply = (count: number) =>
      stepText(
        done(
          fact({
            tool: "apply_changes",
            kind: "write",
            text_key: "apply_changes",
            params: { count },
          })
        ),
        i18next
      )
    expect(apply(1)).toBe("Made 1 change to your plan")
    expect(apply(3)).toBe("Made 3 changes to your plan")
    expect(
      stepText(
        done(
          fact({
            tool: "regenerate",
            kind: "write",
            text_key: "regenerate",
            params: { scope: "day", date: "2026-11-24" },
          })
        ),
        i18next
      )
    ).toBe("Planned new meals for Tue 24")
  })

  it("a dry run reads as a check that saved nothing", () => {
    expect(
      stepText(
        done(
          fact({
            tool: "apply_changes",
            kind: "check",
            text_key: "apply_changes_preview",
            status: "preview",
            params: { count: 2 },
          })
        ),
        i18next
      )
    ).toBe("Checked a change without saving it")
  })

  it("a running step says what it is doing, from its tool, never the tool name", () => {
    expect(stepText(running("get_plan"), i18next)).toBe("Reading your plan…")
    expect(stepText(running("apply_changes"), i18next)).toBe(
      "Updating your plan…"
    )
    const unknown = stepText(running("brand_new_tool"), i18next)
    expect(unknown).toBe("Working…")
    expect(unknown).not.toContain("brand_new_tool")
  })

  it("a failed step gives its reason, from the fact's message key", () => {
    const step = done(
      fact({
        tool: "apply_changes",
        kind: "write",
        text_key: "apply_changes",
        status: "error",
        message_key: "error.ai.refused",
      })
    )
    expect(stepText(step, i18next)).toMatch(/^Didn't work: The assistant/)
  })

  it("a legacy step (no fact) is its tool's kind in past form; an unknown tool is generic", () => {
    expect(
      stepText({ id: "a", tool: "get_plan", phase: "done" }, i18next)
    ).toBe("Read your plan")
    expect(stepText({ id: "a", tool: "mystery", phase: "done" }, i18next)).toBe(
      "Did a planning step"
    )
  })

  it("keys follow the fact, else the tool", () => {
    expect(stepKey({ tool: "list_presets" })).toBe("read_settings")
    expect(stepKey({ tool: "edit_recipe" })).toBe("recipe")
    expect(stepKey({ tool: "x", fact: fact({ text_key: "confirm" }) })).toBe(
      "confirm"
    )
  })
})

describe("collapse", () => {
  const steps = (n: number): Step[] =>
    Array.from({ length: n }, (_, i) => ({
      id: String(i),
      tool: "get_plan",
      phase: "done" as const,
    }))

  it("keeps six or fewer as they are", () => {
    expect(collapse(steps(6))).toHaveLength(6)
  })

  it("keeps the first two and last three past six, with a count between", () => {
    const rows = collapse(steps(12))
    expect(rows).toHaveLength(6)
    expect(rows.map((r) => ("more" in r ? `+${r.more}` : r.step.id))).toEqual([
      "0",
      "1",
      "+7",
      "9",
      "10",
      "11",
    ])
  })
})

describe("checkLines", () => {
  const issue = {
    rule: "S2",
    code: "kcal_below_band",
    severity: "soft",
    date: "2026-11-24",
    params: { kcal: 1200, band_low_kcal: 1500, band_high_kcal: 2100 },
  }
  const write = (issues: StepFact["issues"]) =>
    done(
      fact({
        tool: "apply_changes",
        kind: "write",
        text_key: "apply_changes",
        issues,
      })
    )

  it("says what is new and what got fixed, in the board's words", () => {
    const lines = checkLines(
      write({ new: [issue], resolved: [{ ...issue, date: "2026-11-25" }] }),
      i18next
    )
    expect(lines.map((l) => l.kind)).toEqual(["new", "resolved"])
    expect(lines[0].text).toMatch(/^New: /)
    expect(lines[0].text).toContain(
      "1,200 kcal, below the 1,500–2,100 kcal range"
    )
    expect(lines[1].text).toMatch(/^Fixed: /)
  })

  it("says no new warnings for a clean write, and nothing for a read", () => {
    expect(checkLines(write({ new: [], resolved: [] }), i18next)).toEqual([
      { kind: "clean", text: "No new warnings" },
    ])
    expect(checkLines(done(fact()), i18next)).toEqual([])
  })

  it("a hard issue reads from plan.issue, an unknown code falls back", () => {
    const hard = { rule: "H1", code: "missing_plate", severity: "violation" }
    const [line] = checkLines(write({ new: [hard], resolved: [] }), i18next)
    expect(line.text).toBe("New: This meal still needs a plate.")
    const [odd] = checkLines(
      write({ new: [{ ...hard, code: "no_such_code" }], resolved: [] }),
      i18next
    )
    expect(odd.text).toMatch(/^New: /)
  })
})

describe("detailSections / stepSeconds", () => {
  it("sorts steps into read, checked, changed and failed", () => {
    const steps = [
      done(fact()),
      done(
        fact({
          tool_use_id: "tu_2",
          tool: "apply_changes",
          kind: "write",
          text_key: "apply_changes",
          params: { count: 2 },
          change_id: 7,
          issues: { new: [], resolved: [] },
        })
      ),
      done(
        fact({
          tool_use_id: "tu_3",
          tool: "apply_changes",
          kind: "write",
          text_key: "apply_changes",
          status: "error",
          message_key: "error.ai.refused",
        })
      ),
    ]
    const s = detailSections(steps, i18next)
    expect(s.read).toEqual(["Read your plan for Mon 23 – Sun 29"])
    expect(s.checked.map((c) => c.text)).toEqual(["No new warnings"])
    expect(s.changed).toEqual([
      { text: "Made 2 changes to your plan", changeId: 7 },
    ])
    expect(s.failed).toHaveLength(1)
    expect(s.failed[0]).not.toMatch(/^Didn't work/)
    expect(stepSeconds(steps)).toBe(4)
  })

  it("a linked change with cells reads like the change header", () => {
    const step = done(
      fact({
        tool: "apply_changes",
        kind: "write",
        text_key: "apply_changes",
        params: { count: 5 },
        change_id: 7,
      })
    )
    expect(
      detailSections([step], i18next, new Map([[7, 3]])).changed[0].text
    ).toBe("Changed 3 meals")
    expect(
      detailSections([step], i18next, new Map([[8, 3]])).changed[0].text
    ).toBe("Made 5 changes to your plan")
  })

  it("words durations", () => {
    const t = i18next.t.bind(i18next)
    expect(durationText(0, t)).toBe("under 1 s")
    expect(durationText(14, t)).toBe("14 s")
    expect(durationText(65, t)).toBe("1 min 5 s")
  })

  it("merges a repeated check line into one with its count", () => {
    const hard = { rule: "H1", code: "missing_plate", severity: "violation" }
    const step = done(
      fact({
        tool: "apply_changes",
        kind: "write",
        text_key: "apply_changes",
        issues: { new: [hard, hard, hard], resolved: [] },
      })
    )
    expect(detailSections([step], i18next).checked.map((c) => c.text)).toEqual([
      "New: This meal still needs a plate (3 times)",
    ])
  })

  it("no seconds for steps without facts", () => {
    expect(
      stepSeconds([{ id: "a", tool: "get_plan", phase: "done" }])
    ).toBeNull()
  })
})

const at = "2026-11-01T09:00:00Z"
const msg = (
  id: number,
  role: ConversationMessage["role"],
  content: unknown[]
): ConversationMessage => ({ id, role, content, created_at: at })
const use = (id: string, name: string) => ({
  type: "tool_use",
  tool_use_id: id,
  tool_use_name: name,
})

describe("repeated lines", () => {
  it("identical lines read once with their count, in en and de", async () => {
    const call = (n: number): Step[] =>
      Array.from({ length: n }, (_, i) => ({
        id: `c${i}`,
        tool: "apply_changes",
        phase: "done" as const,
      }))
    const one = detailSections(call(1), i18next).changed
    expect(one).toHaveLength(1)
    const three = detailSections(call(3), i18next).changed
    expect(three).toHaveLength(1)
    expect(three[0].text).toBe(`${one[0].text} (3 times)`)
    await i18next.changeLanguage("de")
    expect(detailSections(call(3), i18next).changed[0].text).toMatch(
      /\(3-mal\)$/
    )
  })
})

describe("stepsForTurns", () => {
  it("matches facts to tool calls by id, one list per user turn", () => {
    const turns = stepsForTurns(
      [
        msg(1, "user", [{ type: "text", text: "plan" }]),
        msg(2, "assistant", [use("tu_1", "get_plan")]),
        msg(3, "tool", [{ type: "tool_result", tool_result_id: "tu_1" }]),
        msg(4, "assistant", [
          { type: "text", text: "done" },
          use("tu_2", "apply_changes"),
        ]),
        msg(5, "assistant", [{ type: "text", text: "Done." }]),
      ],
      [
        fact(),
        fact({
          tool_use_id: "tu_2",
          tool: "apply_changes",
          kind: "write",
          text_key: "apply_changes",
          seq: 4,
        }),
      ]
    )
    expect(turns).toHaveLength(1)
    expect(turns[0].steps.map((s) => s.id)).toEqual(["tu_1", "tu_2"])
    expect(turns[0].steps.every((s) => s.fact)).toBe(true)
    expect(turns[0].legacy).toBe(false)
    expect(turns[0].runId).toBe(31)
    expect(turns[0].messageId).toBe(5)
  })

  it("an id used in two turns takes the facts in stored order", () => {
    const turns = stepsForTurns(
      [
        msg(1, "user", [{ type: "text", text: "a" }]),
        msg(2, "assistant", [use("t", "find_foods")]),
        msg(3, "user", [{ type: "text", text: "b" }]),
        msg(4, "assistant", [use("t", "find_foods")]),
      ],
      [
        fact({
          run_id: 1,
          tool_use_id: "t",
          tool: "find_foods",
          text_key: "find_foods",
          params: { count: 1 },
        }),
        fact({
          run_id: 2,
          tool_use_id: "t",
          tool: "find_foods",
          text_key: "find_foods",
          params: { count: 9 },
        }),
      ]
    )
    expect(turns.map((t) => t.runId)).toEqual([1, 2])
    expect(turns.map((t) => t.steps[0].fact?.params.count)).toEqual([1, 9])
  })

  it("a turn from before facts lists its calls, failed ones from the result", () => {
    const turns = stepsForTurns([
      msg(1, "user", [{ type: "text", text: "plan" }]),
      msg(2, "assistant", [use("a", "get_plan"), use("b", "apply_changes")]),
      msg(3, "tool", [
        { type: "tool_result", tool_result_id: "a" },
        {
          type: "tool_result",
          tool_result_id: "b",
          tool_result_is_error: true,
        },
      ]),
      msg(4, "assistant", [{ type: "text", text: "Sorry" }]),
    ])
    expect(turns).toHaveLength(1)
    expect(turns[0].legacy).toBe(true)
    expect(turns[0].runId).toBeNull()
    expect(turns[0].steps.map((s) => [s.tool, s.phase])).toEqual([
      ["get_plan", "done"],
      ["apply_changes", "error"],
    ])
  })

  const legacyCalls = [use("a", "apply_changes"), use("b", "apply_changes")]
  const legacyTurn = () => [
    msg(1, "user", [{ type: "text", text: "plan" }]),
    msg(2, "assistant", legacyCalls),
    msg(3, "tool", [
      {
        type: "tool_result",
        tool_result_id: "a",
        tool_result_is_error: true,
        tool_result_content: JSON.stringify({
          error: "op 2 of 12 (remove): not found: plate_component 34",
          message_key: "error.not_found",
        }),
      },
      {
        type: "tool_result",
        tool_result_id: "b",
        tool_result_content: { applied: 3, change_id: 7 },
      },
    ]),
  ]

  it("a legacy failure keeps its stored error key", async () => {
    const [turn] = stepsForTurns(legacyTurn())
    const failed = turn.steps.find((s) => s.phase === "error")!
    expect(failed.messageKey).toBe("error.not_found")
    expect(failureReason(failed, i18next.t.bind(i18next))).toBe(
      i18next.t("error.not_found")
    )
    expect(failureReason(failed, i18next.t.bind(i18next))).not.toBe(
      i18next.t("error.server")
    )
    // Without a stored key the generic reason stays.
    expect(
      failureReason({ messageKey: undefined }, i18next.t.bind(i18next))
    ).toBe(i18next.t("error.server"))
  })

  it("a legacy turn takes its run from the change its result names", () => {
    const [turn] = stepsForTurns(legacyTurn(), [], [{ id: 7, run_id: 3 }])
    expect(turn.runId).toBe(3)
    expect(stepsForTurns(legacyTurn())[0].runId).toBeNull()
  })

  it("a turn without tool calls has no steps", () => {
    expect(
      stepsForTurns([
        msg(1, "user", [{ type: "text", text: "hi" }]),
        msg(2, "assistant", [{ type: "text", text: "hello" }]),
      ])
    ).toEqual([])
  })
})

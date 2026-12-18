/// <reference types="node" />
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"

import { describe, expect, it } from "vitest"

import de from "@/lib/i18n/de.json"
import en from "@/lib/i18n/en.json"

// The rule and issue codes the planner can send are read from its source, so
// a new code without a plain text fails here instead of reaching the screen.
const dir = join(process.cwd(), "../backend/internal/domain/planning")
const sources: [string, string][] = readdirSync(dir)
  .filter((f: string) => f.endsWith(".go") && !f.endsWith("_test.go"))
  .map((f: string) => [f, readFileSync(join(dir, f), "utf8")])
const source = sources.map(([, text]) => text).join("\n")
const labels = sources.find(([f]) => f === "labels.go")![1]
// Batch warnings come from the plate package and reach the planner's issues.
const plateSession = readFileSync(
  join(process.cwd(), "../backend/internal/domain/plate/session.go"),
  "utf8"
)

const all = (re: RegExp, text = source) =>
  new Set([...text.matchAll(re)].map((m) => m[1]))

const codes = new Set([
  ...all(/\bCode\w+\s*=\s*"([a-z_]+)"/g),
  ...all(/^\s*"([a-z_]+)":\s*\{"/gm, labels),
  ...all(/\bWarn\w+\s*=\s*"([a-z_]+)"/g, plateSession),
])
const rules = new Set([
  ...all(/issue\("([HS]\d+b?)"/g),
  ...all(/"([HS]\d+b?)\."\s*\+/g),
  ...all(/rule :?= "([HS]\d+b?)"/g),
])

describe.each([
  ["en", en],
  ["de", de],
])("rule texts (%s)", (_lang, messages) => {
  const plan = messages.plan as unknown as {
    rule: Record<string, string>
    alt: { dropped: Record<string, string> }
  }

  it("reads the codes and rules of the backend", () => {
    expect(codes.size).toBeGreaterThan(40)
    expect(rules).toContain("S10")
    expect(rules).toContain("S6b")
    expect(codes).toContain("past_keep_days")
  })

  it("has a plain text for every issue code", () => {
    const missing = [...codes].filter((c) => !plan.rule[c])
    expect(missing).toEqual([])
  })

  it("has a plain text for every rule that can drop a candidate", () => {
    const missing = [...rules].filter((r) => !plan.alt.dropped[r])
    expect(missing).toEqual([])
  })

  it("never shows a rule or issue code", () => {
    const texts = [
      ...Object.values(plan.rule),
      ...Object.values(plan.alt.dropped),
    ]
    for (const text of texts) expect(text).not.toMatch(/\b[HS]\d+b?\b|_/)
  })
})

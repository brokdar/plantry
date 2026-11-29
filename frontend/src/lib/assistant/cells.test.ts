import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"
import { buildTranscript, type Transcript } from "@/lib/assistant/transcript"
import type { ConversationChange } from "@/lib/domain/assistantEvents"
import { mockChange, mockChangeCell, mockCellState } from "@/test/fixtures"

import {
  cellChipText,
  cellMark,
  diffText,
  groupRows,
  keptKey,
  reviewSet,
  windowStartFor,
  type CellText,
} from "./cells"

const win = { start: "2026-11-23", end: "2026-11-29" }
const ctx = (): CellText => ({
  t: i18n.t.bind(i18n),
  i18n,
  slotKeys: new Map([[2, "slot.lunch"]]),
})

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("windowStartFor", () => {
  it("steps the shown window's start in whole weeks", () => {
    expect(windowStartFor("2026-12-02", win)).toBe("2026-11-30")
    expect(windowStartFor("2026-11-23", win)).toBe("2026-11-23")
    expect(windowStartFor("2026-11-22", win)).toBe("2026-11-16")
    expect(windowStartFor("2026-12-07", win)).toBe("2026-12-07")
  })
})

describe("cellChipText", () => {
  it("is weekday, day and slot inside the window", () => {
    const c = mockChangeCell({ date: "2026-11-24" })
    expect(cellChipText(c, win, ctx())).toBe("Tue 24 · Dinner")
  })
  it("adds the month outside the window", () => {
    const c = mockChangeCell({ date: "2026-12-02" })
    expect(cellChipText(c, win, ctx())).toBe("Wed 2 Dec · Dinner")
  })
  it("keeps the German slot noun capitalised", async () => {
    await i18n.changeLanguage("de")
    const c = mockChangeCell({ date: "2026-11-24" })
    expect(cellChipText(c, win, ctx())).toBe("Di 24 · Abendessen")
  })
})

describe("diffText", () => {
  const cell = mockChangeCell
  it("replaced", () => {
    expect(diffText(cell(), ctx())).toBe("Lentil curry → Chili sin carne")
  })
  it("new on an empty cell", () => {
    expect(diffText(cell({ before: mockCellState() }), ctx())).toBe(
      "New: Chili sin carne"
    )
  })
  it("removed", () => {
    expect(diffText(cell({ after: mockCellState() }), ctx())).toBe(
      "Removed Lentil curry"
    )
  })
  it("side changed", () => {
    const c = cell({
      before: mockCellState("Chili", "rice"),
      after: mockCellState("Chili", "potatoes"),
    })
    expect(diffText(c, ctx())).toBe("Chili: rice → potatoes")
  })
  it("same dish, side added reads as a plus", () => {
    const c = cell({
      before: mockCellState("Chili sin carne", "Steamed rice"),
      after: mockCellState("Chili sin carne", "Steamed rice", "Green salad"),
    })
    expect(diffText(c, ctx())).toBe("Chili sin carne: + Green salad")
    const two = cell({
      before: mockCellState("Chili sin carne"),
      after: mockCellState("Chili sin carne", "Green salad", "Tofu (firm)"),
    })
    expect(diffText(two, ctx())).toBe(
      "Chili sin carne: + Green salad, Tofu (firm)"
    )
  })
  it("same dish, side removed reads as a minus", () => {
    const c = cell({
      before: mockCellState("Lasagne", "Hasselback potatoes"),
      after: mockCellState("Lasagne"),
    })
    expect(diffText(c, ctx())).toBe("Lasagne: − Hasselback potatoes")
  })
  it("same dish, side swapped names both", () => {
    const c = cell({
      before: mockCellState("Lasagne", "Hasselback potatoes"),
      after: mockCellState("Lasagne", "Green salad", "Tofu (firm)"),
    })
    expect(diffText(c, ctx())).toBe(
      "Lasagne: Hasselback potatoes → Green salad, Tofu (firm)"
    )
  })
  it("picks the main by role, not by order, and by first food without roles", () => {
    const c = cell({
      before: {
        ...mockCellState("Rice", "Chili"),
        foods: [
          { name: "Rice", role: "side" },
          { name: "Chili", role: "main" },
        ],
      },
      after: {
        ...mockCellState("Rice", "Chili"),
        foods: [
          { name: "Rice", role: "side" },
          { name: "Chili", role: "main" },
          { name: "Salad", role: "side" },
        ],
      },
    })
    expect(diffText(c, ctx())).toBe("Chili: + Salad")
    const bare = (...n: string[]) => ({
      ...mockCellState(),
      kind: "plate" as const,
      foods: n.map((name) => ({ name, role: "" })),
    })
    expect(
      diffText(
        cell({
          before: bare("Chili", "Rice"),
          after: bare("Chili", "Rice", "Salad"),
        }),
        ctx()
      )
    ).toBe("Chili: + Salad")
  })
  it("a cook-only cell says what is cooked, with portions when known", () => {
    const cook = (portions: number | null, frozen: number | null = 0) => ({
      ...mockCellState(),
      foods: [{ name: "Chili", role: "batch" }],
      portions,
      frozen,
    })
    expect(
      diffText(cell({ before: mockCellState(), after: cook(4) }), ctx())
    ).toBe("Cooks Chili here, 4 portions")
    expect(
      diffText(
        cell({ before: mockCellState(), after: cook(null, null) }),
        ctx()
      )
    ).toBe("Cooks Chili here")
    expect(diffText(cell({ before: cook(4), after: cook(6, 2) }), ctx())).toBe(
      "Chili: 4 → 6 portions, 2 frozen"
    )
  })
  it("never renders an empty line", () => {
    const gone = {
      ...mockCellState(),
      foods: [{ name: "Chili", role: "batch" }],
    }
    expect(
      diffText(cell({ before: gone, after: mockCellState() }), ctx())
    ).toBe("Cooking changed here")
  })
  it("German cook line", async () => {
    await i18n.changeLanguage("de")
    const after = {
      ...mockCellState(),
      foods: [{ name: "Chili", role: "batch" }],
      portions: 1,
      frozen: 0,
    }
    expect(diffText(cell({ before: mockCellState(), after }), ctx())).toBe(
      "Chili wird hier gekocht, 1 Portion"
    )
  })
  it("no plate", () => {
    const c = cell({ after: { ...mockCellState(), kind: "no_plate" } })
    expect(diffText(c, ctx())).toBe("No plate (was Lentil curry)")
  })
  it("moved in names the source cell", () => {
    const c = cell({
      before: mockCellState(),
      after: { ...mockCellState("Chili"), from: "2026-11-23|2" },
    })
    expect(diffText(c, ctx())).toBe("Chili (from Mon lunch)")
  })
  it("portions and frozen", () => {
    const c = cell({
      before: { ...mockCellState("Chili"), portions: 4, frozen: 0 },
      after: { ...mockCellState("Chili"), portions: 6, frozen: 2 },
    })
    expect(diffText(c, ctx())).toBe("Chili: 4 → 6 portions, 2 frozen")
  })
  it("eaters, joined with others by semicolon", () => {
    const c = cell({
      before: { ...mockCellState("Lentil curry"), eaters: 2 },
      after: { ...mockCellState("Chili"), eaters: 3 },
    })
    expect(diffText(c, ctx())).toBe("Lentil curry → Chili; 2 → 3 people")
  })
})

describe("cellMark", () => {
  it("names the old plate, new, removed and portions-only", () => {
    expect(cellMark(mockChangeCell())).toEqual({
      kind: "was",
      before: "Lentil curry",
    })
    expect(cellMark(mockChangeCell({ before: mockCellState() }))?.kind).toBe(
      "new"
    )
    expect(cellMark(mockChangeCell({ after: mockCellState() }))).toEqual({
      kind: "removed",
      before: "Lentil curry",
    })
    const p = cellMark(
      mockChangeCell({
        before: { ...mockCellState("Chili"), portions: 4 },
        after: { ...mockCellState("Chili"), portions: 6 },
      })
    )
    expect(p).toEqual({ kind: "portions", before: "4" })
  })
  it("marks a cook-only cell as cooking, never as removed with no name", () => {
    const cookOnly = {
      ...mockCellState(),
      foods: [{ name: "Chili", role: "batch" }],
    }
    expect(
      cellMark(mockChangeCell({ before: mockCellState(), after: cookOnly }))
    ).toEqual({ kind: "cook", before: "Chili" })
    expect(
      cellMark(
        mockChangeCell({ before: mockCellState(), after: mockCellState() })
      )
    ).toBeNull()
  })
  it("names only the side that changed on the same dish", () => {
    expect(
      cellMark(
        mockChangeCell({
          before: mockCellState("Chili", "Rice"),
          after: mockCellState("Chili", "Rice", "Green salad"),
        })
      )
    ).toEqual({ kind: "added", before: "Green salad" })
    expect(
      cellMark(
        mockChangeCell({
          before: mockCellState("Chili", "Potatoes"),
          after: mockCellState("Chili", "Green salad"),
        })
      )
    ).toEqual({ kind: "was", before: "Potatoes" })
  })
})

describe("groupRows", () => {
  it("groups cells by undo group in first-cell order", () => {
    const a = mockChangeCell({ key: "a", group: 2 })
    const b = mockChangeCell({ key: "b", group: 1 })
    const c = mockChangeCell({ key: "c", group: 2 })
    const rows = groupRows({ cells: [a, b, c] })
    expect(rows.map((g) => [g.group, g.cells.map((x) => x.key)])).toEqual([
      [2, ["a", "c"]],
      [1, ["b"]],
    ])
  })
  it("is empty for a legacy change", () => {
    expect(groupRows({})).toEqual([])
  })
})

describe("reviewSet", () => {
  function conv(
    id: number,
    cells: ReturnType<typeof mockChangeCell>[],
    extra: Partial<ConversationChange> = {}
  ): ConversationChange {
    return { ...mockChange({ id, cells }), undone_at: null, ...extra }
  }
  /** One turn per list of changes. */
  const turns = (...perTurn: ConversationChange[][]): Transcript => ({
    turns: perTurn.map((changes, i) => ({
      message: { id: i } as never,
      text: "",
      changes,
      failures: [],
      partial: false,
      recipeChanges: [],
      statements: [],
    })),
    rest: [],
    pendingUnlock: null,
  })
  const empty = buildTranscript([], [])
  const none = new Set<string>()

  it("takes the applied cells of the newest change", () => {
    const tr = turns(
      [conv(1, [mockChangeCell({ key: "old" })])],
      [conv(2, [mockChangeCell({ key: "new" })])]
    )
    expect([...reviewSet(tr, [], none).keys()]).toEqual(["new"])
  })
  it("drops kept cells, other states and undone changes", () => {
    const tr = turns([
      conv(2, [
        mockChangeCell({ key: "k" }),
        mockChangeCell({ key: "s", state: "stale" }),
        mockChangeCell({ key: "ok" }),
      ]),
    ])
    const kept = new Set([keptKey("k", 2)])
    expect([...reviewSet(tr, [], kept).keys()]).toEqual(["ok"])
    expect(reviewSet(tr, [], none, { lines: { 2: "undone" } }).size).toBe(0)
    expect(reviewSet(tr, [], none, { groups: { "2:1": "undoing" } }).size).toBe(
      0
    )
  })
  it("lets the turn in flight win over persisted ones", () => {
    const tr = turns([conv(1, [mockChangeCell({ key: "old" })])])
    const live = mockChange({ id: 9, cells: [mockChangeCell({ key: "live" })] })
    expect([...reviewSet(tr, [live], none).keys()]).toEqual(["live"])
  })
  it("is empty without cells (legacy change)", () => {
    expect(reviewSet(empty, [mockChange()], none).size).toBe(0)
  })
})

import type { Plan } from "@/lib/api/plan"
import type { Session } from "@/lib/api/sessions"
import { formatDate, type Formatter } from "@/lib/plan/format"

/** A suggestion: `text` fills the composer. */
export interface Chip {
  id: string
  text: string
}

/** The draft session the freeze chip would be about. */
export function freezeCandidate(plan: Plan): Session | undefined {
  return plan.sessions.find((s) => s.state === "draft")
}

/** A window that is over has nothing to change: its chips only ask. */
const summaryChip = (f: Formatter): Chip => ({
  id: "summary",
  text: f.t("assistant.chips.summary"),
})

/** "Different side on {weekday}" for the first draft plate with a side. */
function sideChip(plan: Plan, f: Formatter): Chip | undefined {
  const withSide = plan.cells
    .map((c) => c.plate)
    .filter((p) => p?.state === "draft")
    .sort((a, b) => a!.date.localeCompare(b!.date))
    .find((p) => p!.components.some((c) => c.role?.startsWith("side_")))
  if (!withSide) return undefined
  return {
    id: "side",
    text: f.t("assistant.chips.side", {
      weekday: formatDate(withSide.date, f, { weekday: "long" }),
    }),
  }
}

/**
 * Suggestion chips for an empty conversation (D18), from the plan read model
 * alone: two fixed ones, "Make the {name} {portions + 2} portions, freeze 2"
 * for a draft session of a freezable recipe while freezing is on, and
 * "Different side on {weekday}" for the first draft plate with a side.
 * `freezable` is the candidate recipe's flag (`freezeCandidate`). A past
 * (`readOnly`) window gets only the chip that asks.
 */
export function buildChips(
  plan: Plan,
  opts: { freezing: boolean; freezable: boolean; readOnly?: boolean },
  f: Formatter
): Chip[] {
  if (opts.readOnly) return [summaryChip(f)]
  const chips: Chip[] = []
  const session = freezeCandidate(plan)
  if (session && opts.freezing && opts.freezable) {
    chips.push({
      id: "freeze",
      text: f.t("assistant.chips.freeze", {
        name: session.food_name,
        portions: session.portions + 2,
      }),
    })
  }
  const side = sideChip(plan, f)
  if (side) chips.push(side)
  chips.push(
    { id: "lighter", text: f.t("assistant.chips.lighter") },
    { id: "no_fish", text: f.t("assistant.chips.no_fish") }
  )
  return chips
}

/**
 * Follow-ups after a finished reply: up to three, each a request the
 * assistant can carry out on the draft (a different side, lighter meals,
 * a batch cooked on another day). A past window only gets the one that asks.
 */
export function buildFollowUps(
  plan: Plan,
  opts: { readOnly?: boolean },
  f: Formatter
): Chip[] {
  if (opts.readOnly) return [summaryChip(f)]
  const chips: Chip[] = []
  const side = sideChip(plan, f)
  if (side) chips.push(side)
  chips.push({ id: "lighter", text: f.t("assistant.chips.lighter_week") })
  const session = freezeCandidate(plan)
  if (session) {
    chips.push({
      id: "move_cook",
      text: f.t("assistant.chips.move_cook", { name: session.food_name }),
    })
  }
  return chips.slice(0, 3)
}

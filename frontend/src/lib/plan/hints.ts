import type { EditIssues, Issue, SoftIssue } from "@/lib/api/plan"

import { formatDate, formatNumber, type Formatter } from "./format"

/**
 * Every soft code the planner can send, most important first. The list is
 * the `Code*` constants under "Soft rules" in
 * `backend/internal/domain/planning/check.go`; `hints.test.ts` reads that
 * file and fails when the two differ or a code has no text.
 *
 * The order decides which hint an edit's toast names and how a list of
 * hints is sorted:
 *   1. the user's goals: a meal asked to be light or hearty, then the
 *      calories (week before day), protein (week before day) and the shares
 *      of carbohydrates and fat;
 *   2. variety and preferences: a food rule not met, a dish too often, meat, fish and legumes,
 *      a day that takes longer in the kitchen than the user has;
 *   3. cosmetics: a meal's share of its day, odd extras.
 */
export const HINT_CODES = [
  "meal_not_light",
  "meal_not_hearty",
  "week_kcal_below_band",
  "week_kcal_above_band",
  "kcal_below_band",
  "kcal_above_band",
  "week_protein_below_target",
  "protein_below_target",
  "week_carbs_out_of_range",
  "week_fat_out_of_range",
  "food_rule_unmet",
  "dish_repeats_exceeded",
  "dish_repeats_in_day",
  "week_meat_above_dge",
  "week_fish_above_dge",
  "week_fish_below_dge",
  "week_legumes_below_dge",
  "kitchen_minutes_exceeded",
  "meal_outside_slot_band",
  "add_on_excess",
] as const

/** A hint's place in the order of importance; an unknown code comes last. */
function hintRank(issue: SoftIssue): number {
  const i = (HINT_CODES as readonly string[]).indexOf(issue.code)
  return i === -1 ? HINT_CODES.length : i
}

/** Hints by importance, then by day and meal. */
export function sortHints<T extends SoftIssue>(hints: T[]): T[] {
  return [...hints].sort(
    (a, b) =>
      hintRank(a) - hintRank(b) ||
      (a.date ?? "").localeCompare(b.date ?? "") ||
      (a.slot_id ?? 0) - (b.slot_id ?? 0)
  )
}

/** The text key's last part: some codes say which way they are off. */
function textCode(issue: SoftIssue): string {
  const p = issue.params
  if (issue.code === "add_on_excess") return `add_on_excess_${p.reason}`
  // A day the check does not judge yet: a meal of it is still empty.
  if (issue.code === "kcal_below_band" && p.open_meals) {
    return "kcal_below_band_open"
  }
  if (issue.code === "kitchen_minutes_exceeded") {
    return `kitchen_minutes_exceeded_${p.count}`
  }
  if (issue.code === "meal_outside_slot_band") {
    return `meal_outside_slot_band_${p.side}`
  }
  if (
    issue.code === "week_carbs_out_of_range" ||
    issue.code === "week_fat_out_of_range"
  ) {
    const side = Number(p.pct) < Number(p.range_low_pct) ? "low" : "high"
    return `${issue.code}_${side}`
  }
  return issue.code
}

/** The params with the user's food rule (`food_rule`) in the active language:
 *  the server words it, as only it knows the rule. */
export function ruleInWords(params: Issue["params"], f: Formatter) {
  const de = f.language.startsWith("de") && params.food_rule_de
  return de ? { ...params, food_rule: de } : params
}

/**
 * The hint in the user's words, without its day: `plan.soft.<code>` with
 * the server's params under their own names, numbers in the user's format.
 * A code the UI has no text for reads as its rule (`plan.rule.<code>`).
 */
export function hintText(issue: SoftIssue, f: Formatter): string {
  const params = Object.fromEntries(
    Object.entries(ruleInWords(issue.params, f)).map(([k, v]) => [
      k,
      typeof v === "number" ? formatNumber(v, f, 1) : v,
    ])
  )
  return f.t(`plan.soft.${textCode(issue)}`, {
    ...params,
    defaultValue: f.t(`plan.rule.${issue.code}`, {
      defaultValue: f.t("plan.issue.other"),
    }),
  })
}

/** The hint with its day in front ("Tue 24: …"); a week hint as it is. */
export function hintLine(
  issue: SoftIssue,
  f: Formatter,
  day: Intl.DateTimeFormatOptions = { weekday: "short", day: "numeric" }
): string {
  const text = hintText(issue, f)
  if (!issue.date) return text
  return f.t("plan.notice.on_day", {
    day: formatDate(issue.date, f, day),
    text,
  })
}

/** A hint the user has not kept. */
export function isOpenHint(issue: SoftIssue): boolean {
  return !issue.accepted
}

function isSoft(issue: Issue | SoftIssue): issue is SoftIssue {
  return issue.severity === "soft"
}

/** What makes two reports the same hint: its code, day and meal, and for a
 *  hint about one food that food and what is odd about it, or its rule. */
export function hintKey(issue: Issue | SoftIssue): string {
  const p = issue.params
  return `${issue.code}|${issue.date ?? ""}|${issue.slot_id ?? ""}|${p.food_id ?? ""}|${p.reason ?? p.food_rule ?? ""}`
}

/**
 * The hints a hand edit opened or made worse, each once, most important
 * first. An edit the server could not check says nothing. (The server
 * already leaves out a kept hint that did not get worse.)
 */
export function softEditIssues(issues: EditIssues | undefined): SoftIssue[] {
  if (!issues?.checked) return []
  const seen = new Set<string>()
  const out: SoftIssue[] = []
  for (const issue of [...issues.new, ...issues.worsened]) {
    if (!isSoft(issue)) continue
    const key = hintKey(issue)
    if (seen.has(key)) continue
    seen.add(key)
    out.push(issue)
  }
  return sortHints(out)
}

/**
 * The one line an edit's Undo toast says about the hints it opened: the most
 * important one with its day, and how many more there are. Null without
 * hints.
 */
export function editHintLine(hints: SoftIssue[], f: Formatter): string | null {
  if (hints.length === 0) return null
  const [first] = hints
  const text = hintText(first, f)
  const line = first.date
    ? f.t("plan.hint.toast_day", {
        day: formatDate(first.date, f, { weekday: "long" }),
        text,
      })
    : f.t("plan.hint.toast", { text })
  if (hints.length === 1) return line
  return `${line} ${f.t("plan.hint.more", { n: hints.length - 1 })}`
}

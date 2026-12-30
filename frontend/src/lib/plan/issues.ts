import {
  KNOWN_ISSUE_CODES,
  type EditIssues,
  type Issue,
  type Plan,
  type SoftIssue,
} from "@/lib/api/plan"

import type { Board } from "./board"
import { formatDate, type Formatter } from "./format"
import { hintKey, ruleInWords } from "./hints"

/** H2: the one day-wide rule whose cause is known, the day's cooking
 *  meals. */
export function isCookLimit(issue: Issue): boolean {
  return issue.code === "too_many_cook_occasions"
}

/** A rule counted over the whole week. The server dates it on the window's
 *  first day, which is not where the problem is. */
export function isWeekWide(issue: Issue): boolean {
  return issue.code === "meat_days_exceeded"
}

/** A day's own issue: no meal named, and not a week count. */
export function isDayWide(issue: Issue): boolean {
  return !!issue.date && issue.slot_id == null && !isWeekWide(issue)
}

function issueKey(issue: Issue): string {
  const key = `${issue.rule}|${issue.code}|${issue.date ?? ""}|${issue.slot_id ?? ""}`
  // One meal may hold several foods or allergens the household must not eat.
  if (issue.code === "allergen" || issue.code === "never_food")
    return `${key}|${issue.params.food_id ?? ""}|${issue.params.allergen ?? ""}`
  if (issue.code === "food_rule")
    return `${key}|${issue.params.food_id}|${issue.params.food_rule}`
  return key
}

/** The rule in the user's words: `plan.issue.<code>` with its params, a
 *  generic line for codes the UI has no copy for. */
export function issueText(issue: Issue, f: Formatter): string {
  if (!(KNOWN_ISSUE_CODES as readonly string[]).includes(issue.code)) {
    return f.t(`plan.rule.${issue.code}`, {
      defaultValue: f.t("plan.issue.other"),
    })
  }
  const last = issue.params.last_eaten
  return f.t(`plan.issue.${issue.code}`, {
    ...ruleInWords(issue.params, f),
    ...(typeof last === "string" && {
      last_eaten: formatDate(last, f, { day: "numeric", month: "long" }),
    }),
  })
}

/** The rule with its day: "Monday: 2 cooking occasions on this day; your
 *  limit is 1." A week count names no day. */
export function issueLine(issue: Issue, f: Formatter): string {
  const text = issueText(issue, f)
  if (!issue.date || isWeekWide(issue)) return text
  return f.t("plan.notice.on_day", {
    day: formatDate(issue.date, f, { weekday: "long" }),
    text,
  })
}

/**
 * The hard rules a hand edit broke or made worse, each once. Soft hints
 * never raise the notice, and an edit the server could not check
 * (`checked` false) says nothing.
 */
export function hardEditIssues(issues: EditIssues | undefined): Issue[] {
  if (!issues?.checked) return []
  const seen = new Set<string>()
  const out: Issue[] = []
  for (const issue of [...issues.new, ...issues.worsened]) {
    if (issue.severity !== "violation") continue
    const key = issueKey(issue)
    if (seen.has(key)) continue
    seen.add(key)
    out.push(issue)
  }
  return out
}

/** Everything the calls of one action reported. A later call may have
 *  closed what an earlier one opened: see `standingEditIssues`. */
export function mergeEditIssues(calls: EditIssues[]): EditIssues {
  return {
    new: calls.flatMap((i) => i.new),
    worsened: calls.flatMap((i) => i.worsened),
    checked: calls.some((i) => i.checked),
  }
}

/**
 * Of the merged issues of an action made of several calls, those that stand
 * once the whole action is done: what is broken in the plan after it and
 * was not before. `plans` are the board's read models loaded after the
 * action. An issue stays only when its week's plan still has it (a hard one
 * in `issues` by rule, code, day and meal; a soft hint in `soft` by
 * `hintKey`), and it is then the plan's own, with the numbers as they are
 * now; a worsened one only while it is as bad as its call left it (a later
 * call that undid the worsening changed its numbers back). A hint without a
 * day (the week's, a dish too often) is looked up in the weeks the action's
 * dated issues named. What cannot be looked up stays as reported: a hard
 * issue without a day, a week that is not loaded.
 */
export function standingEditIssues(
  merged: EditIssues,
  plans: Pick<Plan, "window" | "issues" | "soft">[]
): EditIssues {
  const standing = (worsened: boolean) => (issue: Issue | SoftIssue) => {
    const soft = issue.severity === "soft"
    const date = issue.date
    if (!date && (!soft || plans.length === 0)) return [issue]
    const weeks = date
      ? plans.filter((p) => p.window.start <= date && date <= p.window.end)
      : plans
    if (weeks.length === 0) return [issue]
    const same = (i: Issue | SoftIssue) =>
      (soft
        ? hintKey(i) === hintKey(issue)
        : issueKey(i as Issue) === issueKey(issue as Issue)) &&
      (!worsened || sameParams(i.params, issue.params))
    const now = weeks
      .flatMap((p): (Issue | SoftIssue)[] => (soft ? p.soft : p.issues))
      .find(same)
    return now ? [now] : []
  }
  return {
    new: merged.new.flatMap(standing(false)),
    worsened: merged.worsened.flatMap(standing(true)),
    checked: merged.checked,
  }
}

function sameParams(a: Issue["params"], b: Issue["params"]): boolean {
  const keys = Object.keys(a)
  return (
    keys.length === Object.keys(b).length && keys.every((k) => a[k] === b[k])
  )
}

/** How many rules the notice spells out; the rest is a count. */
const NOTICE_LINES = 3

/** The notice's words: the first rule as its title, the others below. */
export function editNoticeText(
  issues: Issue[],
  f: Formatter
): { title: string; more: string[] } {
  const [title, ...rest] = issues
    .slice(0, NOTICE_LINES)
    .map((i) => issueLine(i, f))
  const hidden = issues.length - NOTICE_LINES
  if (hidden > 0) rest.push(f.t("plan.notice.more", { count: hidden }))
  return { title, more: rest }
}

/** What the board emphasises for a notice. */
export interface Emphasis {
  /** Cell keys. */
  cells: ReadonlySet<string>
  /** Dates whose header is emphasised. */
  days: ReadonlySet<string>
}

/**
 * Where a notice's issues show on the board: the meal an issue names; for
 * too many cooking times the day's cooking meals; for any other day-wide
 * issue the day header. A week count has no place.
 */
export function editEmphasis(board: Board, issues: Issue[]): Emphasis {
  const cells = new Set<string>()
  const days = new Set<string>()
  for (const issue of issues) {
    if (!issue.date || isWeekWide(issue)) continue
    if (issue.slot_id != null) {
      cells.add(`${issue.date}|${issue.slot_id}`)
      continue
    }
    // Until the board has the edit, the cooking meals it already shows.
    const tiles = isCookLimit(issue)
      ? (board.days
          .find((d) => d.date === issue.date)
          ?.cells.filter((c) => c.cookOf.length > 0) ?? [])
      : []
    if (tiles.length > 0) for (const c of tiles) cells.add(c.key)
    else days.add(issue.date)
  }
  return { cells, days }
}

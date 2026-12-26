import { useTranslation } from "react-i18next"

import type { WeekHint } from "@/lib/plan/board"
import { hintText } from "@/lib/plan/hints"

import { KeepIssue } from "./KeepIssue"

/**
 * Hints explained in full, each with its way to keep it or take that back
 * (`keepStart`, the plan window's start; absent on a read-only board). A
 * hint that belongs to a meal or a day elsewhere says where.
 */
export function HintList({
  hints,
  keepStart,
  id,
}: {
  hints: WeekHint[]
  keepStart?: string
  /** Makes the ids of the texts unique on the page. */
  id: string
}) {
  const { i18n } = useTranslation()
  return (
    <ul className="flex flex-col gap-3">
      {hints.map(({ issue, where }, i) => {
        const textId = `${id}-${i}`
        return (
          <li
            key={textId}
            data-testid="hint"
            data-kept={issue.accepted ? "" : undefined}
            // Side by side where there is room, else the action below.
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5"
          >
            <span id={textId} className="text-ink-muted">
              {where && <b className="font-semibold text-ink">{where}: </b>}
              {hintText(issue, i18n)}
            </span>
            <KeepIssue start={keepStart} issue={issue} describedBy={textId} />
          </li>
        )
      })}
    </ul>
  )
}

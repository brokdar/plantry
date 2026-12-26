import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { Issue } from "@/lib/api/plan"
import { useKeepIssue, useUnkeepIssue } from "@/lib/queries/plan"

/**
 * What the user may do about a broken rule where it is explained in full
 * (the plate sheet, the day header's popover): "Keep it" on an open one, so
 * it stays visible but no longer needs attention, and "Don't keep" on a
 * kept one, which also says that it is kept. Only hard rules are kept here.
 */
export function KeepIssue({
  start,
  issue,
  describedBy,
}: {
  /** The plan window's start. */
  start: string
  issue: Issue
  /** The id of the element that holds the rule's text. */
  describedBy: string
}) {
  const { t } = useTranslation()
  const keep = useKeepIssue()
  const unkeep = useUnkeepIssue()
  if (issue.severity !== "violation") return null
  const kept = issue.accepted === true
  const mutation = kept ? unkeep : keep
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
      {kept && (
        <span className="text-small text-ink-muted" data-testid="issue-kept">
          {t("plan.kept.state")}
        </span>
      )}
      <Button
        type="button"
        variant="outline"
        aria-describedby={describedBy}
        data-testid={kept ? "issue-unkeep" : "issue-keep"}
        className="h-11 md:pointer-fine:h-8"
        disabled={mutation.isPending}
        onClick={() => mutation.mutate({ start, issue })}
      >
        {t(kept ? "plan.kept.undo" : "plan.kept.action")}
      </Button>
    </span>
  )
}

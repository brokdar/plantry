import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { Issue, SoftIssue } from "@/lib/api/plan"
import { useKeepIssue, useUnkeepIssue } from "@/lib/queries/plan"

interface KeepProps {
  issue: Issue | SoftIssue
  /** The id of the element that holds the rule's text. */
  describedBy: string
}

/**
 * What the user may do about a broken rule or a hint where it is explained
 * in full (the plate sheet, the day header's popovers, the week's hint
 * list): "Keep it" on an open one, so it no longer asks for attention, and
 * "Don't keep" on a kept one, which also says that it is kept. A warning
 * (the diet of a recipe is unknown) cannot be kept.
 * Without `start` (a read-only board) it only says that a rule is kept.
 */
export function KeepIssue({
  start,
  issue,
  describedBy,
}: KeepProps & {
  /** The plan window's start; absent on a read-only board. */
  start?: string
}) {
  const { t } = useTranslation()
  const kept = issue.accepted === true
  if (issue.severity === "warning" || (!start && !kept)) return null
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
      {kept && (
        <span className="text-small text-ink-muted" data-testid="issue-kept">
          {t("plan.kept.state")}
        </span>
      )}
      {start && (
        <KeepButton start={start} issue={issue} describedBy={describedBy} />
      )}
    </span>
  )
}

function KeepButton({
  start,
  issue,
  describedBy,
}: KeepProps & { start: string }) {
  const { t } = useTranslation()
  const keep = useKeepIssue()
  const unkeep = useUnkeepIssue()
  const kept = issue.accepted === true
  const mutation = kept ? unkeep : keep
  return (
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
  )
}

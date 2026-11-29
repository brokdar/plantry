import { Check, CircleSlash, Loader2, TriangleAlert } from "lucide-react"
import { useTranslation } from "react-i18next"

import { collapse, type Step, stepText } from "@/lib/assistant/steps"

const ICON = "size-3.5 shrink-0"

function Icon({ phase }: { phase: Step["phase"] }) {
  switch (phase) {
    case "running":
      return <Loader2 className={`${ICON} animate-spin`} aria-hidden="true" />
    case "error":
      return <TriangleAlert className={ICON} aria-hidden="true" />
    case "stopped":
      return <CircleSlash className="size-4 shrink-0" aria-hidden="true" />
    case "done":
      return <Check className={ICON} aria-hidden="true" />
  }
}

/** The live list of a turn's steps, one plain line each (never a tool name),
 *  collapsed past six. Not a live region: the status line announces the
 *  current phrase, so the list adds no per-step chatter. */
export function StepList({ steps }: { steps: Step[] }) {
  const { t, i18n } = useTranslation()
  if (steps.length === 0) return null
  return (
    <ol
      data-testid="assistant-steps"
      aria-label={t("assistant.steps.list_label")}
      className="flex flex-col gap-1 px-1 text-caption text-ink-muted"
    >
      {collapse(steps).map((row, i) =>
        "more" in row ? (
          <li
            key={`more-${i}`}
            data-testid="assistant-steps-more"
            className="pl-5.5"
          >
            {t("assistant.steps.more", { count: row.more })}
          </li>
        ) : (
          <li
            key={`${row.step.id}-${i}`}
            data-testid="assistant-step"
            data-phase={row.step.phase}
            className={`flex items-center gap-2 ${row.step.phase === "error" ? "text-ink" : ""}`}
          >
            <Icon phase={row.step.phase} />
            <span>
              {row.step.phase === "stopped"
                ? t("assistant.steps.stopped")
                : stepText(row.step, i18n)}
            </span>
          </li>
        )
      )}
    </ol>
  )
}

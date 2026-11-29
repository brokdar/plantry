import { ChevronDown } from "lucide-react"
import { useId, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  detailSections,
  durationText,
  type Step,
  stepSeconds,
} from "@/lib/assistant/steps"
import { cn } from "@/lib/utils"

interface TurnDetailsProps {
  steps: Step[]
  /** The run the facts came from; the Insights link needs it. */
  runId: number | null
  /** The steps come from the tool calls alone (a reply from before facts
   *  were kept). */
  legacy?: boolean
  /** Cells of each change by id, for the Changed line's wording. */
  cellCounts?: ReadonlyMap<number, number>
}

/** The disclosure at the end of a turn: "Details · 6 steps · 14 s", opening
 *  to "How I got here" (what was read, the plan checks, what changed, what
 *  failed and why) and a link to the run in Insights. A turn without tool
 *  steps has none. */
export function TurnDetails({
  steps,
  runId,
  legacy,
  cellCounts,
}: TurnDetailsProps) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const panelId = useId()
  if (steps.length === 0) return null
  const seconds = stepSeconds(steps)
  const label =
    seconds === null
      ? t("assistant.steps.details_short", { count: steps.length })
      : t("assistant.steps.details", {
          count: steps.length,
          duration: durationText(seconds, t),
        })
  const sections = detailSections(steps, i18n, cellCounts)
  return (
    <div data-testid="assistant-details" className="flex flex-col gap-2">
      <button
        type="button"
        data-testid="assistant-details-toggle"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((v) => !v)}
        className="inline-flex min-h-11 items-center gap-1.5 self-start rounded-tag px-1 text-caption text-ink-muted hover:text-ink focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:pointer-fine:min-h-7"
      >
        <ChevronDown
          className={cn("size-3.5 transition-transform", open && "rotate-180")}
          aria-hidden="true"
        />
        {label}
      </button>
      {open && (
        <div
          id={panelId}
          data-testid="assistant-details-panel"
          className="flex flex-col gap-3 rounded-cell border border-line bg-panel px-3 py-2 text-small text-ink"
        >
          <p className="text-caption font-medium text-ink-muted">
            {t("assistant.steps.title")}
          </p>
          {sections.read.length > 0 && (
            <Section title={t("assistant.steps.read")} testId="read">
              {sections.read.map((text, i) => (
                <li key={i}>{text}</li>
              ))}
            </Section>
          )}
          {sections.checked.length > 0 && (
            <Section title={t("assistant.steps.checked")} testId="checked">
              {sections.checked.map((line, i) => (
                <li key={i} data-kind={line.kind}>
                  {line.text}
                </li>
              ))}
            </Section>
          )}
          {sections.changed.length > 0 && (
            <Section title={t("assistant.steps.changed")} testId="changed">
              {sections.changed.map((c, i) => (
                <li key={i}>
                  {c.text}
                  {c.changeId ? (
                    <>
                      {" — "}
                      <button
                        type="button"
                        data-testid="assistant-details-see-change"
                        onClick={() => scrollToChange(c.changeId!)}
                        className="underline underline-offset-2 hover:text-ink focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                      >
                        {t("assistant.steps.see_above")}
                      </button>
                    </>
                  ) : null}
                </li>
              ))}
            </Section>
          )}
          {sections.failed.length > 0 && (
            <Section title={t("assistant.steps.failed")} testId="failed">
              {sections.failed.map((text, i) => (
                <li key={i}>{text}</li>
              ))}
            </Section>
          )}
          {legacy && (
            <p
              data-testid="assistant-details-legacy"
              className="text-caption text-ink-muted"
            >
              {t("assistant.steps.legacy")}
            </p>
          )}
          {runId ? (
            <a
              data-testid="assistant-details-insights"
              href={`/settings/assistant/insights?run=${runId}`}
              className="self-start text-caption text-ink-muted underline underline-offset-2 hover:text-ink"
            >
              {t("assistant.steps.insights")}
            </a>
          ) : null}
        </div>
      )}
    </div>
  )
}

/** Brings the change line of a step into view (its row carries
 *  `data-change-id`). */
function scrollToChange(id: number) {
  document
    .querySelector(`[data-change-id="${id}"]`)
    ?.scrollIntoView({ block: "nearest", behavior: "smooth" })
}

function Section({
  title,
  testId,
  children,
}: {
  title: string
  testId: string
  children: React.ReactNode
}) {
  return (
    <section data-testid={`assistant-details-${testId}`}>
      <h4 className="text-caption font-medium text-ink-muted">{title}</h4>
      <ul className="mt-0.5 flex list-none flex-col gap-0.5 p-0">{children}</ul>
    </section>
  )
}

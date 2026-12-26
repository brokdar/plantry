import { ChevronDown } from "lucide-react"
import { useId, useState } from "react"
import { useTranslation } from "react-i18next"

import type { Alternative } from "@/lib/api/meal"
import { formatNumber } from "@/lib/plan/format"
import { issueLine } from "@/lib/plan/issues"
import { cn } from "@/lib/utils"

/** More blocked dishes than this start folded while clean ones are listed. */
const OPEN_UP_TO = 3

/**
 * The dishes a rule of the user keeps out of a list of alternatives, each
 * with the rule in the user's words. Choosing one replaces the meal like any
 * other row; the edit notice then names the broken rule with Keep and Undo.
 * `only`: no clean dish is listed, so the group is open and says so.
 */
export function BlockedDishes({
  blocked,
  only,
  disabled = false,
  onPick,
}: {
  blocked: Alternative[]
  only: boolean
  disabled?: boolean
  onPick: (alt: Alternative) => void
}) {
  const { t, i18n } = useTranslation()
  const id = useId()
  const [open, setOpen] = useState(only || blocked.length <= OPEN_UP_TO)
  if (blocked.length === 0) return null
  return (
    <section
      className="flex flex-col gap-2 border-t border-line pt-3"
      data-testid="alt-blocked"
    >
      {only && (
        <p className="text-small text-ink-muted" data-testid="alt-only-blocked">
          {t("plan.alt.blocked.only")}
        </p>
      )}
      <h4 className="font-sans text-small font-semibold text-ink">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpen((o) => !o)}
          className="flex min-h-9 w-full items-center gap-2 rounded-cell text-left focus-visible:outline-2 focus-visible:outline-accent pointer-coarse:min-h-11"
        >
          <span className="min-w-0 flex-1">
            {t("plan.alt.blocked.title", { n: blocked.length })}
          </span>
          <ChevronDown
            className={cn(
              "size-4 shrink-0 text-ink-muted transition-transform duration-150 ease-out motion-reduce:transition-none",
              open && "rotate-180"
            )}
            strokeWidth={1.75}
            aria-hidden
          />
        </button>
      </h4>
      <div id={id} hidden={!open} className="flex flex-col gap-2">
        <p className="text-small text-ink-muted">
          {t("plan.alt.blocked.note")}
        </p>
        <ul className="flex flex-col gap-2">
          {blocked.map((alt) => (
            <li key={`${alt.food_id}-${alt.source}-${alt.session_id ?? 0}`}>
              <button
                type="button"
                data-testid="alt-blocked-row"
                disabled={disabled}
                onClick={() => onPick(alt)}
                className={cn(
                  "flex w-full flex-col gap-1 rounded-cell border border-line bg-panel p-3 text-left",
                  "hover:bg-panel-sunken focus-visible:outline-2 focus-visible:outline-accent disabled:opacity-60"
                )}
              >
                <span className="flex items-baseline gap-2">
                  <span className="min-w-0 flex-1 truncate font-medium text-ink">
                    {alt.name}
                  </span>
                  <span className="shrink-0 text-small text-ink-muted tabular-nums">
                    {formatNumber(Math.round(alt.plate_kcal), i18n)}{" "}
                    {t("units.kcal")}
                  </span>
                </span>
                {(alt.breaks ?? []).map((issue, i) => (
                  <span key={i} className="text-small text-warning">
                    {issueLine(issue, i18n)}
                  </span>
                ))}
              </button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

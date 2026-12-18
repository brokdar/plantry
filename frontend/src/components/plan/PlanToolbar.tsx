import { Link } from "@tanstack/react-router"
import {
  CalendarClock,
  CalendarRange,
  ChevronLeft,
  ChevronRight,
  Eraser,
  Keyboard,
  MessageSquareText,
  MoreHorizontal,
  RefreshCw,
  ShoppingBasket,
  Trash2,
} from "lucide-react"
import { useEffect, useRef } from "react"
import { useTranslation } from "react-i18next"

import { GeneratePlanButton } from "@/components/shell/GeneratePlanButton"
import { Button } from "@/components/ui/button"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { PlanStats, PlanWindow } from "@/lib/api/plan"
import { windowStartOf } from "@/lib/dates"
import type { DraftSummary } from "@/lib/plan/board"
import { cn } from "@/lib/utils"

interface PlanToolbarProps {
  window: PlanWindow
  stats: PlanStats
  /** The board's summary line (`Board.summary`). */
  summary: string
  /** "31 Oct – 6 Nov". */
  rangeLabel: string
  readOnly: boolean
  /** Cells that need attention; the count steps through them. */
  warningCount: number
  onNextWarning: () => void
  /** The assistant panel is open (`?assistant=1`); the week links keep it. */
  assistantOpen: boolean
  /** An AI provider is configured; without one the button is disabled. */
  assistantEnabled: boolean
  onToggleAssistant: () => void
  onCopyWeek: () => void
  onClear: () => void
  onShortcuts: () => void
  /** The window's drafts; null when there are none (D33 review actions). */
  draft: DraftSummary | null
  /** Draft plates in the window, for the review panel. */
  draftPlates: number
  /** A generation runs for this window: review actions wait for it. */
  running: boolean
  accepting: boolean
  onAcceptAndShop: () => void
  onRegenerateWeek: () => void
  onDiscard: () => void
  /** Re-plan from today; only given for the current window. */
  onReplan?: () => void
  /** The progress bar of a running generation (D35). */
  progress?: React.ReactNode
}

const NAV_LINK =
  "inline-flex min-h-11 items-center justify-center text-small text-ink transition-colors duration-150 ease-out hover:bg-panel-sunken md:pointer-fine:min-h-9"

/** Publishes the toolbar's bottom edge (viewport px) as `--plan-toolbar-bottom`
 *  so the floating assistant panel (768-1279 px) starts below it and leaves
 *  Accept and shop reachable (D24). */
function usePublishToolbarBottom(ref: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const root = document.documentElement
    const update = () =>
      root.style.setProperty(
        "--plan-toolbar-bottom",
        `${Math.max(0, Math.round(el.getBoundingClientRect().bottom))}px`
      )
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    window.addEventListener("resize", update)
    window.addEventListener("scroll", update, { capture: true, passive: true })
    return () => {
      observer.disconnect()
      window.removeEventListener("resize", update)
      window.removeEventListener("scroll", update, { capture: true })
      root.style.removeProperty("--plan-toolbar-bottom")
    }
  }, [ref])
}

/**
 * The board header (UX §5.5): the range and its stats ("Draft · …" with
 * drafts), the run's notes, window navigation (previous, "This week", next),
 * the generation progress, and the actions: Assistant, Shop, Accept and
 * shop (with drafts) and an overflow menu with Regenerate week and Discard
 * draft (with drafts), Re-plan from today (the current window), Copy a
 * previous week, Clear this week and the keyboard shortcuts. Past windows
 * lose the editing actions.
 */
export function PlanToolbar({
  window,
  stats,
  summary,
  rangeLabel,
  readOnly,
  warningCount,
  onNextWarning,
  assistantOpen,
  assistantEnabled,
  onToggleAssistant,
  onCopyWeek,
  onClear,
  onShortcuts,
  draft,
  draftPlates,
  running,
  accepting,
  onAcceptAndShop,
  onRegenerateWeek,
  onDiscard,
  onReplan,
  progress,
}: PlanToolbarProps) {
  const { t } = useTranslation()
  const review = draft !== null && !readOnly
  const headerRef = useRef<HTMLElement>(null)
  usePublishToolbarBottom(headerRef)
  const keep = assistantOpen ? (1 as const) : undefined

  return (
    <header ref={headerRef} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
            <h1 className="text-h1 text-ink">{rangeLabel}</h1>
            <nav
              aria-label={t("plan.toolbar.weeks")}
              className="flex items-center overflow-hidden rounded-lg border border-line bg-panel"
            >
              <Link
                to="/plan"
                search={{ start: window.prev_start, assistant: keep }}
                aria-label={t("plan.toolbar.prev")}
                className={cn(NAV_LINK, "w-11 md:pointer-fine:w-8")}
              >
                <ChevronLeft
                  className="size-4"
                  strokeWidth={1.5}
                  aria-hidden="true"
                />
              </Link>
              <Link
                to="/plan"
                // The window holding today, as on Today, whatever the anchor.
                search={{
                  start: windowStartOf(window.today, window.shopping_day),
                  assistant: keep,
                }}
                aria-current={window.is_current ? "page" : undefined}
                className={cn(
                  NAV_LINK,
                  "rounded-none border-x border-line px-3",
                  window.is_current && "bg-accent/10 font-semibold text-accent"
                )}
              >
                {t("plan.toolbar.this_week")}
              </Link>
              <Link
                to="/plan"
                search={{ start: window.next_start, assistant: keep }}
                aria-label={t("plan.toolbar.next")}
                className={cn(NAV_LINK, "w-11 md:pointer-fine:w-8")}
              >
                <ChevronRight
                  className="size-4"
                  strokeWidth={1.5}
                  aria-hidden="true"
                />
              </Link>
            </nav>
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-small text-ink-muted tabular-nums">
              <span data-testid="plan-summary">{summary}</span>
              {warningCount > 0 && (
                <button
                  type="button"
                  onClick={onNextWarning}
                  data-testid="plan-warnings"
                  className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-1 font-semibold text-warning hover:underline md:pointer-fine:min-h-6"
                >
                  <span
                    className="size-2 rounded-full bg-warning"
                    aria-hidden="true"
                  />
                  {t("plan.toolbar.warnings", { count: warningCount })}
                </button>
              )}
              {/* Reviewing a draft, "0 plates need attention" is the answer
                the review looks for (AC-1 step 4). */}
              {warningCount === 0 && review && (
                <span data-testid="plan-warnings">
                  {t("plan.toolbar.warnings", { count: 0 })}
                </span>
              )}
              {/* A short link to Settings → Assistant in the summary line, so
                  it costs no row of its own; the full reason is its title
                  and the disabled Ask button's tooltip. */}
              {!assistantEnabled && (
                <Link
                  to="/settings/$section"
                  params={{ section: "assistant" }}
                  data-testid="assistant-disabled-reason"
                  title={t("assistant.disabled_reason")}
                  className="underline decoration-ink-muted/40 underline-offset-2 hover:text-ink hover:decoration-current"
                >
                  {t("plan.toolbar.assistant_setup")}
                </Link>
              )}
            </p>
          </div>
          {readOnly && (
            <p className="text-small text-ink-muted">
              {t("plan.toolbar.read_only")}
            </p>
          )}
          {draft?.notes && (
            <p
              data-testid="plan-notes"
              className="max-w-prose text-small whitespace-pre-line text-ink"
            >
              {draft.notes}
            </p>
          )}
        </div>

        <div className="flex items-center gap-2">
          {/* Phone only: the rail carries Generate from 768 px up (D31). */}
          <div className="md:hidden">
            <GeneratePlanButton variant="compact" />
          </div>
          {/* Below 640 px Shop is an icon (its name stays for screen
              readers); the assistant keeps its word, so the row still fits
              a phone in German. */}
          <TooltipProvider delayDuration={200}>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  onClick={assistantEnabled ? onToggleAssistant : undefined}
                  aria-disabled={!assistantEnabled || undefined}
                  aria-pressed={assistantEnabled ? assistantOpen : undefined}
                  aria-label={t("plan.toolbar.ask")}
                  data-assistant-toggle=""
                  className="h-11 gap-2 px-3 aria-disabled:opacity-50 aria-pressed:border-ink-muted aria-pressed:bg-panel-sunken md:pointer-fine:h-9"
                >
                  <MessageSquareText strokeWidth={1.5} aria-hidden="true" />
                  <span>{t("assistant.title")}</span>
                </Button>
              </TooltipTrigger>
              {!assistantEnabled && (
                <TooltipContent>
                  {t("assistant.disabled_reason")}
                </TooltipContent>
              )}
            </Tooltip>
          </TooltipProvider>
          <Button
            asChild
            variant="outline"
            className="h-11 gap-2 px-3 max-sm:w-11 max-sm:px-0 md:pointer-fine:h-9"
          >
            <Link to="/shop" search={{ from: window.start, to: window.end }}>
              <ShoppingBasket strokeWidth={1.5} aria-hidden="true" />
              <span className="max-sm:sr-only">{t("plan.toolbar.shop")}</span>
            </Link>
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                aria-label={t("plan.toolbar.more")}
                className="size-11 md:pointer-fine:size-9"
              >
                <MoreHorizontal strokeWidth={1.5} aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {review && (
                <>
                  <DropdownMenuItem
                    disabled={running}
                    onSelect={onRegenerateWeek}
                  >
                    <RefreshCw strokeWidth={1.5} aria-hidden="true" />
                    {t("plan.review.regenerate_week")}
                  </DropdownMenuItem>
                  <DropdownMenuItem disabled={running} onSelect={onDiscard}>
                    <Trash2 strokeWidth={1.5} aria-hidden="true" />
                    {t("plan.review.discard")}
                  </DropdownMenuItem>
                </>
              )}
              {onReplan && (
                <DropdownMenuItem disabled={running} onSelect={onReplan}>
                  <CalendarClock strokeWidth={1.5} aria-hidden="true" />
                  {t("plan.replan.open")}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem disabled={readOnly} onSelect={onCopyWeek}>
                <CalendarRange strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.copy_week")}
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={readOnly || stats.plates === 0}
                onSelect={onClear}
              >
                <Eraser strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.clear")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onShortcuts}>
                <Keyboard strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.shortcuts")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {review && (
        <div
          data-testid="draft-panel"
          className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl border border-line bg-panel px-4 py-2.5 shadow-card max-md:hidden"
        >
          <span className="rounded-md bg-panel-sunken px-2 py-0.5 text-caption font-semibold text-ink-muted">
            {t("plan.review.draft_tag")}
          </span>
          <span className="text-small font-semibold text-ink">
            {t("plan.review.waiting", { count: draftPlates })}
          </span>
          {/* Below 1280 px the hint takes its own line under the actions,
              so it never squeezes into a narrow column (German runs long). */}
          <span className="order-last basis-full text-small text-pretty text-ink-muted xl:order-none xl:min-w-0 xl:flex-1 xl:basis-0">
            {t("plan.review.hint")}
          </span>
          <Button
            variant="outline"
            disabled={running}
            onClick={onDiscard}
            className="ms-auto md:pointer-fine:h-9"
          >
            {t("plan.review.discard_drafts")}
          </Button>
          <Button
            onClick={onAcceptAndShop}
            disabled={running || accepting}
            className="gap-2 md:pointer-fine:h-9"
          >
            {t("plan.review.accept_and_shop")}
          </Button>
        </div>
      )}
      {progress}
    </header>
  )
}
